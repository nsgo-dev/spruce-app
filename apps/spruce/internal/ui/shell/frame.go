package shell

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// frameFile is where the window's place is kept in the data folder.
const frameFile = "window.json"

// frameSettle is how long the window must stay as it is before its place is kept. macOS moves a window into full screen before it reports it full screen, so a frame counts only with the state that follows it.
const frameSettle = time.Second

// windowPlace is where the main window opens: the last frame it had while neither maximized, minimized nor in full screen, zero when it never had one, and whether it is maximized over that.
type windowPlace struct {
	frame     core.WindowFrame
	maximized bool
}

// savedFrame is window.json: the window's top left corner from the main screen's top left and its outer size, in points, and whether it was maximized over that, which files of earlier versions leave out.
type savedFrame struct {
	X         float32 `json:"x"`
	Y         float32 `json:"y"`
	Width     float32 `json:"width"`
	Height    float32 `json:"height"`
	Maximized bool    `json:"maximized"`
}

// loadPlace returns the place kept in the data folder, and false when there is none or it cannot be read. NSGo brings a frame no screen shows back into reach.
func loadPlace(dataDir string) (windowPlace, bool) {
	if dataDir == "" {
		return windowPlace{}, false
	}
	data, err := os.ReadFile(filepath.Join(dataDir, frameFile))
	if err != nil {
		return windowPlace{}, false
	}
	var f savedFrame
	if json.Unmarshal(data, &f) != nil {
		return windowPlace{}, false
	}
	p := windowPlace{maximized: f.Maximized}
	if f.Width > 0 && f.Height > 0 {
		p.frame = core.WindowFrame{X: core.Points(f.X), Y: core.Points(f.Y), Move: true, Width: core.Points(f.Width), Height: core.Points(f.Height)}
	}
	return p, p != windowPlace{}
}

// savePlace keeps p in the data folder.
func savePlace(dataDir string, p windowPlace) error {
	f := p.frame
	data, err := json.Marshal(savedFrame{X: float32(f.X), Y: float32(f.Y), Width: float32(f.Width), Height: float32(f.Height), Maximized: p.maximized})
	if err != nil {
		return err
	}
	tmp := filepath.Join(dataDir, frameFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dataDir, frameFile)); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	return nil
}

// frameKeeper restores the main window's place and keeps it as it changes.
type frameKeeper struct {
	app     *core.Scope
	dataDir string
	log     *slog.Logger
	// place is what the next launch opens, saved what the file holds.
	place, saved windowPlace
	// now is the window as last reported; away is set while it is minimized or in full screen, which says nothing about its place.
	now  windowPlace
	away bool
	stop func() bool
}

// keepFrame has the main window open where it was, so it must run before the window opens, and saves its place as it settles and as the app quits; "" for dataDir keeps none.
func keepFrame(app *core.Scope, dataDir string, log *slog.Logger) *frameKeeper {
	k := &frameKeeper{app: app, dataDir: dataDir, log: log, stop: func() bool { return false }}
	if p, ok := loadPlace(dataDir); ok {
		k.place, k.saved = p, p
		desktop.SetMainWindowFrame(app, p.frame)
		desktop.SetMainWindowMaximized(app, p.maximized)
	}
	app.OnQuit(func(context.Context) { k.settle() })
	return k
}

// follow reports the window cx is in to k while cx lives.
func (k *frameKeeper) follow(cx *core.Scope) {
	cx.Effect(func() {
		now := windowPlace{frame: desktop.Frame(cx), maximized: desktop.Maximized(cx)}
		away := desktop.FullScreen(cx) || desktop.Minimized(cx)
		if now.frame.Width <= 0 {
			return
		}
		k.now, k.away = now, away
		k.stop()
		// The app's timer, not the window's: a window closed at once still leaves its place.
		k.app.Run(func() { k.stop = k.app.AfterFunc(frameSettle, k.settle) })
	})
}

// settle takes the window as it is now for its place and saves that when it changed.
func (k *frameKeeper) settle() {
	k.stop()
	switch {
	case k.away || k.now.frame.Width <= 0:
	case k.now.maximized:
		k.place.maximized = true
	default:
		k.place = k.now
	}
	if k.dataDir == "" || k.place == k.saved {
		return
	}
	if err := savePlace(k.dataDir, k.place); err != nil {
		k.log.Warn("save window frame", "err", err)
		return
	}
	k.saved = k.place
}
