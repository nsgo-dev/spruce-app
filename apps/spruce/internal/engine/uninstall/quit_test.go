package uninstall

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// fakeSession is a session whose apps are open with their executables running until they are asked to quit; an app in refuse stays.
type fakeSession struct {
	mu     sync.Mutex
	open   []OpenApp
	refuse map[int]bool
	asked  []int
	// also are executables that run whatever is asked.
	also []string
}

func (s *fakeSession) Open() ([]OpenApp, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.open), nil
}

// leave closes the app with process ID pid.
func (s *fakeSession) leave(pid int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open = slices.DeleteFunc(s.open, func(o OpenApp) bool { return o.PID == pid })
}

func (s *fakeSession) Quit(pid int) bool {
	s.asked = append(s.asked, pid)
	if !s.refuse[pid] {
		s.leave(pid)
	}
	return true
}

func (s *fakeSession) processes(context.Context) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.also)
	for _, o := range s.open {
		out = append(out, filepath.Join(o.Path, "Contents", "MacOS", "main"))
	}
	return out, nil
}

// quitEngine is an engine that lists one app, Foo at the path returned, in the session s.
func quitEngine(t *testing.T, s *fakeSession) (*Engine, string) {
	path := filepath.Join(t.TempDir(), "Foo.app")
	mkdir(t, path)
	e := New(Config{Processes: s.processes, Session: s})
	e.apps["foo"] = App{ID: "foo", Name: "Foo", Path: path}
	return e, path
}

func TestQuitAsksTheAppThenWhatIsInsideIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &fakeSession{}
		e, path := quitEngine(t, s)
		other := filepath.Join(filepath.Dir(path), "Foo.app Helper", "Bar.app")
		s.open = []OpenApp{{PID: 30, Path: filepath.Join(path, "Contents", "Library", "LoginItems", "Menu.app")}, {PID: 20, Path: path}, {PID: 21, Path: path + string(filepath.Separator)},
			{PID: 40, Path: other}, {PID: os.Getpid(), Path: path}}
		s.also = nil
		// Spruce is never asked, so as the app it would never be gone: take its line out once the others are asked.
		time.AfterFunc(5*time.Second, func() { s.leave(os.Getpid()) })
		got, err := e.Quit(t.Context(), "foo")
		if err != nil || got != QuitGone {
			t.Fatalf("Quit = %q, %v", got, err)
		}
		if want := []int{20, 21, 30}; !slices.Equal(s.asked, want) {
			t.Errorf("asked %v, want %v", s.asked, want)
		}
	})
}

// An app that asks about unsaved work can close just before the wait ends; what is inside it is asked all the same.
func TestQuitAsksTheHelperOfAnAppThatClosesLate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &fakeSession{refuse: map[int]bool{20: true}}
		e, path := quitEngine(t, s)
		s.open = []OpenApp{{PID: 20, Path: path}, {PID: 30, Path: filepath.Join(path, "Contents", "Library", "LoginItems", "Menu.app")}}
		time.AfterFunc(quitWait-2*time.Second, func() { s.leave(20) })
		got, err := e.Quit(t.Context(), "foo")
		if err != nil || got != QuitGone {
			t.Fatalf("Quit = %q, %v", got, err)
		}
		if want := []int{20, 30}; !slices.Equal(s.asked, want) {
			t.Errorf("asked %v, want %v", s.asked, want)
		}
	})
}

func TestQuitOutcomes(t *testing.T) {
	for name, c := range map[string]struct {
		session func(path string) *fakeSession
		want    QuitOutcome
		// within is how long the answer may take, asked how many requests it may send.
		within time.Duration
		asked  int
	}{
		"already gone": {func(string) *fakeSession { return &fakeSession{} }, QuitGone, 0, 0},
		"asks to save": {func(path string) *fakeSession {
			return &fakeSession{open: []OpenApp{{PID: 20, Path: path}}, refuse: map[int]bool{20: true}}
		}, QuitOpen, quitWait, 1},
		"a helper alone": {func(path string) *fakeSession {
			return &fakeSession{also: []string{filepath.Join(path, "Contents", "Library", "helperd")}}
		}, QuitBackground, helperWait, 0},
		"a helper that stays": {func(path string) *fakeSession {
			return &fakeSession{open: []OpenApp{{PID: 30, Path: filepath.Join(path, "Contents", "Menu.app")}}, refuse: map[int]bool{30: true}}
		}, QuitBackground, quitWait, 1},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := &fakeSession{}
				e, path := quitEngine(t, s)
				from := c.session(path)
				s.open, s.refuse, s.also = from.open, from.refuse, from.also
				start := time.Now()
				got, err := e.Quit(t.Context(), "foo")
				if err != nil || got != c.want {
					t.Fatalf("Quit = %q, %v, want %q", got, err, c.want)
				}
				if took := time.Since(start); took != c.within {
					t.Errorf("answered after %v, want %v", took, c.within)
				}
				if len(s.asked) != c.asked {
					t.Errorf("asked %v", s.asked)
				}
			})
		})
	}
}

func TestQuitRefuses(t *testing.T) {
	s := &fakeSession{}
	e, path := quitEngine(t, s)
	if _, err := e.Quit(t.Context(), "bar"); !errors.Is(err, ErrUnknownApp) {
		t.Errorf("an app that is not listed: %v", err)
	}
	s.open = []OpenApp{{PID: 20, Path: path}}
	s.refuse = map[int]bool{20: true}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := e.Quit(ctx, "foo"); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled wait: %v", err)
	}
	e.cfg.Session = nil
	if _, err := e.Quit(t.Context(), "foo"); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("without a session: %v", err)
	}
	if err := e.Show(t.Context(), "foo"); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Show without a session: %v", err)
	}
}
