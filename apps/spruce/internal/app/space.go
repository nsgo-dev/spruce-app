package app

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/schedule"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/space"
	"spruce/apps/spruce/internal/engine/trash"
	"spruce/apps/spruce/internal/engine/undo"
	"spruce/apps/spruce/internal/engmsg"
)

// SpaceKind is what a SpaceEntry stands for.
type SpaceKind string

const (
	// SpaceDir is a folder the page can open.
	SpaceDir SpaceKind = "dir"
	// SpaceFile is a file of 1 MB or more.
	SpaceFile SpaceKind = "file"
	// SpaceOther stands for the children of a folder beyond its 300 largest (「其他 N 项」).
	SpaceOther SpaceKind = "other"
	// SpaceFiles stands for a folder's files smaller than 1 MB (「N 个小文件」).
	SpaceFiles SpaceKind = "files"
)

// SpaceVolume is a disk on the start screen of 空间透视.
type SpaceVolume struct {
	// Path is what Space.Scan takes to scan the whole disk.
	Path string `json:"path"`
	Name string `json:"name"`
	// Label is the disk's name to show, in the language of the page; Name holds it in Simplified Chinese.
	Label msg.Msg `json:"label,omitzero"`
	// Total and Free are in bytes.
	Total int64 `json:"total"`
	Free  int64 `json:"free"`
	// Startup is set on the disk the system runs from.
	Startup bool `json:"startup"`
}

// SpaceTarget is a folder on the start screen of 空间透视: 个人文件夹, 下载, and 应用程序 or Program Files.
type SpaceTarget struct {
	// ID is "home", "downloads", "applications" or "programFiles".
	ID   string `json:"id"`
	Name string `json:"name"`
	// Label is the folder's name to show, in the language of the page; Name holds it in Simplified Chinese.
	Label msg.Msg `json:"label,omitzero"`
	Path  string  `json:"path"`
}

// SpaceLocations is what the start screen offers.
type SpaceLocations struct {
	Volumes []SpaceVolume `json:"volumes"`
	Targets []SpaceTarget `json:"targets"`
}

// SpaceProgress is reported while a scan runs, at most every 80 ms.
type SpaceProgress struct {
	Files int64 `json:"files"`
	Dirs  int64 `json:"dirs"`
	Bytes int64 `json:"bytes"`
	// Path is the folder read last.
	Path string `json:"path"`
}

// SpaceEntry is one folder, file or folded group of the last scan.
type SpaceEntry struct {
	// ID names the entry in Space.Children; -1 for a large file the scan folded into a group.
	ID   int       `json:"id"`
	Kind SpaceKind `json:"kind"`
	// Name and Path are empty for the folded groups.
	Name string `json:"name"`
	// Label, set on the scanned location alone, is SpaceSummary.Label.
	Label msg.Msg `json:"label,omitzero"`
	Path  string  `json:"path"`
	// Size is the space it takes on disk, in bytes.
	Size int64 `json:"size"`
	// Files counts the files at or below it.
	Files int64 `json:"files"`
	// Count is how many entries a folded group stands for.
	Count int64 `json:"count,omitempty"`
	// ModTime is set for files.
	ModTime time.Time `json:"modTime,omitzero"`
	// Denied is set on a folder Spruce could not read.
	Denied bool `json:"denied,omitempty"`
	// Locked, when set, says why the entry cannot be moved to the Trash (a sentence to show); folded groups never can.
	Locked msg.Msg `json:"locked,omitzero"`
}

// SpaceSummary is the last scan as a whole.
type SpaceSummary struct {
	// ScanID names the scan; Space.Children, LargeFiles and Trash take it and refuse an older one.
	ScanID string `json:"scanId"`
	// Name is what the page calls the scanned location, e.g. "Macintosh HD" or "个人文件夹".
	Name string `json:"name"`
	// Label is that name to show, in the language of the page; Name holds it in Simplified Chinese.
	Label msg.Msg    `json:"label,omitzero"`
	Root  SpaceEntry `json:"root"`
	// Files and Dirs count what the scan read.
	Files int64 `json:"files"`
	Dirs  int64 `json:"dirs"`
	// Denied counts folders that could not be read for lack of permission; DeniedPaths names the first few.
	Denied      int64    `json:"denied"`
	DeniedPaths []string `json:"deniedPaths"`
	// Errors counts entries that could not be read otherwise.
	Errors    int64         `json:"errors"`
	ScannedAt time.Time     `json:"scannedAt"`
	Duration  time.Duration `json:"duration"`
	// LargeFileMin is the size from which the 大文件 tab lists a file (settings.Cleanup.LargeFileMinMB at the time of the scan), in bytes.
	LargeFileMin int64 `json:"largeFileMin"`
}

// SpaceListing is one folder of the last scan: the folder, the folders from the root down to it, and its children, largest first.
type SpaceListing struct {
	Entry     SpaceEntry   `json:"entry"`
	Ancestors []SpaceEntry `json:"ancestors"`
	Children  []SpaceEntry `json:"children"`
}

// SpaceFailure is an entry Space.Trash left in place, with why (a sentence to show).
type SpaceFailure struct {
	Path   string  `json:"path"`
	Reason msg.Msg `json:"reason"`
}

// SpaceTrashResult is what Space.Trash did.
type SpaceTrashResult struct {
	// Trashed is the size moved to the Trash, in bytes; it is freed once the Trash is emptied.
	Trashed int64 `json:"trashed"`
	// Items counts the entries moved.
	Items  int            `json:"items"`
	Failed []SpaceFailure `json:"failed"`
	// Root is the scanned location with its sizes corrected.
	Root SpaceEntry `json:"root"`
	// RunID is the history run that records the move, "" when nothing was recorded.
	RunID string `json:"runId"`
	// Undoable is set when the undo ledger kept at least one of the moves (macOS), so 撤销 can put them back.
	Undoable bool `json:"undoable"`
	// NotUndoable counts the moves the system put outside the Trash folders Spruce can put back from (iCloud Drive, for one).
	NotUndoable int `json:"notUndoable"`
	// NotRecorded is set when the move could not be written to the history.
	NotRecorded bool `json:"-"`
}

// Space is the controller of the 空间透视 page. It keeps the last scan's tree, so the page opens one folder at a time without scanning again; moving an entry to the Trash corrects the sizes above it in place.
type Space struct {
	home     string
	settings func() settings.AppSettings
	bin      trash.Bin
	history  history.Store
	log      *slog.Logger
	activity *schedule.Activity
	// ledger records the moves so they can be put back (SetSpaceLedger); nil records nothing.
	ledger *undo.Ledger

	// Replaced in tests.
	volumes func(ctx context.Context) ([]space.Volume, error)
	startup func() (space.Volume, error)
	targets func(home string) []space.Target

	scanning atomic.Bool

	mu       sync.Mutex
	tree     *space.Tree
	scanID   string
	name     msg.Msg
	largeMin int64
}

// NewSpace returns the service for the user whose home folder is home, reading the exclusions and the large-file size from current, moving entries to bin (trash.System() in the app) inside activity's gate and recording each move in store.
func NewSpace(home string, current func() settings.AppSettings, bin trash.Bin, store history.Store, log *slog.Logger, activity *schedule.Activity) *Space {
	return &Space{
		home:     home,
		settings: current,
		bin:      bin,
		history:  store,
		log:      log,
		activity: activity,
		volumes:  space.Volumes,
		startup:  space.StartupVolume,
		targets:  space.Targets,
	}
}

// Locations returns the disks and folders the start screen offers. A disk list the system cannot give is logged and left empty; the folders are still offered.
func (s *Space) Locations(ctx context.Context) SpaceLocations {
	out := SpaceLocations{Volumes: []SpaceVolume{}, Targets: []SpaceTarget{}}
	vols, err := s.listVolumes(ctx)
	if err != nil {
		s.log.Warn("list volumes", "err", err)
	}
	for _, v := range vols {
		out.Volumes = append(out.Volumes, SpaceVolume{Path: v.Path, Name: engmsg.Stored(v.Name), Label: v.Name, Total: v.Total, Free: v.Free, Startup: v.Startup})
	}
	for _, t := range s.targets(s.home) {
		out.Targets = append(out.Targets, SpaceTarget{ID: t.ID, Name: engmsg.Stored(t.Name), Label: t.Name, Path: t.Path})
	}
	return out
}

// StartupDisk reads the space of the disk the system runs from, named as Locations names it, without listing the disks: it is read every few minutes, and listing waits on every mounted file system. At and Low are the controller's.
func (s *Space) StartupDisk(context.Context) (DiskState, error) {
	v, err := s.startup()
	if err != nil {
		return DiskState{}, err
	}
	label := v.Name
	if label.IsZero() {
		label = msg.Raw(v.Path)
	}
	return DiskState{Volume: engmsg.Stored(label), VolumeLabel: label, Free: v.Free, Total: v.Total}, nil
}

// spaceVolumesTimeout bounds listing the disks.
const spaceVolumesTimeout = 5 * time.Second

// listVolumes lists the disks but gives up after spaceVolumesTimeout: listing the mounts waits on every file system (gopsutil asks macOS with MNT_WAIT), and a network share that stopped answering would otherwise hold the start screen for good. The abandoned call ends whenever the system answers.
func (s *Space) listVolumes(ctx context.Context) ([]space.Volume, error) {
	ctx, cancel := context.WithTimeout(ctx, spaceVolumesTimeout)
	defer cancel()
	type result struct {
		vols []space.Volume
		err  error
	}
	done := make(chan result, 1)
	go func() {
		vols, err := s.volumes(ctx)
		done <- result{vols, err}
	}()
	select {
	case r := <-done:
		return r.vols, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Scan walks the folder at path (a disk's path from Locations scans the whole disk), reports progress at most every 80 ms (nil reports nothing) and keeps the result for Children, LargeFiles and Trash, replacing the previous scan. Cancelling ctx cancels the scan; the previous result then stays. Errors are sentences to show (ErrorText).
func (s *Space) Scan(ctx context.Context, path string, progress func(SpaceProgress)) (SpaceSummary, error) {
	if !filepath.IsAbs(path) {
		return SpaceSummary{}, fail(msg.New("app.chooseFolder", nil))
	}
	if !s.scanning.CompareAndSwap(false, true) {
		return SpaceSummary{}, fail(msg.New("app.scanBusy", nil))
	}
	defer s.scanning.Store(false)

	largeMin := int64(s.settings().Cleanup.LargeFileMinMB) * spaceMegabyte()
	opts := space.Options{LargeFileMin: largeMin, ProgressEvery: progressEvery}
	if progress != nil {
		opts.Progress = func(p space.Progress) {
			progress(SpaceProgress{Files: p.Files, Dirs: p.Dirs, Bytes: p.Bytes, Path: p.Path})
		}
	}
	started := time.Now()
	tree, err := space.Scan(ctx, filepath.Clean(path), opts)
	if err != nil {
		return SpaceSummary{}, s.scanError(ctx, path, err)
	}
	name := s.nameFor(ctx, tree.RootPath())

	s.mu.Lock()
	defer s.mu.Unlock()
	s.tree, s.scanID, s.name, s.largeMin = tree, newRunID(started), name, largeMin
	return s.summaryLocked(), nil
}

func (s *Space) scanError(ctx context.Context, path string, err error) error {
	if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		return fail(msg.New("app.canceled", nil))
	}
	s.log.Warn("space scan failed", "path", path, "err", err)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fail(msg.New("app.folderGone", nil))
	case errors.Is(err, fs.ErrPermission):
		return fail(msg.New("app.folderDenied", nil))
	case errors.Is(err, space.ErrNotDir):
		return fail(msg.New("app.notFolder", nil))
	}
	return fail(msg.New("app.scanFailed", nil))
}

// spaceMegabyte is the MB of settings.Cleanup.LargeFileMinMB in the units the page shows sizes in: 1000-based on macOS (Finder), 1024-based on Windows (Explorer).
func spaceMegabyte() int64 {
	if runtime.GOOS == "windows" {
		return 1 << 20
	}
	return 1_000_000
}

// nameFor is what the page calls a scanned folder: the name of the quick target or disk it is, else its last component.
func (s *Space) nameFor(ctx context.Context, root string) msg.Msg {
	for _, t := range s.targets(s.home) {
		if filepath.Clean(t.Path) == root {
			return t.Name
		}
	}
	if vols, err := s.listVolumes(ctx); err == nil {
		for _, v := range vols {
			if filepath.Clean(v.Path) == root {
				return v.Name
			}
		}
	}
	if filepath.Dir(root) == root {
		return msg.Raw(root)
	}
	return msg.Raw(filepath.Base(root))
}

// Current returns the last scan, or null before the first, so the page can show it again without scanning.
func (s *Space) Current() *SpaceSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tree == nil {
		return nil
	}
	sum := s.summaryLocked()
	return &sum
}

// nameLocked calls the scanned location, root, what nameFor found instead of its folder's name. s.mu is held.
func (s *Space) nameLocked(root *SpaceEntry) {
	root.Name, root.Label = engmsg.Stored(s.name), s.name
}

func (s *Space) summaryLocked() SpaceSummary {
	st := s.tree.Stats()
	denied := st.DeniedPaths
	if denied == nil {
		denied = []string{}
	}
	root := spaceEntryView(s.tree.Root(), msg.Msg{})
	s.nameLocked(&root)
	return SpaceSummary{
		ScanID:       s.scanID,
		Name:         root.Name,
		Label:        root.Label,
		Root:         root,
		Files:        st.Files,
		Dirs:         st.Dirs,
		Denied:       st.Denied,
		DeniedPaths:  denied,
		Errors:       st.Errors,
		ScannedAt:    st.StartedAt.Add(st.Duration),
		Duration:     st.Duration,
		LargeFileMin: s.largeMin,
	}
}

// errSpaceStaleScan is returned for a ScanID that is not the last scan's.
var errSpaceStaleScan = fail(msg.New("app.scanExpired", nil))

func (s *Space) checkScanLocked(scanID string) error {
	if s.tree == nil || scanID != s.scanID {
		return errSpaceStaleScan
	}
	return nil
}

// Children returns the folder id of the scan scanID with its children, largest first, and the folders above it.
func (s *Space) Children(scanID string, id int) (SpaceListing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkScanLocked(scanID); err != nil {
		return SpaceListing{}, err
	}
	return s.childrenLocked(id)
}

// Folder returns the folder at path of the scan scanID as Children does, or the nearest folder above it that the scan holds (its root at last) when the scan has no folder there, so the page can stay where it was in a newer scan of the same location, after a move to the Trash took the folder away or an undo put it back.
func (s *Space) Folder(scanID, path string) (SpaceListing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkScanLocked(scanID); err != nil {
		return SpaceListing{}, err
	}
	id := s.tree.Root().ID
	for p := filepath.Clean(path); p != s.tree.RootPath() && filepath.Dir(p) != p; p = filepath.Dir(p) {
		if e, ok := s.tree.Find(p); ok && e.Kind == space.KindDir {
			id = e.ID
			break
		}
	}
	return s.childrenLocked(id)
}

func (s *Space) childrenLocked(id int) (SpaceListing, error) {
	e, ok := s.tree.Entry(id)
	if !ok {
		return SpaceListing{}, fail(msg.New("app.folderNotInScan", nil))
	}
	children, ok := s.tree.Children(id)
	if !ok {
		return SpaceListing{}, fail(msg.New("app.folderOnly", nil))
	}
	g := s.guardLocked()
	out := SpaceListing{Entry: s.viewLocked(e, g), Ancestors: []SpaceEntry{}, Children: make([]SpaceEntry, 0, len(children))}
	for _, a := range s.tree.Ancestors(id) {
		v := spaceEntryView(a, msg.Msg{})
		if a.ID == 0 {
			s.nameLocked(&v)
		}
		out.Ancestors = append(out.Ancestors, v)
	}
	if e.ID == 0 {
		s.nameLocked(&out.Entry)
	}
	for _, c := range children {
		out.Children = append(out.Children, s.viewLocked(c, g))
	}
	return out, nil
}

// LargeFiles returns the largest files of the scan scanID (up to 200, from LargeFileMin up), largest first.
func (s *Space) LargeFiles(scanID string) ([]SpaceEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkScanLocked(scanID); err != nil {
		return nil, err
	}
	g := s.guardLocked()
	large := s.tree.LargeFiles()
	out := make([]SpaceEntry, 0, len(large))
	for _, lf := range large {
		e, ok := s.tree.Find(lf.Path)
		if !ok {
			continue
		}
		out = append(out, s.viewLocked(e, g))
	}
	return out, nil
}

// Trash moves the entries at paths of the scan scanID to the Trash (Recycle Bin), never deleting anything for good, corrects the sizes above them, records the move in the history and returns what it did. Only entries the scan found are moved, and only where space.Guard allows it (inside the home folder or the scanned folder, not a system location, not excluded in the settings); an entry that changed since the scan is left in place. With a ledger (macOS) each move is journaled as it happens and kept for 撤销 and 放回原处, with the entry's parent folder (the folder space.Guard judged it against) as the root it may come back into.
func (s *Space) Trash(ctx context.Context, scanID string, paths []string) (SpaceTrashResult, error) {
	if s.scanning.Load() {
		return SpaceTrashResult{}, fail(msg.New("app.scanRunning", nil))
	}
	if len(paths) == 0 {
		return SpaceTrashResult{}, fail(msg.New("app.nothingSelected", nil))
	}
	clean, end, err := s.activity.BeginClean(ctx)
	if err != nil {
		return SpaceTrashResult{}, gateError(ctx, s.log, err)
	}
	defer end()
	ctx = clean
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkScanLocked(scanID); err != nil {
		return SpaceTrashResult{}, err
	}
	started := time.Now()
	runID := newRunID(started)
	ctx, u := beginUndo(ctx, s.ledger, s.log, undo.JournalMeta{RunID: runID, Kind: history.KindSpace, Started: started})
	onMoved := cleanup.OnMoved(ctx)
	g := s.guardLocked()
	res := SpaceTrashResult{Failed: []SpaceFailure{}}
	var move []string
	for _, p := range slices.Compact(slices.Sorted(slices.Values(paths))) {
		if reason := s.precheckLocked(g, p); !reason.IsZero() {
			res.Failed = append(res.Failed, SpaceFailure{Path: p, Reason: reason})
			continue
		}
		move = append(move, filepath.Clean(p))
	}
	var moved []string
	var moves []cleanup.Moved
	// One at a time, so each move is in the journal before the next starts.
	for _, p := range move {
		outcomes, err := s.bin.MoveToTrash(ctx, []string{p})
		if err != nil && ctx.Err() == nil {
			s.log.Warn("move to trash", "err", err)
		}
		for _, o := range outcomes {
			if o.Err != nil {
				res.Failed = append(res.Failed, SpaceFailure{Path: o.Path, Reason: s.trashReason(o.Err)})
				continue
			}
			e, _ := s.tree.Remove(o.Path)
			res.Trashed += e.Size
			res.Items++
			moved = append(moved, o.Path)
			m := cleanup.Moved{ItemID: cleanup.ItemID(o.Path), CategoryID: undo.SpaceCategory, Path: o.Path, TrashedPath: o.TrashedPath,
				Root: filepath.Dir(o.Path), Size: e.Size, Dir: e.Kind == space.KindDir, Dev: o.Dev, Ino: o.Ino}
			moves = append(moves, m)
			onMoved(m)
		}
	}
	root := spaceEntryView(s.tree.Root(), msg.Msg{})
	s.nameLocked(&root)
	res.Root = root
	info := u.finish(time.Now(), moves)
	if info != nil {
		res.Undoable = true
		res.NotUndoable = len(moves) - info.Items
	} else if s.ledger != nil && trash.CanRestore() {
		res.NotUndoable = len(moves)
	}
	if res.Items+len(res.Failed) > 0 {
		if s.record(runID, started, res, moved, info) {
			res.RunID = runID
		} else {
			res.NotRecorded = true
		}
	}
	return res, nil
}

// precheckLocked returns why p must stay where it is, or the zero Msg. A path that is gone is taken out of the tree too, so the page stops showing it.
func (s *Space) precheckLocked(g space.Guard, p string) msg.Msg {
	e, ok := s.tree.Find(p)
	if !ok {
		return msg.New("app.notInScan", nil)
	}
	if reason := spaceLockedReason(g.Check(p)); !reason.IsZero() {
		return reason
	}
	info, err := os.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		s.tree.Remove(p)
		return msg.New("app.noLongerExists", nil)
	case err != nil:
		s.log.Warn("stat before trash", "path", p, "err", err)
		return msg.New("app.itemUnreadable", nil)
	case e.Kind == space.KindDir && !info.IsDir(), e.Kind == space.KindFile && !info.Mode().IsRegular():
		// The scan saw a folder or a file; anything else now (a symlink above all) was swapped in since.
		return msg.New("app.replacedSinceScan", nil)
	}
	return msg.Msg{}
}

func (s *Space) trashReason(err error) msg.Msg {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return msg.New("app.noLongerExists", nil)
	case errors.Is(err, trash.ErrDoesNotFit):
		return cleanup.ReasonDoesNotFit
	case errors.Is(err, trash.ErrDeleted):
		s.log.Warn("the Recycle Bin did not keep an item", "err", err)
		return cleanup.ReasonDeleted
	case errors.Is(err, fs.ErrPermission):
		return msg.New("app.moveDenied", nil)
	case errors.Is(err, context.Canceled):
		return msg.New("app.canceled", nil)
	}
	s.log.Warn("move to trash failed", "err", err)
	return msg.New("app.moveFailed", nil)
}

// record writes the move to the history as runID, with what the ledger kept (info): what went to the Trash and what stayed. It reports whether that worked.
func (s *Space) record(runID string, started time.Time, res SpaceTrashResult, moved []string, info *history.UndoInfo) bool {
	var lines []history.Line
	for i, p := range moved {
		if i == maxDetailFailures {
			lines = append(lines, lineOf(msg.New("app.moreMoved", msg.Args{"count": len(moved) - maxDetailFailures})))
			break
		}
		l := pathLine(msg.New("app.movedItem", msg.Args{"path": spaceShortPath(s.home, p)}), p)
		l.Moved = true
		lines = append(lines, l)
	}
	for i, f := range res.Failed {
		if i == maxDetailFailures {
			lines = append(lines, lineOf(moreFailed(len(res.Failed)-maxDetailFailures)))
			break
		}
		lines = append(lines, pathLine(itemReason(spaceShortPath(s.home, f.Path), f.Reason), f.Path))
	}
	run := history.Run{
		ID:        runID,
		Kind:      history.KindSpace,
		StartedAt: started,
		EndedAt:   time.Now(),
		Summary:   &history.Totals{Trashed: res.Trashed, Items: res.Items, Failed: len(res.Failed)},
		Details:   history.Texts(lines),
		Lines:     lines,
		Undo:      info,
	}
	if err := s.history.Append(run); err != nil {
		// The items are already in the Trash; failing the call would tell the user they were not.
		s.log.Error("record space trash in history", "err", err)
		return false
	}
	return true
}

// spaceShortPath replaces the home folder at the start of p with "~", as the cleaners' history lines do.
func spaceShortPath(home, p string) string {
	if home == "" {
		return p
	}
	if rel, err := filepath.Rel(home, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return filepath.Join("~", rel)
	}
	return p
}

func (s *Space) guardLocked() space.Guard {
	return space.NewGuard(s.home, s.tree.RootPath(), s.settings().Cleanup.Exclusions)
}

// viewLocked is spaceEntryView with the reason the entry cannot go to the Trash.
func (s *Space) viewLocked(e space.Entry, g space.Guard) SpaceEntry {
	var locked msg.Msg
	if e.Kind == space.KindDir || e.Kind == space.KindFile {
		locked = spaceLockedReason(g.Check(e.Path))
	}
	return spaceEntryView(e, locked)
}

func spaceEntryView(e space.Entry, locked msg.Msg) SpaceEntry {
	return SpaceEntry{
		ID:      e.ID,
		Kind:    spaceKindOf[e.Kind],
		Name:    e.Name,
		Path:    e.Path,
		Size:    e.Size,
		Files:   e.Files,
		Count:   e.Count,
		ModTime: e.ModTime,
		Denied:  e.Denied,
		Locked:  locked,
	}
}

var spaceKindOf = map[space.Kind]SpaceKind{
	space.KindDir:   SpaceDir,
	space.KindFile:  SpaceFile,
	space.KindOther: SpaceOther,
	space.KindFiles: SpaceFiles,
}

// spaceLockedReason turns a refusal of space.Guard into the sentence the page shows, zero for none.
func spaceLockedReason(err error) msg.Msg {
	switch {
	case err == nil:
		return msg.Msg{}
	case errors.Is(err, space.ErrExcluded):
		return msg.New("app.lockedExcluded", nil)
	case errors.Is(err, space.ErrOutside):
		return msg.New("app.lockedOutside", nil)
	case errors.Is(err, space.ErrTopLevel):
		return msg.New("app.lockedTopLevel", nil)
	case errors.Is(err, space.ErrSystem):
		return msg.New("app.lockedSystem", nil)
	case errors.Is(err, space.ErrProtected):
		return msg.New("app.lockedProtected", nil)
	}
	return msg.New("app.lockedUnknown", nil)
}
