//go:build darwin || windows

// Command spruce is the Spruce desktop app: a disk cleaner and system maintenance tool for macOS and Windows.
//
// main does four things, in this order: it serves the elevated child when started with elevate.Flag (before any NSGo code runs), it runs the command line when the first argument is one of its commands or looks like one (launchKindOf; without the single-instance lock or any UI), it takes the single-instance lock in the data folder (macOS; on Windows nsgo.Run does its part), and it wires the engine into the UI (wire) and runs it with nsgo.Run (runApp). A start that fails shows why in a small window.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/cli"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/elevate"
	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/schedule"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/trash"
	"spruce/apps/spruce/internal/engine/undo"
	"spruce/apps/spruce/internal/host/datadir"
	"spruce/apps/spruce/internal/host/instance"
	"spruce/apps/spruce/internal/host/logfile"
	"spruce/apps/spruce/internal/host/loginitem"
	"spruce/apps/spruce/internal/ui/shell"
)

// trayIcon and trayAlertIcon are the template images of the icon in the menu bar or the notification area (36 by 36 pixels, 18 points at 2x), the second for low space; they live here because go:embed cannot reach outside a package's folder.
var (
	//go:embed assets/tray.png
	trayIcon []byte
	//go:embed assets/tray-alert.png
	trayAlertIcon []byte
)

// fonts are the app's own, under resources; package kit names them.
var fonts = []string{"fonts/Inter-Regular.ttf", "fonts/Inter-Medium.ttf", "fonts/Inter-SemiBold.ttf", "fonts/Inter-Bold.ttf"}

// backgroundGrace is how long main waits for the background work to stop after the app quits; cleanGrace is how long it gives a running clean to finish its current item and record what it did. handoffWait is how long a copy started meanwhile waits for the one that is ending: all of that and a little for the rest.
const (
	backgroundGrace = 2 * time.Second
	cleanGrace      = 30 * time.Second
	handoffWait     = cleanGrace + backgroundGrace + 2*time.Second
)

// launchKind is what a start of the executable is: the elevated child, the command line or the app.
type launchKind int

const (
	launchChild launchKind = iota
	launchCommand
	launchApp
)

// launchKindOf tells the starts apart by their arguments (os.Args[1:]), in this order: the elevated child, then the command line, then the app. The elevated child's arguments never reach the command line, whatever follows elevate.Flag. A first argument that only looks like a command (a typo such as "scna") is the command line too, which says the command is unknown instead of opening the app: Finder, Explorer, the login item, the elevated child and the single-instance hand-off only ever pass dash flags or paths, never a bare lowercase word.
func launchKindOf(args []string) launchKind {
	switch {
	case elevate.IsChild(args):
		return launchChild
	case cli.IsCommand(args), len(args) > 0 && commandWord(args[0]):
		return launchCommand
	}
	return launchApp
}

// commandWord reports whether s has the shape of a command: a lowercase letter, then lowercase letters, digits and hyphens (^[a-z][a-z0-9-]*$).
func commandWord(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for _, c := range []byte(s) {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	runner := execx.OSRunner{}
	tasks := maintenance.PlatformTasks()

	switch launchKindOf(os.Args[1:]) {
	// The elevated child: the same executable relaunched with administrator rights by elevate.ProcessElevator. It accepts only the IDs of this catalog's admin tasks, runs them and exits without starting any UI.
	case launchChild:
		var adminIDs []string
		for _, t := range tasks {
			if t.NeedsAdmin {
				adminIDs = append(adminIDs, t.ID)
			}
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		code := elevate.ServeChild(ctx, os.Args[1:], adminIDs, maintenance.ElevatedHandler(tasks, maintenance.Env{Runner: runner, Log: logger}))
		stop()
		os.Exit(code)

	// The command line: the same executable with a command as its first argument. It never takes the single-instance lock nor talks to a running app; it shares only the clean lock with it.
	case launchCommand:
		// Spruce.exe is a GUI program; the shell's console has to be attached before anything is written.
		cli.AttachConsole()
		cliLog := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
		os.Exit(runCLI(os.Args[1:], cliLog, runner))

	case launchApp:
		runApp(runner, tasks)
	}
}

// runApp runs the app until it quits. Everything it logs goes to the log file and to stderr.
func runApp(runner execx.Runner, tasks []maintenance.TaskImpl) {
	e, err := locate()
	if err != nil {
		// There is no logger yet because its directory is one of the paths being located.
		nsgo.Run(shell.StartupFailure(err, ""), nsgo.Fonts(fonts...), nsgo.WindowSize(shell.FailureWidth, shell.FailureHeight))
		return
	}
	logsDir := core.AppDirs(appID).Logs
	if logsDir == "" {
		logsDir = filepath.Join(e.dataDir, "logs")
	}
	file := logfile.New(logsDir, os.Stderr)
	defer file.Close()
	// The file goes first: io.MultiWriter ends at the first writer that fails, and Spruce.exe, a GUI program, has no stderr.
	logger := slog.New(slog.NewTextHandler(io.MultiWriter(file, os.Stderr), nil))
	// The settings, history and health stores log to the default logger.
	slog.SetDefault(logger)

	s := &session{log: logger}
	base := []nsgo.Option{
		nsgo.Fonts(fonts...),
		nsgo.OnError(s.uiFailed),
	}
	// fail shows a start that failed before nsgo.Run, in place of the app.
	fail := func(err error, dir string) {
		nsgo.Run(s.failure(err, dir), append(base, nsgo.WindowSize(shell.FailureWidth, shell.FailureHeight))...)
	}

	e.logsDir, e.runner, e.tasks, e.log = logsDir, runner, tasks, logger

	opts := append(base, nsgo.WindowSize(1280, 820), nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 960, MinHeight: 680}))

	if runtime.GOOS == "windows" {
		// NSGo keeps one copy per session there and hands later launches to it, Jump List tasks included, and the installer runs Spruce for errands of NSGo's. Neither runs the app function, so only that touches the disk.
		nsgo.Run(s.open(e), opts...)
		s.end(cleanGrace, backgroundGrace)
		return
	}

	if _, err := datadir.Ensure(); err != nil {
		fail(err, e.dataDir)
		return
	}
	inst, first, err := instance.Acquire(e.dataDir, handoffWait)
	switch {
	case err != nil:
		logger.Warn("single instance: running without the lock", "err", err)
	case !first:
		return // the running copy was told to come to the front
	}
	if inst != nil {
		defer func() {
			if err := inst.Close(); err != nil {
				logger.Warn("release the single-instance lock", "err", err)
			}
		}()
	}
	deps, err := wireApp(e)
	if err != nil {
		fail(err, "")
		return
	}
	deps.Instance = inst
	// The Apple event that says the system opened Spruce at login is read as the app finishes launching, so the observer goes in before nsgo.Run.
	loginitem.WatchLaunch()
	refreshLoginItem(logger)
	// Staying in the menu bar, Spruce starts out of the Dock, so its icon never flashes there at a login start; opening the window shows it.
	if s := deps.Stores.Settings.Get(); s.KeepsRunning(runtime.GOOS) && s.HasTrayIcon(runtime.GOOS) {
		opts = append(opts, nsgo.HideDock())
	}
	nsgo.Run(s.app(deps), opts...)
	s.end(cleanGrace, backgroundGrace)
}

// refreshLoginItem brings a login item an earlier build made up to date.
func refreshLoginItem(log *slog.Logger) {
	if err := loginitem.New(appID).Refresh(); err != nil {
		log.Warn("login item: add the login argument", "err", err)
	}
}

// locate finds the running executable and the user's home and data folders, making nothing.
func locate() (env, error) {
	exe, err := os.Executable()
	if err != nil {
		return env{}, err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return env{}, err
	}
	if err := ensureWorkingDir(exe); err != nil {
		return env{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return env{}, fmt.Errorf("locate user home directory: %w", err)
	}
	dataDir, err := datadir.Path()
	if err != nil {
		return env{}, fmt.Errorf("locate data directory: %w", err)
	}
	return env{home: home, dataDir: dataDir, exe: exe}, nil
}

// ensureWorkingDir repairs a stale working directory before NSGo starts. Explorer, a login entry or an installer can launch Spruce with a working directory that was removed during an upgrade. NSGo touches the working directory before it calls the app function, so waiting for s.open would leave the user with only Windows' generic path error.
func ensureWorkingDir(exe string) error {
	return ensureWorkingDirWith(exe, os.Getwd, os.Chdir)
}

func ensureWorkingDirWith(exe string, getwd func() (string, error), chdir func(string) error) error {
	if _, err := getwd(); err == nil {
		return nil
	}
	fallback := filepath.Dir(exe)
	if err := chdir(fallback); err != nil {
		return fmt.Errorf("working directory is unavailable; could not use executable directory %q: %w", fallback, err)
	}
	return nil
}

// wireApp is wire with what only the app itself has.
func wireApp(e env) (shell.Deps, error) {
	deps, err := wire(e)
	if err != nil {
		return shell.Deps{}, err
	}
	deps.SetMainView = nsgo.SetMainView
	deps.TrayIcon, deps.TrayAlertIcon = trayIcon, trayAlertIcon
	deps.LaunchedAtLogin = loginitem.LaunchedAtLogin
	return deps, nil
}

// session is one run of the app: what its app function started, which end then stops.
type session struct {
	log        *slog.Logger
	activity   *schedule.Activity
	background sync.WaitGroup
	// ran is set as the app function starts the app. NSGo returns without calling it when a running copy took the launch or the installer ran an errand.
	ran atomic.Bool
}

// app is the app function over deps.
func (s *session) app(deps shell.Deps) func(app *core.Scope) {
	s.activity = deps.Activity
	deps.Background = tracked(&s.background, deps.Background)
	run := shell.App(deps)
	return func(app *core.Scope) {
		s.ran.Store(true)
		run(app)
	}
}

// open is the app function that makes the data folder and wires the app itself, showing what went wrong when either fails.
func (s *session) open(e env) func(app *core.Scope) {
	return func(app *core.Scope) {
		if _, err := datadir.Ensure(); err != nil {
			nsgo.SetMainView(app, s.failure(err, e.dataDir))
			return
		}
		deps, err := wireApp(e)
		if err != nil {
			nsgo.SetMainView(app, s.failure(fmt.Errorf("wire app using data directory %q: %w", e.dataDir, err), ""))
			return
		}
		refreshLoginItem(s.log)
		s.app(deps)(app)
	}
}

// failure logs a start that failed with err and returns the view that shows it; dir is the data folder when that is the cause (shell.StartupFailure).
func (s *session) failure(err error, dir string) func(cx *core.Scope) core.Node {
	s.log.Error("start", "err", err)
	return shell.StartupFailure(err, dir)
}

// uiFailed logs a failure of the UI nothing caught, a panic with its stack.
func (s *session) uiFailed(err error) {
	var p *core.PanicError
	if errors.As(err, &p) {
		s.log.Error("the UI panicked", "panic", p.Value, "stack", string(p.Stack))
		return
	}
	s.log.Error("the UI failed", "err", err)
}

// end stops what the app started, once nsgo.Run has returned, waiting up to clean for a running clean and up to background for the background work. It returns at once when the app never ran.
func (s *session) end(clean, background time.Duration) {
	if !s.ran.Load() {
		return
	}
	// A quit the user asked for waited for the clean; one the system forced, as at logout, did not: the clean stops after its current item and still writes its history.
	s.activity.Shutdown()
	if !s.activity.Wait(clean) {
		s.log.Warn("a clean did not stop in time")
	}
	// The app's OnQuit cancelled the background work; give it a moment to stop before the lock goes.
	done := make(chan struct{})
	go func() {
		s.background.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(background):
		s.log.Warn("background work did not stop in time")
	}
}

// tracked wraps each of work so wg counts it while it runs.
func tracked(wg *sync.WaitGroup, work []func(ctx context.Context)) []func(ctx context.Context) {
	out := make([]func(ctx context.Context), len(work))
	for i, w := range work {
		wg.Add(1)
		out[i] = func(ctx context.Context) {
			defer wg.Done()
			w(ctx)
		}
	}
	return out
}

// interruptContext is cancelled by the first Ctrl+C, SIGTERM or SIGHUP (the terminal window closed, the SSH session lost), or by the console Spruce.exe joined on Windows, so a scan stops and a clean finishes its current item and records what it did. The signals then get their default behaviour back: a second one ends a command that does not stop (a scan stuck on a stalled network volume, a tool that ignores cancellation) instead of being swallowed.
func interruptContext() (context.Context, context.CancelFunc) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		select {
		case <-ctx.Done():
		case <-cli.Interrupted():
		}
		stop()
	}()
	return ctx, stop
}

// runCLI runs a command of the command line over the app's engine (wireEngine) and returns its exit code. Ctrl+C, SIGTERM and SIGHUP cancel it: a scan stops, a clean stops after its current item and still records what it did. A broken pipe on stdout or stderr does not end it: writes fail and the clean goes on. Run as root (sudo) it refuses everything before it opens the data folder. Logs go to stderr, warnings and errors only.
func runCLI(args []string, log *slog.Logger, runner execx.Runner) int {
	slog.SetDefault(log)
	if asRoot() {
		return cli.RefuseRoot(cli.Language("", os.Getenv), args, os.Stdout, os.Stderr)
	}
	if runtime.GOOS != "windows" {
		signal.Ignore(syscall.SIGPIPE)
	}
	ctx, stop := interruptContext()
	defer stop()
	home, err := os.UserHomeDir()
	if err != nil {
		log.Error("home folder", "err", err)
		return cli.ExitFailed
	}
	d := cli.Deps{Version: appVersion(), Home: home, Language: cli.Language(settingsLanguage(), os.Getenv), GOOS: runtime.GOOS, CanRestore: trash.CanRestore()}
	d.Engine = func(sources []string) (cli.Engine, error) {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		if exe, err = filepath.EvalSymlinks(exe); err != nil {
			return nil, err
		}
		dataDir, err := datadir.Ensure()
		if err != nil {
			return nil, err
		}
		eng, err := wireEngine(env{home: home, dataDir: dataDir, exe: exe, runner: runner, log: log, sources: sources})
		if err != nil {
			return nil, err
		}
		return cliEngine{eng}, nil
	}
	return cli.Main(ctx, args, d, os.Stdout, os.Stderr)
}

// settingsLanguage is the language chosen in the settings, "" when they leave it to the system or cannot be read. It only reads the file, as help and a usage error need the language without building the engine, which makes the data folder and keeps a copy of a corrupt file.
func settingsLanguage() string {
	dataDir, err := datadir.Path()
	if err != nil {
		return ""
	}
	return languageIn(filepath.Join(dataDir, settingsFile))
}

// languageIn is settingsLanguage of the settings file at path.
func languageIn(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var s settings.AppSettings
	if err := json.Unmarshal(data, &s); err != nil {
		return ""
	}
	return settings.Normalize(s, "").General.Language
}

// asRoot reports whether the command line runs as root (sudo) on macOS.
func asRoot() bool { return runtime.GOOS != "windows" && os.Geteuid() == 0 }

// cliEngine is the command line's view of the engine: 概览's foreground merged scan, cleaned as the command line through app.Cleanup.
type cliEngine struct{ e engine }

func (c cliEngine) Scan(ctx context.Context, progress func(cleanup.Progress)) (cleanup.ScanResult, error) {
	return c.e.cleanups.Scan(ctx, app.CleanerSmartScan, progress)
}

func (c cliEngine) InstalledApps(ctx context.Context) ([]string, error) {
	return c.e.installedApps(ctx)
}

func (c cliEngine) Settings() settings.AppSettings { return c.e.settings.Get() }

func (c cliEngine) SettingsProblem() settings.LoadProblem { return c.e.settings.Problem() }

func (c cliEngine) Clean(ctx context.Context, req cleanup.CleanRequest, opts app.CleanOptions, progress func(cleanup.Progress)) (app.CleanRun, error) {
	return c.e.cleanups.CleanWith(ctx, app.CleanerSmartScan, req, opts, progress)
}

func (c cliEngine) History(limit int) ([]history.Run, error) { return c.e.historySvc.List(limit) }

func (c cliEngine) Restorable(runs []history.Run, now time.Time) map[string]bool {
	return c.e.historySvc.Restorable(runs, now)
}

func (c cliEngine) Entry(runID string) (undo.Entry, error) { return c.e.ledger.Load(runID) }

func (c cliEngine) Restore(ctx context.Context, runID string) (app.RestoreOutcome, error) {
	return c.e.restore.Run(ctx, runID)
}

func (c cliEngine) RecoverInterrupted(ctx context.Context) {
	app.RecoverInterrupted(ctx, c.e.ledger, c.e.history, c.e.activity, slog.Default())
}
