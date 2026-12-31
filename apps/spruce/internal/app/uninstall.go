package app

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/schedule"
	"spruce/apps/spruce/internal/engine/undo"
	"spruce/apps/spruce/internal/engine/uninstall"
)

// UninstallEngine is what the Uninstall service needs of the engine; *uninstall.Engine implements it, tests pass a fake.
type UninstallEngine interface {
	Apps(ctx context.Context) ([]uninstall.App, error)
	Details(ctx context.Context, emit func(uninstall.Details)) error
	Plan(ctx context.Context, appID string) (uninstall.Plan, error)
	Quit(ctx context.Context, appID string) (uninstall.QuitOutcome, error)
	Show(ctx context.Context, appID string) error
	Remove(ctx context.Context, req uninstall.Request, progress func(cleanup.Progress)) (uninstall.Result, error)
	RunUninstaller(ctx context.Context, appID string, started func()) (uninstall.UninstallerResult, error)
	CheckRemoved(appID string) (uninstall.UninstallerResult, error)
}

var _ UninstallEngine = (*uninstall.Engine)(nil)

// UninstallUsage is what is known about when an app was last used.
type UninstallUsage string

const (
	// UninstallUsed means lastUsed is set.
	UninstallUsed UninstallUsage = "used"
	// UninstallNeverUsed means Spotlight knows the app but has no record of it being opened.
	UninstallNeverUsed UninstallUsage = "never"
	// UninstallUsageUnknown means there is no information.
	UninstallUsageUnknown UninstallUsage = "unknown"
)

// UninstallApp is one app of the 应用卸载 list.
type UninstallApp struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	// BundleID is the app's bundle identifier (macOS).
	BundleID string `json:"bundleId,omitempty"`
	// Publisher is the program's publisher (Windows).
	Publisher string `json:"publisher,omitempty"`
	// Path is the .app bundle (macOS) or the install folder, when known (Windows).
	Path string `json:"path,omitempty"`
	// AppStore marks a Mac App Store app.
	AppStore bool `json:"appStore"`
	// Running is set when the app runs now; on macOS it cannot be uninstalled until it quits.
	Running bool `json:"running"`
	// InstallDate is when the program was installed (Windows), when it says.
	InstallDate time.Time `json:"installDate,omitzero"`
}

// UninstallAppDetails is one update of an app's details, streamed by Measure. Only the fields it carries are set.
type UninstallAppDetails struct {
	ID string `json:"id"`
	// Size is the space the app takes, in bytes.
	Size *int64 `json:"size,omitempty"`
	// Usage, with LastUsed when used.
	Usage    UninstallUsage `json:"usage,omitempty"`
	LastUsed time.Time      `json:"lastUsed,omitzero"`
	// Icon is a data: URL of a PNG.
	Icon string `json:"icon,omitempty"`
}

// UninstallLeftoverKind is where a leftover lies.
type UninstallLeftoverKind string

const (
	UninstallKindApp             UninstallLeftoverKind = "app"
	UninstallKindSupport         UninstallLeftoverKind = "support"
	UninstallKindCaches          UninstallLeftoverKind = "caches"
	UninstallKindPreferences     UninstallLeftoverKind = "preferences"
	UninstallKindContainers      UninstallLeftoverKind = "containers"
	UninstallKindGroupContainers UninstallLeftoverKind = "groupContainers"
	UninstallKindSavedState      UninstallLeftoverKind = "savedState"
	UninstallKindHTTPStorage     UninstallLeftoverKind = "httpStorage"
	UninstallKindWebKit          UninstallLeftoverKind = "webkit"
	UninstallKindLogs            UninstallLeftoverKind = "logs"
	UninstallKindCookies         UninstallLeftoverKind = "cookies"
	UninstallKindLaunchAgents    UninstallLeftoverKind = "launchAgents"
	UninstallKindAppData         UninstallLeftoverKind = "appData"
	UninstallKindLocalAppData    UninstallLeftoverKind = "localAppData"
	UninstallKindPrograms        UninstallLeftoverKind = "programs"
)

// UninstallLeftover is one file or folder offered with an app.
type UninstallLeftover struct {
	ID   string                `json:"id"`
	Path string                `json:"path"`
	Kind UninstallLeftoverKind `json:"kind"`
	Size int64                 `json:"size"`
	Dir  bool                  `json:"dir"`
	// Selected is whether it starts checked.
	Selected bool `json:"selected"`
	// Note is an optional short line.
	Note msg.Msg `json:"note,omitzero"`
}

// UninstallPlan is what uninstalling an app would move to the Trash.
type UninstallPlan struct {
	AppID string `json:"appId"`
	// Bundle is the app itself (macOS); null on Windows.
	Bundle    *UninstallLeftover  `json:"bundle"`
	Leftovers []UninstallLeftover `json:"leftovers"`
	// Denied counts locations that could not be read, so the list may be incomplete.
	Denied  int64 `json:"denied"`
	Running bool  `json:"running"`
	// SharedWith is another installed copy of the app whose files the leftovers may be; they then start unchecked.
	SharedWith string `json:"sharedWith,omitempty"`
}

// UninstallQuit is what asking an app to quit came to.
type UninstallQuit string

const (
	// UninstallQuitGone means nothing of the app runs any more.
	UninstallQuitGone UninstallQuit = "gone"
	// UninstallQuitOpen means the app is still open: it may be asking about unsaved work.
	UninstallQuitOpen UninstallQuit = "open"
	// UninstallQuitBackground means the app is closed, but a helper of it goes on.
	UninstallQuitBackground UninstallQuit = "background"
)

// UninstallRequest names what Remove moves to the Trash: the planned app's bundle (always, on macOS) and the leftovers by ID.
type UninstallRequest struct {
	AppID       string   `json:"appId"`
	LeftoverIDs []string `json:"leftoverIds"`
}

// UninstallOutcome is what Remove did.
type UninstallOutcome struct {
	App string `json:"app"`
	// BundleRemoved is set when the app is in the Trash (macOS).
	BundleRemoved bool `json:"bundleRemoved"`
	// BundleFailure explains why the app stayed; its leftovers are then left alone too.
	BundleFailure msg.Msg             `json:"bundleFailure,omitzero"`
	Result        cleanup.CleanResult `json:"result"`
	// RunID is the run of the removal, which the history and the undo ledger know it by; "" when it did nothing.
	RunID string `json:"runId,omitempty"`
	// Undoable is set when the ledger kept at least one move, so 撤销 can put the run back (macOS).
	Undoable bool `json:"undoable"`
	// NotRecorded is set when the removal could not be written to the history. 撤销 needs only the ledger, so Undoable may still be set.
	NotRecorded bool `json:"-"`
}

// UninstallerOutcome is what running a Windows program's uninstaller achieved.
type UninstallerOutcome struct {
	// Removed is set when the program is gone from the installed programs.
	Removed bool `json:"removed"`
	// Waited is false when the page stopped waiting before the uninstaller exited.
	Waited bool `json:"waited"`
	// NotRecorded is set when the run could not be written to the history.
	NotRecorded bool `json:"-"`
}

// UninstallerStatus is sent once the uninstaller runs.
type UninstallerStatus struct {
	Running bool `json:"running"`
}

// Uninstall is the controller of the 应用卸载 page: list → pick → leftovers → remove. It records each removal in the history.
type Uninstall struct {
	eng      UninstallEngine
	history  history.Store
	home     string
	log      *slog.Logger
	activity *schedule.Activity
	// ledger records what a removal moved to the Trash so it can be put back (SetUninstallLedger); nil records nothing.
	ledger *undo.Ledger
}

// NewUninstall returns the service over eng, removing inside activity's gate and recording removals in store; home shortens paths in the history.
func NewUninstall(eng UninstallEngine, store history.Store, home string, log *slog.Logger, activity *schedule.Activity) *Uninstall {
	return &Uninstall{eng: eng, history: store, home: home, log: log, activity: activity}
}

// Apps lists the installed apps, sorted by name, without their sizes, icons and last use (Measure streams those).
func (u *Uninstall) Apps(ctx context.Context) ([]UninstallApp, error) {
	apps, err := u.eng.Apps(ctx)
	if err != nil {
		return nil, u.userError(ctx, "list apps", err, msg.New("app.appsFailed", nil))
	}
	out := make([]UninstallApp, len(apps))
	for i, a := range apps {
		out[i] = UninstallApp{
			ID: a.ID, Name: a.Name, Version: a.Version, BundleID: a.BundleID, Publisher: a.Publisher,
			Path: a.Path, AppStore: a.AppStore, Running: a.Running, InstallDate: a.InstallDate,
		}
	}
	return out, nil
}

// Measure reports the size, icon and last use of every app of the last Apps call to details (nil reports nothing) as each becomes known, one call per app, and returns when all are measured. Cancelling ctx stops it.
func (u *Uninstall) Measure(ctx context.Context, details func(UninstallAppDetails)) error {
	err := u.eng.Details(ctx, func(d uninstall.Details) {
		if details != nil {
			details(detailsView(d))
		}
	})
	if err != nil {
		return u.userError(ctx, "measure apps", err, msg.New("app.appSizesFailed", nil))
	}
	return nil
}

// Leftovers finds what the app left in the user's folders and measures it with the app; the result is what Remove picks from. On Windows it answers only after the program's uninstaller removed it.
func (u *Uninstall) Leftovers(ctx context.Context, appID string) (UninstallPlan, error) {
	p, err := u.eng.Plan(ctx, appID)
	if err != nil {
		return UninstallPlan{}, u.userError(ctx, "plan", err, msg.New("app.appFilesFailed", nil))
	}
	out := UninstallPlan{AppID: p.AppID, Leftovers: make([]UninstallLeftover, len(p.Leftovers)), Denied: p.Denied, Running: p.Running, SharedWith: p.SharedWith}
	if p.Bundle != nil {
		b := leftoverView(*p.Bundle)
		out.Bundle = &b
	}
	for i, l := range p.Leftovers {
		out.Leftovers[i] = leftoverView(l)
	}
	return out, nil
}

// Quit asks an app of the last Apps call to quit, as its own Quit command does, and answers once nothing of it runs or it had its time to; the app is never made to quit (macOS).
func (u *Uninstall) Quit(ctx context.Context, appID string) (UninstallQuit, error) {
	out, err := u.eng.Quit(ctx, appID)
	if err != nil {
		return "", u.userError(ctx, "quit", err, msg.New("app.appQuitFailed", nil))
	}
	u.log.Info("asked an app to quit before uninstalling it", "app", appID, "outcome", out)
	return UninstallQuit(out), nil
}

// Show brings an app of the last Apps call to the front, for one that asks something before it quits (macOS).
func (u *Uninstall) Show(ctx context.Context, appID string) error {
	if err := u.eng.Show(ctx, appID); err != nil {
		return u.userError(ctx, "show", err, msg.New("app.appShowFailed", nil))
	}
	return nil
}

func detailsView(d uninstall.Details) UninstallAppDetails {
	out := UninstallAppDetails{ID: d.ID, Usage: UninstallUsage(d.Usage), LastUsed: d.LastUsed, Icon: d.Icon}
	if d.HasSize {
		size := d.Size
		out.Size = &size
	}
	return out
}

func leftoverView(l uninstall.Leftover) UninstallLeftover {
	return UninstallLeftover{ID: l.ID, Path: l.Path, Kind: UninstallLeftoverKind(l.Kind), Size: l.Size, Dir: l.Dir, Selected: l.Selected, Note: l.Note}
}

// Remove moves the planned app (macOS) and the chosen leftovers to the Trash, reports progress (throttled; nil reports nothing) and records the removal in the history. The app goes first; when it cannot be moved its leftovers stay too and BundleFailure says why. Cancelling ctx stops after the current item. With a ledger (macOS) every move is journaled as it happens and kept for 放回原处, each item coming back into the category root of the plan it was found in.
func (u *Uninstall) Remove(ctx context.Context, req UninstallRequest, progress func(cleanup.Progress)) (UninstallOutcome, error) {
	clean, end, err := u.activity.BeginClean(ctx)
	if err != nil {
		return UninstallOutcome{}, gateError(ctx, u.log, err)
	}
	defer end()
	runID := newRunID(time.Now())
	ctx, undoRun := beginUndo(clean, u.ledger, u.log, undo.JournalMeta{RunID: runID, Kind: history.KindUninstall, Started: time.Now()})
	// The engine runs the app and the leftovers as two cleans; the moves of both are gathered as they happen.
	var mu sync.Mutex
	var moves []cleanup.Moved
	next := cleanup.OnMoved(ctx)
	ctx = cleanup.WithOnMoved(ctx, func(m cleanup.Moved) {
		mu.Lock()
		moves = append(moves, m)
		mu.Unlock()
		next(m)
	})
	res, err := u.eng.Remove(ctx, uninstall.Request{AppID: req.AppID, LeftoverIDs: req.LeftoverIDs}, throttled(progress))
	mu.Lock()
	info := undoRun.finish(time.Now(), moves)
	mu.Unlock()
	if err != nil {
		return UninstallOutcome{}, u.userError(ctx, "remove", err, msg.New("app.uninstallFailed", nil))
	}
	out := UninstallOutcome{App: res.App, BundleRemoved: res.BundleRemoved, BundleFailure: res.BundleFailure, Result: res.Clean}
	if out.Result.Failed == nil {
		out.Result.Failed = []cleanup.Failure{}
	}
	if out.Result.Categories == nil {
		out.Result.Categories = []cleanup.CategoryOutcome{}
	}
	if !res.BundleFailure.IsZero() {
		u.log.Info("app left in place", "app", res.App, "reason", res.BundleFailure)
	}
	for _, f := range res.Clean.Failed {
		u.log.Info("uninstall left an item", "path", f.Path, "reason", f.Reason, "detail", f.Detail)
	}
	if res.Clean.Removed+len(res.Clean.Failed) > 0 || !res.BundleFailure.IsZero() {
		lines := u.removeDetails(res)
		out.NotRecorded = !u.record(history.Run{
			ID:        runID,
			Kind:      history.KindUninstall,
			StartedAt: res.Clean.StartedAt,
			EndedAt:   res.Clean.StartedAt.Add(res.Clean.Duration),
			Summary:   &history.Totals{Freed: res.Clean.Freed, Trashed: res.Clean.Trashed, Items: res.Clean.Removed, Failed: len(res.Clean.Failed)},
			Details:   history.Texts(lines),
			Lines:     lines,
			Undo:      info,
		})
		out.RunID, out.Undoable = runID, info != nil
	}
	return out, nil
}

// RunUninstaller runs a Windows program's own uninstaller, so its UI and the UAC prompt appear, reports one status once it runs (nil reports nothing), waits for it to exit and checks whether the program is gone; cancelling ctx stops the wait (never the uninstaller). The run is recorded in the history.
func (u *Uninstall) RunUninstaller(ctx context.Context, appID string, status func(UninstallerStatus)) (UninstallerOutcome, error) {
	started := time.Now()
	res, err := u.eng.RunUninstaller(ctx, appID, func() {
		if status != nil {
			status(UninstallerStatus{Running: true})
		}
	})
	if err != nil {
		return UninstallerOutcome{}, u.userError(ctx, "run uninstaller", err, msg.New("app.uninstallerFailed", nil))
	}
	app := msg.Args{"app": res.App}
	line := lineOf(msg.New("app.uninstallerRemoved", app))
	switch {
	case !res.Waited && !res.Removed:
		line = lineOf(msg.New("app.uninstallerOpened", app))
	case !res.Removed:
		line = lineOf(msg.New("app.uninstallerStill", app))
	}
	items := 0
	if res.Removed {
		items = 1
	}
	recorded := u.record(history.Run{
		ID: newRunID(started), Kind: history.KindUninstall, StartedAt: started, EndedAt: time.Now(),
		Summary: &history.Totals{Items: items}, Details: []string{line.Text}, Lines: []history.Line{line},
	})
	return UninstallerOutcome{Removed: res.Removed, Waited: res.Waited, NotRecorded: !recorded}, nil
}

// CheckRemoved checks again whether a Windows program is gone, for an uninstaller that went on after the process Spruce started exited.
func (u *Uninstall) CheckRemoved(ctx context.Context, appID string) (UninstallerOutcome, error) {
	res, err := u.eng.CheckRemoved(appID)
	if err != nil {
		return UninstallerOutcome{}, u.userError(ctx, "check removed", err, msg.New("app.programsFailed", nil))
	}
	return UninstallerOutcome{Removed: res.Removed, Waited: res.Waited}, nil
}

// record writes run to the history and reports whether that worked.
func (u *Uninstall) record(run history.Run) bool {
	if err := u.history.Append(run); err != nil {
		// The removal already happened; failing the call would tell the user it did not.
		u.log.Error("record uninstall in history", "err", err)
		return false
	}
	return true
}

// removeDetails are the history lines of a removal: the app, the leftovers, then the items left in place.
func (u *Uninstall) removeDetails(res uninstall.Result) []history.Line {
	var lines []history.Line
	switch {
	case res.BundleRemoved:
		lines = append(lines, lineOf(msg.New("app.appMoved", msg.Args{"app": res.App})))
	case !res.BundleFailure.IsZero():
		lines = append(lines, lineOf(res.BundleFailure))
	}
	moved, failed := 0, 0
	for _, c := range res.Clean.Categories {
		if c.CategoryID == string(uninstall.KindApp) {
			continue
		}
		moved += c.Removed
		failed += c.Failed
	}
	if moved > 0 {
		lines = append(lines, lineOf(msg.New("app.appFilesMoved", msg.Args{"app": res.App, "count": moved})))
	}
	if failed > 0 {
		lines = append(lines, lineOf(msg.New("app.appFilesNotMoved", msg.Args{"app": res.App, "count": failed})))
	}
	for i, f := range res.Clean.Failed {
		if i == maxDetailFailures {
			lines = append(lines, lineOf(moreFailed(len(res.Clean.Failed)-maxDetailFailures)))
			break
		}
		lines = append(lines, pathLine(itemReason(shortPath(u.home, f.Path), f.Reason), f.Path))
	}
	if res.Clean.Interrupted {
		lines = append(lines, lineOf(msg.New("app.uninstallStopped", nil)))
	}
	return lines
}

// userError turns an engine error into the sentence the page shows; the cause goes to the log.
func (u *Uninstall) userError(ctx context.Context, op string, err error, fallback msg.Msg) error {
	if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		return fail(msg.New("app.canceled", nil))
	}
	u.log.Warn("uninstall failed", "op", op, "err", err)
	var ue *cleanup.UserError
	switch {
	case errors.As(err, &ue):
		return fail(ue.Message)
	case errors.Is(err, uninstall.ErrBusy):
		return fail(msg.New("app.uninstallBusy", nil))
	case errors.Is(err, uninstall.ErrUnknownApp):
		return fail(msg.New("app.appsChanged", nil))
	case errors.Is(err, uninstall.ErrStalePlan), errors.Is(err, cleanup.ErrStale), errors.Is(err, cleanup.ErrNoScan):
		return fail(msg.New("app.appFilesOutdated", nil))
	case errors.Is(err, uninstall.ErrNothingSelected), errors.Is(err, cleanup.ErrNothingSelected):
		return fail(msg.New("app.nothingSelected", nil))
	case errors.Is(err, uninstall.ErrNotUninstalled):
		return fail(msg.New("app.uninstallerFirst", nil))
	case errors.Is(err, errors.ErrUnsupported):
		if runtime.GOOS == "darwin" {
			return fail(msg.New("app.noUninstallerOnMac", nil))
		}
	case errors.Is(err, fs.ErrNotExist):
		return fail(msg.New("app.appGone", nil))
	}
	return fail(fallback)
}

// shortPath replaces home at the start of p with "~".
func shortPath(home, p string) string {
	if home == "" {
		return p
	}
	if rel, err := filepath.Rel(home, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return filepath.Join("~", rel)
	}
	return p
}
