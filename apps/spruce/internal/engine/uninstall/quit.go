package uninstall

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/msg"
)

// QuitOutcome is what asking an app to quit came to.
type QuitOutcome string

const (
	// QuitGone means nothing of the app runs any more.
	QuitGone QuitOutcome = "gone"
	// QuitOpen means the app is still open after the wait: it may be asking about unsaved work.
	QuitOpen QuitOutcome = "open"
	// QuitBackground means the app itself is closed, but a helper of it goes on, such as one launchd starts again.
	QuitBackground QuitOutcome = "background"
)

// OpenApp is an app open in the user's session.
type OpenApp struct {
	PID int
	// Path is its bundle.
	Path string
}

// Session is the user's login session, whose open apps can be asked to quit.
type Session interface {
	// Open lists the open apps, the ones without a Dock icon too.
	Open() ([]OpenApp, error)
	// Quit asks the app with process ID pid to quit, as its own Quit command does, so it can still ask about unsaved work or refuse. It reports whether the request was sent.
	Quit(pid int) bool
}

const (
	// quitPoll is how often Quit looks whether the app is gone.
	quitPoll = 500 * time.Millisecond
	// quitWait is how long an app gets to quit before Quit answers that it is still open.
	quitWait = 15 * time.Second
	// helperWait is how long what an app started may outlive it before it counts as running on its own.
	helperWait = 3 * time.Second
)

// Quit asks the app with ID appID to quit and waits until nothing of it runs, for at most quitWait, or a little longer when the app closes near its end. It only asks: a process that does not answer is never killed. The apps inside its bundle, such as a menu bar helper, are asked only once the app itself is not open. Elsewhere than on macOS it returns errors.ErrUnsupported: a program's uninstaller sees to that there.
func (e *Engine) Quit(ctx context.Context, appID string) (QuitOutcome, error) {
	app, err := e.app(appID)
	if err != nil {
		return "", err
	}
	if e.cfg.Session == nil || app.Path == "" {
		return "", errors.ErrUnsupported
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	tick := time.NewTicker(quitPoll)
	defer tick.Stop()
	asked := map[int]bool{}
	started := time.Now()
	// seen is when an app was last open there, and helpersFrom from when the ones inside the bundle are asked.
	seen, helpersFrom := started, started
	for {
		exes, err := e.cfg.Processes(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", cleanup.NewUserError(msg.New("cleaners.appRunningUnknown", msg.Args{"app": app.Name}), err)
		}
		if !runningIn(exes, app.Path) {
			return QuitGone, nil
		}
		open, err := e.cfg.Session.Open()
		if err != nil {
			return "", fmt.Errorf("uninstall: list open apps: %w", err)
		}
		main, helpers := openIn(open, app.Path)
		now := time.Now()
		if len(main) > 0 {
			helpersFrom = now.Add(helperWait)
		}
		ask := main
		if len(main) == 0 && !now.Before(helpersFrom) {
			ask = helpers
		}
		if len(main)+len(helpers) > 0 {
			seen = now
		}
		for _, pid := range ask {
			if !asked[pid] && e.cfg.Session.Quit(pid) {
				asked[pid] = true
			}
		}
		switch {
		case now.Sub(seen) >= helperWait, len(main) == 0 && now.Sub(started) >= quitWait && now.Sub(helpersFrom) >= helperWait:
			return QuitBackground, nil
		case len(main) > 0 && now.Sub(started) >= quitWait:
			return QuitOpen, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-tick.C:
		}
	}
}

// Show brings the app with ID appID to the front, for one that asks something before it quits. An app that is no longer running stays closed.
func (e *Engine) Show(ctx context.Context, appID string) error {
	app, err := e.app(appID)
	if err != nil {
		return err
	}
	if e.cfg.Session == nil || app.Path == "" {
		return errors.ErrUnsupported
	}
	exes, err := e.cfg.Processes(ctx)
	if err != nil {
		return err
	}
	if !runningIn(exes, app.Path) {
		return nil
	}
	_, err = e.cfg.Runner.Run(ctx, execx.Command{Name: "/usr/bin/open", Args: []string{app.Path}})
	return err
}

// openIn returns the process IDs of the open apps that are the bundle at path and of those inside it. Spruce itself is never among them.
func openIn(open []OpenApp, path string) (main, inner []int) {
	own := os.Getpid()
	bundle, statErr := os.Stat(path)
	for _, o := range open {
		if o.PID <= 1 || o.PID == own || o.Path == "" {
			continue
		}
		same := filepath.Clean(o.Path) == filepath.Clean(path)
		if !same && statErr == nil {
			// The session may know the bundle by another way to write its path.
			info, err := os.Stat(o.Path)
			same = err == nil && os.SameFile(bundle, info)
		}
		switch {
		case same:
			main = append(main, o.PID)
		case inside(o.Path, path):
			inner = append(inner, o.PID)
		}
	}
	return main, inner
}
