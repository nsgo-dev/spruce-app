package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/schedule"
	"spruce/apps/spruce/internal/engine/undo"
)

// CleanerID names a cleaner that the Cleanup service runs. Each cleaner page has one; its engine registers a cleanup.Scanner under it in main.go with RegisterCleaner.
type CleanerID string

const (
	// CleanerSmartScan is the merged scan of 概览's foreground checks (formerly the 智能扫描 page) and of the command line.
	CleanerSmartScan CleanerID = "smart-scan"
	// CleanerSmartScanBackground is the merged scan of 概览's scheduled checks, an instance of its own, which automatic rules clean from.
	CleanerSmartScanBackground CleanerID = "smart-scan-background"
	// CleanerSystemJunk is the 系统垃圾 page.
	CleanerSystemJunk CleanerID = "system-junk"
	// CleanerDevJunk is the 开发者垃圾 page.
	CleanerDevJunk CleanerID = "dev-junk"
	// CleanerInstallers is the 安装包 page.
	CleanerInstallers CleanerID = "installers"
	// CleanerUninstall is the leftovers of the 应用卸载 page.
	CleanerUninstall CleanerID = "uninstall"
	// CleanerSpace is the deletions of the 空间透视 page.
	CleanerSpace CleanerID = "space"
)

// cleanerKinds is the history kind each cleaner records its cleans as.
var cleanerKinds = map[CleanerID]history.Kind{
	CleanerSmartScan:           history.KindSmartScan,
	CleanerSmartScanBackground: history.KindSmartScan,
	CleanerSystemJunk:          history.KindSystemJunk,
	CleanerDevJunk:             history.KindDevJunk,
	CleanerInstallers:          history.KindInstallers,
	CleanerUninstall:           history.KindUninstall,
	CleanerSpace:               history.KindSpace,
}

// cleanerTitles are the page names the history uses for the cleaners a combined clean (智能扫描) reports by source.
var cleanerTitles = map[CleanerID]msg.Msg{
	CleanerSystemJunk: msg.New("app.sourceSystemJunk", nil),
	CleanerDevJunk:    msg.New("app.sourceDevJunk", nil),
	CleanerInstallers: msg.New("app.sourceInstallers", nil),
}

// progressEvery bounds how often scan and clean progress reaches the page.
const progressEvery = 80 * time.Millisecond

// maxDetailFailures is how many failed items a history record lists by path.
const maxDetailFailures = 20

// Cleanup is the controller every cleaner page scans and cleans through, by CleanerID. It records each clean in the history.
type Cleanup struct {
	history  history.Store
	home     string
	log      *slog.Logger
	activity *schedule.Activity
	// ledger records what each clean moved to the Trash so it can be put back (SetLedger); nil records nothing.
	ledger *undo.Ledger
	// goos is runtime.GOOS; tests replace it.
	goos string

	mu       sync.RWMutex
	cleaners map[CleanerID]cleanup.Scanner
}

// NewCleanup returns the service with no cleaners; main.go adds them with RegisterCleaner. home shortens paths in the history to "~/…"; every clean runs inside activity (BeginClean), automatic ones inside its background slot.
func NewCleanup(store history.Store, home string, log *slog.Logger, activity *schedule.Activity) *Cleanup {
	return &Cleanup{history: store, home: home, log: log, activity: activity, goos: runtime.GOOS, cleaners: make(map[CleanerID]cleanup.Scanner)}
}

// CleanOptions change how a clean is recorded.
type CleanOptions struct {
	// Kind is the history kind; "" means the cleaner's.
	Kind history.Kind
	// Rule is the automatic rule of a KindAuto clean.
	Rule string
	// Detail is a first Details line, e.g. 「命令行」.
	Detail msg.Msg
	// DetailOf, when set, makes the first Details line from what the clean did instead of Detail, e.g. a card's 「Xcode 编译缓存：已清理 1 项，释放 17.2 GB」.
	DetailOf func(cleanup.CleanResult) msg.Msg
}

// CleanRun is a clean and the history run that records it ("" when nothing was recorded).
type CleanRun struct {
	Result cleanup.CleanResult
	RunID  string
	// Undo is what the undo ledger kept of the clean's moves, as the history run records it; nil when nothing can be put back. Result.Moved less Undo.Items are the moves Spruce cannot put back.
	Undo *history.UndoInfo
	// NotRecorded is set when the clean could not be written to the history.
	NotRecorded bool
}

// NotRecordedText tells the user that what was just done is missing from 操作历史 (the NotRecorded of an outcome); the log has the cause.
var NotRecordedText = msg.New("app.notRecorded", nil)

// RegisterCleaner makes s the cleaner for id. It is a function rather than a method so the page cannot call it. It panics on an unknown or repeated id, so a wiring mistake shows at startup.
func RegisterCleaner(c *Cleanup, id CleanerID, s cleanup.Scanner) {
	if _, ok := cleanerKinds[id]; !ok {
		panic(fmt.Sprintf("services: unknown cleaner %q", id))
	}
	if s == nil {
		panic(fmt.Sprintf("services: nil scanner for %q", id))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, dup := c.cleaners[id]; dup {
		panic(fmt.Sprintf("services: cleaner %q registered twice", id))
	}
	c.cleaners[id] = s
}

// Available lists the cleaners that are wired up, sorted.
func (c *Cleanup) Available() []CleanerID {
	c.mu.RLock()
	defer c.mu.RUnlock()
	ids := make([]CleanerID, 0, len(c.cleaners))
	for id := range c.cleaners {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (c *Cleanup) scanner(id CleanerID) (cleanup.Scanner, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	s, ok := c.cleaners[id]
	if !ok {
		return nil, fail(msg.New("app.cleanerMissing", nil))
	}
	return s, nil
}

// throttled returns fn throttled to one call per progressEvery, keeping the last (nil reports nothing).
func throttled(fn func(cleanup.Progress)) func(cleanup.Progress) {
	if fn == nil {
		return func(cleanup.Progress) {}
	}
	return cleanup.Throttle(fn, progressEvery)
}

// Scan runs the scan of cleaner, reports its progress (throttled; nil reports nothing) and returns what it found; the cleaner remembers the result for Clean. Cancelling ctx cancels the scan. Errors are sentences to show (ErrorText).
func (c *Cleanup) Scan(ctx context.Context, cleaner CleanerID, progress func(cleanup.Progress)) (cleanup.ScanResult, error) {
	s, err := c.scanner(cleaner)
	if err != nil {
		return cleanup.ScanResult{}, err
	}
	res, err := s.Scan(ctx, throttled(progress))
	if err != nil {
		return cleanup.ScanResult{}, c.userError(ctx, cleaner, "scan", err)
	}
	return res, nil
}

// Clean deletes what req names from cleaner's last scan, reports progress (throttled; nil reports nothing), records the clean in the history and returns what it did. It fails without deleting anything when the request does not match the last scan (the page then scans again). Cancelling ctx stops the clean after the current item; the result says it was interrupted. It is CleanWith with the cleaner's own kind.
func (c *Cleanup) Clean(ctx context.Context, cleaner CleanerID, req cleanup.CleanRequest, progress func(cleanup.Progress)) (cleanup.CleanResult, error) {
	run, err := c.CleanWith(ctx, cleaner, req, CleanOptions{}, progress)
	return run.Result, err
}

// CleanWith is Clean recorded as opts says. Every clean runs inside the activity gate (Activity.BeginClean), which stops background work first and refuses while another Spruce process cleans; the run ID is made before the clean, and the history run is appended after it even when ctx has ended (quitting, 停止), so what was done is never lost. With a ledger (SetLedger) every move to the Trash and every deletion for good is journaled as it happens, so a clean Spruce does not finish is still recorded (RecoverInterrupted), and the moves Spruce can put back (macOS) are recorded in the ledger before the history run, which then carries Run.Undo.
//
// An automatic clean (opts.Kind KindAuto) must come from an automatic rule inside the background slot, and only ever moves to the Trash: ctx must come from schedule.Activity.BeginAutoClean, the platform macOS, the cleaner CleanerSmartScanBackground and every item named; req.Mode is forced to cleanup.ModeTrashOnly whatever the caller passed. A clean that breaks any of these is refused (schedule.ErrNotAuto) before anything is deleted, and so is an automatic context with another kind.
func (c *Cleanup) CleanWith(ctx context.Context, cleaner CleanerID, req cleanup.CleanRequest, opts CleanOptions, progress func(cleanup.Progress)) (CleanRun, error) {
	auto := opts.Kind == history.KindAuto
	if auto || schedule.IsAuto(ctx) {
		if why := c.autoRefusal(ctx, cleaner, req, opts); why != "" {
			c.log.Error("automatic clean refused", "cleaner", cleaner, "rule", opts.Rule, "why", why)
			return CleanRun{}, &Error{Msg: msg.New("app.autoCleanFailed", nil), Err: fmt.Errorf("%w: %s", schedule.ErrNotAuto, why)}
		}
		req.Mode = cleanup.ModeTrashOnly
	}
	s, err := c.scanner(cleaner)
	if err != nil {
		return CleanRun{}, err
	}
	if !auto {
		clean, end, err := c.activity.BeginClean(ctx)
		if err != nil {
			return CleanRun{}, c.activityError(ctx, err)
		}
		defer end()
		ctx = clean
	}
	runID := newRunID(time.Now())
	kind := cmp.Or(opts.Kind, cleanerKinds[cleaner])
	ctx, u := beginUndo(ctx, c.ledger, c.log, undo.JournalMeta{RunID: runID, Kind: kind, Rule: opts.Rule, Started: time.Now()})
	res, err := s.Clean(ctx, req, throttled(progress))
	if err != nil {
		// A refused clean moved nothing: its journal goes.
		u.finish(time.Now(), nil)
		return CleanRun{}, c.userError(ctx, cleaner, "clean", err)
	}
	// The ledger first, so the history run carries what it can put back; neither uses ctx, which may have ended.
	out := CleanRun{Result: res, Undo: u.finish(res.StartedAt.Add(res.Duration), res.Moved)}
	if res.Removed+len(res.Failed) > 0 {
		details := c.details(res)
		first := opts.Detail
		if opts.DetailOf != nil {
			first = opts.DetailOf(res)
		}
		if !first.IsZero() {
			details = append([]history.Line{lineOf(first)}, details...)
		}
		if line := undoLine(out.Undo, res.Removed, len(res.Moved)); !line.IsZero() {
			details = append(details, lineOf(line))
		}
		run := history.Run{
			ID:        runID,
			Kind:      kind,
			StartedAt: res.StartedAt,
			EndedAt:   res.StartedAt.Add(res.Duration),
			Summary:   &history.Totals{Freed: res.Freed, Trashed: res.Trashed, Items: res.Removed, Failed: len(res.Failed)},
			Details:   history.Texts(details),
			Lines:     details,
			Rule:      opts.Rule,
			Undo:      out.Undo,
		}
		if err := c.history.Append(run); err != nil {
			// The items are already gone; failing the call would tell the user they were not.
			c.log.Error("record clean in history", "cleaner", cleaner, "err", err)
			out.NotRecorded = true
		} else {
			out.RunID = runID
		}
	}
	for _, f := range res.Failed {
		c.log.Info("clean left an item", "cleaner", cleaner, "path", f.Path, "reason", f.Reason, "detail", f.Detail)
	}
	return out, nil
}

// autoRefusal says why an automatic clean must not run, or "" when it may.
func (c *Cleanup) autoRefusal(ctx context.Context, cleaner CleanerID, req cleanup.CleanRequest, opts CleanOptions) string {
	switch {
	case opts.Kind != history.KindAuto:
		return fmt.Sprintf("an automatic context with kind %q", opts.Kind)
	case !schedule.IsAuto(ctx):
		return "the context did not come from BeginAutoClean"
	case c.goos != "darwin":
		return "automatic rules run only on macOS, not " + c.goos
	case cleaner != CleanerSmartScanBackground:
		return fmt.Sprintf("cleaner %q is not the background instance", cleaner)
	case len(req.ItemIDs) == 0:
		return "the request names no items"
	}
	return ""
}

// activityError turns a refusal of the activity gate into the sentence the page shows.
func (c *Cleanup) activityError(ctx context.Context, err error) error {
	return gateError(ctx, c.log, err)
}

// gateError turns a refusal of Activity.BeginClean into the sentence the page shows, keeping the sentinel; Space, Uninstall and Maintenance use it too.
func gateError(ctx context.Context, log *slog.Logger, err error) error {
	switch {
	case ctx.Err() != nil && errors.Is(err, ctx.Err()):
		return fail(msg.New("app.canceled", nil))
	case errors.Is(err, schedule.ErrBusyElsewhere):
		return &Error{Msg: msg.New("app.cleaningElsewhere", nil), Err: err}
	case errors.Is(err, schedule.ErrLock):
		log.Error("clean lock unusable", "err", err)
		if unwritable(err) {
			return &Error{Msg: msg.New("app.dataUnwritable", nil), Err: err}
		}
		return &Error{Msg: msg.New("app.lockUnknown", nil), Err: err}
	}
	log.Warn("clean refused", "err", err)
	return &Error{Msg: msg.New("app.quitting", nil), Err: err}
}

// unwritable reports whether err is the system refusing to write a file, for want of permission or space or because the disk is read-only: the user can mend that, and trying again later does not help.
func unwritable(err error) bool {
	return errors.Is(err, fs.ErrPermission) || slices.ContainsFunc(unwritableCauses, func(cause error) bool { return errors.Is(err, cause) })
}

// details are the history lines of a clean: one per category (one per source for a combined clean, whose outcomes carry their source), then the items left in place.
func (c *Cleanup) details(res cleanup.CleanResult) []history.Line {
	var lines []history.Line
	for _, g := range groupOutcomes(res.Categories) {
		if line := outcomeLine(g); !line.IsZero() {
			lines = append(lines, lineOf(line))
		}
	}
	for i, f := range res.Failed {
		if i == maxDetailFailures {
			lines = append(lines, lineOf(moreFailed(len(res.Failed)-maxDetailFailures)))
			break
		}
		if f.Path == "" {
			lines = append(lines, lineOf(f.Reason))
			continue
		}
		lines = append(lines, pathLine(itemReason(c.short(f.Path), f.Reason), f.Path))
	}
	if res.Interrupted {
		lines = append(lines, lineOf(msg.New("app.cleanStopped", nil)))
	}
	return lines
}

// outcomeGroup is what one history line sums up: a category, or every category of one source.
type outcomeGroup struct {
	title                    msg.Msg
	removed, trashed, failed int
}

// groupOutcomes sums outcomes per source, in order of first appearance, when they carry one, and keeps one group per category otherwise.
func groupOutcomes(outs []cleanup.CategoryOutcome) []outcomeGroup {
	var groups []outcomeGroup
	bySource := map[string]int{}
	for _, o := range outs {
		i := len(groups)
		if o.Source != "" {
			if j, ok := bySource[o.Source]; ok {
				i = j
			} else {
				bySource[o.Source] = i
			}
		}
		if i == len(groups) {
			title := o.Title
			if o.Source != "" {
				var ok bool
				if title, ok = cleanerTitles[CleanerID(o.Source)]; !ok {
					title = msg.Raw(o.Source)
				}
			}
			groups = append(groups, outcomeGroup{title: title})
		}
		g := &groups[i]
		// A category whose items went to the Trash counts as moved there, as on its own page.
		if o.Trashed > 0 {
			g.trashed += o.Removed
		} else {
			g.removed += o.Removed
		}
		g.failed += o.Failed
	}
	return groups
}

// outcomeLine words a group, e.g. "系统缓存：已清理 34 项，1 项未能处理"; the zero Msg when nothing happened to it.
func outcomeLine(g outcomeGroup) msg.Msg {
	switch {
	case g.removed > 0 && g.trashed > 0:
		return msg.New("app.outcomeCleanedTrashed", msg.Args{"title": g.title, "cleaned": g.removed, "trashed": g.trashed, "failed": g.failed})
	case g.removed > 0:
		return msg.New("app.outcomeCleaned", msg.Args{"title": g.title, "cleaned": g.removed, "failed": g.failed})
	case g.trashed > 0:
		return msg.New("app.outcomeTrashed", msg.Args{"title": g.title, "trashed": g.trashed, "failed": g.failed})
	case g.failed > 0:
		return msg.New("app.outcomeFailed", msg.Args{"title": g.title, "failed": g.failed})
	}
	return msg.Msg{}
}

// itemReason is the line of an item left in place, by its shortened path.
func itemReason(path string, reason msg.Msg) msg.Msg {
	return msg.New("app.itemReason", msg.Args{"path": path, "reason": reason})
}

// moreFailed is the line that stands for the n failed items beyond maxDetailFailures.
func moreFailed(n int) msg.Msg { return msg.New("app.moreFailed", msg.Args{"count": n}) }

// short replaces the home folder at the start of p with "~".
func (c *Cleanup) short(p string) string {
	if c.home == "" {
		return p
	}
	if rel, err := filepath.Rel(c.home, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return filepath.Join("~", rel)
	}
	return p
}

// userError turns an error of a cleaner into the sentence the page shows; the cleaner's own error goes to the log.
func (c *Cleanup) userError(ctx context.Context, cleaner CleanerID, op string, err error) error {
	if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		return fail(msg.New("app.canceled", nil))
	}
	c.log.Warn("cleaner failed", "cleaner", cleaner, "op", op, "err", err)
	var ue *cleanup.UserError
	switch {
	case errors.As(err, &ue):
		return fail(ue.Message)
	case errors.Is(err, cleanup.ErrBusy):
		return &Error{Msg: msg.New("app.cleanBusy", nil), Err: cleanup.ErrBusy}
	case errors.Is(err, cleanup.ErrNoScan), errors.Is(err, cleanup.ErrStale):
		return fail(msg.New("app.resultsChanged", nil))
	case errors.Is(err, cleanup.ErrNothingSelected):
		return fail(msg.New("app.nothingSelected", nil))
	case op == "scan":
		return fail(msg.New("app.scanFailed", nil))
	}
	return fail(msg.New("app.cleanFailed", nil))
}
