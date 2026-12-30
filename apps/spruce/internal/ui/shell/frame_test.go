package shell_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// place is what window.json holds.
type place struct {
	X, Y, Width, Height float32
	Maximized           bool
}

// frameApp is the shell in a window whose place it keeps in dir.
type frameApp struct {
	*nsgotest.App
	dir string
	// scope is the app's own.
	scope *core.Scope
}

// startFrame starts the shell on dir, holding file as window.json unless it is "".
func startFrame(t *testing.T, file string) *frameApp {
	t.Helper()
	f := &frameApp{dir: t.TempDir()}
	if file != "" {
		if err := os.WriteFile(filepath.Join(f.dir, "window.json"), []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := shell.App(shell.Deps{Stores: storefake.New(t.TempDir()).Deps(), DataDir: f.dir})
	f.App = testlang.StartApp(t, func(app *core.Scope) { f.scope = app; run(app) }, nsgotest.Size(1280, 820), onWindows)
	f.WaitFor("id:sidebar", wait)
	return f
}

// report has the platform report the window at x, y, 1000 by 700, unless x is negative, in the state change sets.
func (f *frameApp) report(x, y core.Points, change func(env *core.Environment)) {
	f.SetWindowEnvironment("", func(env *core.Environment) {
		if x >= 0 {
			env.WindowFrame = core.WindowFrame{X: x, Y: y, Move: true, Width: 1000, Height: 700}
		}
		if change != nil {
			change(env)
		}
	})
}

// saved returns window.json, and false while there is none.
func (f *frameApp) saved(t *testing.T) (place, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.dir, "window.json"))
	if os.IsNotExist(err) {
		return place{}, false
	}
	var p place
	if err != nil || json.Unmarshal(data, &p) != nil {
		t.Fatalf("window.json %q: %v", data, err)
	}
	return p, true
}

func (f *frameApp) want(t *testing.T, when string, want place) {
	t.Helper()
	if got, _ := f.saved(t); got != want {
		t.Errorf("%s: window.json %+v, want %+v", when, got, want)
	}
}

// opened is the main window as it opened.
func (f *frameApp) opened(t *testing.T) nsgotest.SurfaceConfig {
	t.Helper()
	for _, s := range f.Opened {
		if s.Main {
			return s
		}
	}
	t.Fatal("no main window opened")
	return nsgotest.SurfaceConfig{}
}

func maximized(env *core.Environment) { env.Maximized = true }
func restored(env *core.Environment) {
	env.Maximized, env.FullScreen, env.Minimized = false, false, false
}
func fullScreen(env *core.Environment) { env.FullScreen = true }
func minimized(env *core.Environment)  { env.Minimized = true }

func TestWindowOpensWhereItWas(t *testing.T) {
	for _, c := range []struct {
		name, file string
		frame      core.WindowFrame
		maximized  bool
	}{
		{"no file", "", core.WindowFrame{}, false},
		{"unreadable", "{", core.WindowFrame{}, false},
		{"no size", `{"x":1,"y":2}`, core.WindowFrame{}, false},
		{"an earlier version's", `{"x":10,"y":20,"width":1000,"height":700}`, core.WindowFrame{X: 10, Y: 20, Move: true, Width: 1000, Height: 700}, false},
		{"maximized", `{"x":10,"y":20,"width":1000,"height":700,"maximized":true}`, core.WindowFrame{X: 10, Y: 20, Move: true, Width: 1000, Height: 700}, true},
		{"maximized from the first launch on", `{"x":0,"y":0,"width":0,"height":0,"maximized":true}`, core.WindowFrame{}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := startFrame(t, c.file).opened(t); got.Frame != c.frame || got.Maximized != c.maximized {
				t.Errorf("opened at %+v, maximized %v", got.Frame, got.Maximized)
			}
		})
	}
}

// The place is saved a second after the window last changed, not on the way.
func TestWindowPlaceIsSavedOnceItSettles(t *testing.T) {
	f := startFrame(t, "")
	f.report(10, 20, nil)
	f.Advance(700 * time.Millisecond)
	f.report(30, 40, nil)
	f.Advance(700 * time.Millisecond)
	if got, ok := f.saved(t); ok {
		t.Fatalf("saved %+v while the window still moved", got)
	}
	f.Advance(400 * time.Millisecond)
	f.want(t, "settled", place{X: 30, Y: 40, Width: 1000, Height: 700})
}

// Quitting saves at once what has not settled yet.
func TestWindowPlaceIsSavedOnQuit(t *testing.T) {
	f := startFrame(t, "")
	f.report(10, 20, nil)
	// What the engine does as the app ends.
	f.Post(func() { f.scope.Quitting() })
	f.Settle()
	f.want(t, "quit", place{X: 10, Y: 20, Width: 1000, Height: 700})
}

// Maximized, in full screen and minimized, the window keeps the frame it had before; only maximized is a state to come back to.
func TestWindowKeepsItsLastNormalFrame(t *testing.T) {
	normal := place{X: 10, Y: 20, Width: 1000, Height: 700}
	big := normal
	big.Maximized = true
	for _, c := range []struct {
		name   string
		change func(*core.Environment)
		want   place
	}{{"maximized", maximized, big}, {"full screen", fullScreen, normal}, {"minimized", minimized, normal}} {
		t.Run(c.name, func(t *testing.T) {
			f := startFrame(t, "")
			f.report(10, 20, nil)
			f.Advance(time.Second)
			f.report(0, 0, c.change)
			f.Advance(time.Second)
			f.want(t, "together", c.want)

			// Back at a new frame.
			f.report(50, 60, restored)
			f.Advance(time.Second)
			f.want(t, "restored", place{X: 50, Y: 60, Width: 1000, Height: 700})

			// The state may arrive after the frame that goes with it.
			f.report(0, 0, nil)
			f.Advance(200 * time.Millisecond)
			f.report(-1, 0, c.change)
			f.Advance(time.Second)
			f.want(t, "state last", place{X: 50, Y: 60, Width: 1000, Height: 700, Maximized: c.want.Maximized})
		})
	}
}

// Minimizing a maximized window, or taking it into full screen, leaves it maximized for the next launch.
func TestMinimizedWindowStaysMaximized(t *testing.T) {
	const file = `{"x":10,"y":20,"width":1000,"height":700,"maximized":true}`
	for name, change := range map[string]func(*core.Environment){"minimized": minimized, "full screen": fullScreen} {
		t.Run(name, func(t *testing.T) {
			f := startFrame(t, file)
			f.report(0, 0, func(env *core.Environment) { env.Maximized = false; change(env) })
			f.Advance(time.Second)
			f.want(t, name, place{X: 10, Y: 20, Width: 1000, Height: 700, Maximized: true})
		})
	}
}
