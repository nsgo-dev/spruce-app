package space

import (
	"context"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/askai"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/space/locales"
)

// Phase is what the page shows.
type Phase uint8

// The phases: waiting for the last scan, the start screen, a scan running, and the results.
const (
	PhaseLoading Phase = iota
	PhaseStart
	PhaseScanning
	PhaseResults
)

// ScanRequest is where a scan goes: its path, what the page calls it while it runs, and how many bytes it is expected to count (a disk's used space, the last scan's size of the same location), 0 when that is not known.
type ScanRequest struct {
	Path, Name string
	// Label is the name to show, in the language of the page (app.SpaceTarget.Label); a folder the user picked has none.
	Label    msg.Msg
	Expected int64
}

// progressEvery bounds how often the scan's progress reaches the page; only the latest counts matter (async.Feed).
const progressEvery = 80 * time.Millisecond

// sentence is a text of the page as data: it is written in the language it is shown in, not in the one it was made in. nil is no text.
type sentence func(lang string) string

// in is the text in lang, "" for none.
func (s sentence) in(lang string) string {
	if s == nil {
		return ""
	}
	return s(lang)
}

// errorSentence is the sentence of an error of the service.
func errorSentence(err error) sentence {
	return func(lang string) string { return app.ErrorText(lang, err) }
}

// say is the sentence of a message of the page without arguments.
func say(message func(locales.Messages) string) sentence {
	return func(lang string) string { return message(locales.In(lang)) }
}

// State is the 空间透视 page's controller: the last scan, which the service keeps, a scan while it runs, and where its results were left. The shell makes one in the app's own scope (Provide), so a scan goes on while another page shows and coming back shows the page as it was; its methods run on the engine goroutine.
type State struct {
	cx  *core.Scope
	ctx context.Context
	svc Service

	// Loaded is set once the service said which scan it keeps.
	Loaded *core.Signal[bool]
	// Current is the last scan, nil before the first.
	Current *core.Signal[*app.SpaceSummary]
	// Picking is set by 更换位置: the start screen shows although there is a scan to return to.
	Picking *core.Signal[bool]
	// Scanning is the scan running, nil when none.
	Scanning *core.Signal[*ScanRequest]
	// Progress is the running scan's last report, nil until the first.
	Progress *core.Signal[*app.SpaceProgress]
	// Err says why the last scan or the folder picker failed.
	Err *core.Signal[sentence]
	// Choosing is set while the system's folder picker is open.
	Choosing *core.Signal[bool]
	// arrive is what a link opened the page on (Navigator.GoSpaceView) until the start screen has shown it, "" for nothing.
	arrive *core.Signal[nav.SpaceView]
	// results is the controller of the results showing, nil while none show, for the action bar pinned under them.
	results *core.Signal[*Results]

	// stopped is set by Stop, so a scan the user stopped goes back without an error.
	stopped bool
	cancel  context.CancelFunc
	// seq counts the scans started, so a scan replaced by another (ScanPath) no longer reaches the page.
	seq int
	// done closes once the last scan started has returned from the service, which runs one scan at a time: a scan that replaces it waits for it (start).
	done chan struct{}
	// place is where the results were left (the open folder and the tab), so the next showing of a scan of the same location opens there.
	place place
	// answers are what the tools said since the app started (Ask); only the engine goroutine touches them.
	answers map[askKey]askai.Answer
	// undo is what of the page's moves to the Trash outlives the page, kept with the service (undoWatchFor).
	undo *undoWatch
}

// place is where the results of a location were left: by path, so a newer scan of the location (重新扫描, an undo) opens there too.
type place struct {
	// root is the scanned location, folder the folder open on the 空间分布 tab ("" for the root).
	root, folder string
	tab          Tab
}

// stateKey provides the State that Provide makes.
var stateKey = core.NewKey[*State]("spruce.space.state", nil)

// Provide gives the page its Deps and makes, in cx (the app's own scope), the State every showing of the page shares.
func Provide(cx *core.Scope, d Deps) {
	DepsKey.Provide(cx, d)
	if d.Space != nil {
		stateKey.Provide(cx, NewState(cx, d.Space))
	}
}

// undoWatch is what 空间透视 keeps of its moves to the Trash beyond one showing of the page: the shell makes a new page (and State) on every visit, while the scan the service keeps and the toast's 撤销 stay, so an undo can come while another page shows.
type undoWatch struct {
	// moved are the history runs of the page's moves, each with how many undos of it were seen; when 撤销 or 放回原处 puts something of one back, the page scans its location again (Undone).
	moved map[string]int
	// pending is set when an undo was seen and the scan it asks for has not started: the results were not showing (the start screen over them, the page loading).
	pending bool
}

// undoWatches are the undoWatch of each service, one in the app (*app.Space); the mutex is for tests, which run apps side by side.
var undoWatches = struct {
	sync.Mutex
	m map[Service]*undoWatch
}{m: map[Service]*undoWatch{}}

// undoWatchFor returns svc's undoWatch, made at first.
func undoWatchFor(svc Service) *undoWatch {
	undoWatches.Lock()
	defer undoWatches.Unlock()
	w := undoWatches.m[svc]
	if w == nil {
		w = &undoWatch{moved: map[string]int{}}
		undoWatches.m[svc] = w
	}
	return w
}

// NewState makes the controller in cx and asks the service for the scan it keeps. A scan lives as long as cx: the app's scope through Provide, the page's when the page has no State provided.
func NewState(cx *core.Scope, svc Service) *State {
	s := &State{cx: cx, ctx: cx.Context(), svc: svc, answers: map[askKey]askai.Answer{},
		Loaded:   core.NewSignal(cx, false),
		Current:  core.NewSignalFunc[*app.SpaceSummary](cx, nil, nil),
		Picking:  core.NewSignal(cx, false),
		Scanning: core.NewSignal[*ScanRequest](cx, nil),
		Progress: core.NewSignalFunc[*app.SpaceProgress](cx, nil, nil),
		Err:      core.NewSignalFunc[sentence](cx, nil, nil),
		Choosing: core.NewSignal(cx, false),
		arrive:   core.NewSignal[nav.SpaceView](cx, ""),
		results:  core.NewSignal[*Results](cx, nil),
		undo:     undoWatchFor(svc),
	}
	async.Do(cx, s.ctx, func(context.Context) (*app.SpaceSummary, error) { return svc.Current(), nil },
		func(sum *app.SpaceSummary, _ error) {
			// A scan that ended first already holds the newer result.
			if s.Current.GetUntracked() == nil {
				s.Current.Set(sum)
			}
			s.Loaded.Set(true)
			s.rescanIfUndone()
		})
	return s
}

// Phase returns what the page shows; reading it subscribes. A scan of the location whose results show keeps them (InPlace).
func (s *State) Phase() Phase {
	switch {
	case s.Scanning.Get() != nil && !s.InPlace():
		return PhaseScanning
	case !s.Loaded.Get():
		return PhaseLoading
	case s.Current.Get() != nil && !s.Picking.Get():
		return PhaseResults
	}
	return PhaseStart
}

// summary is the last scan, the zero summary before the first; reading it subscribes.
func (s *State) summary() app.SpaceSummary {
	if sum := s.Current.Get(); sum != nil {
		return *sum
	}
	return app.SpaceSummary{}
}

// InPlace reports whether the running scan is of the location of the last scan (重新扫描, an undo), whose results then stay while it runs; reading it subscribes.
func (s *State) InPlace() bool {
	r, cur := s.Scanning.Get(), s.Current.Get()
	return r != nil && cur != nil && samePath(r.Path, cur.Root.Path)
}

// samePath reports whether a and b name the same folder.
func samePath(a, b string) bool { return filepath.Clean(a) == filepath.Clean(b) }

// Fraction is how far the running scan is, when the bytes it will count are expected: what it counted of them, short of the whole until it ends, since the expectation is a guess; known is false without one. Reading it subscribes.
func (s *State) Fraction() (fraction float64, known bool) {
	r := s.Scanning.Get()
	if r == nil || r.Expected <= 0 {
		return 0, false
	}
	if p := s.Progress.Get(); p != nil {
		return min(float64(p.Bytes)/float64(r.Expected), 0.99), true
	}
	return 0, true
}

// Percent renders Fraction, e.g. "42%", "" when it is not known; reading it subscribes.
func (s *State) Percent() string {
	f, ok := s.Fraction()
	if !ok {
		return ""
	}
	return strconv.Itoa(int(f*100)) + "%"
}

// Scan starts scanning req; it does nothing while a scan runs.
func (s *State) Scan(req ScanRequest) {
	if s.Scanning.GetUntracked() != nil {
		return
	}
	s.start(req)
}

// start starts scanning req, stopping a scan that runs; that scan's progress and result no longer reach the page, and the new one reaches the service once it has returned.
func (s *State) start(req ScanRequest) {
	if s.cancel != nil {
		s.cancel()
	}
	s.seq++
	seq := s.seq
	s.stopped = false
	s.Err.Set(nil)
	// Scanning the location of the results again shows them, the start screen over them or not.
	if cur := s.Current.GetUntracked(); cur != nil && samePath(req.Path, cur.Root.Path) {
		s.Picking.Set(false)
	}
	s.Progress.Set(nil)
	s.Scanning.Set(&req)
	feed := async.NewFeed(s.cx, progressEvery, func(p app.SpaceProgress) {
		if seq == s.seq {
			s.Progress.Set(&p)
		}
	})
	run, cancel := context.WithCancel(s.ctx)
	s.cancel = cancel
	prev, done := s.done, make(chan struct{})
	s.done = done
	async.Do(s.cx, run, func(ctx context.Context) (app.SpaceSummary, error) {
		defer close(done)
		defer feed.Flush()
		// The service refuses a scan until the one it runs returns, and the scan replaced was only just cancelled.
		if prev != nil {
			<-prev
		}
		if err := ctx.Err(); err != nil {
			return app.SpaceSummary{}, err
		}
		return s.svc.Scan(ctx, req.Path, feed.Send)
	}, func(sum app.SpaceSummary, err error) {
		cancel()
		if seq != s.seq {
			return
		}
		s.cancel = nil
		if err == nil {
			s.Current.Set(&sum)
			s.Picking.Set(false)
			// The scan read the disk after the undo it may have waited for.
			s.undo.pending = false
		} else if !s.stopped {
			s.Err.Set(errorSentence(err))
		}
		s.Progress.Set(nil)
		s.Scanning.Set(nil)
	})
}

// Stop cancels the running scan; the page goes back to where it was, without an error.
func (s *State) Stop() {
	if s.cancel == nil {
		return
	}
	s.stopped = true
	s.cancel()
}

// Rescan scans the last scan's location again, its results staying while it runs.
func (s *State) Rescan() {
	if sum := s.Current.GetUntracked(); sum != nil {
		s.Scan(ScanRequest{Path: sum.Root.Path, Name: sum.Name, Label: sum.Label, Expected: sum.Root.Size})
	}
}

// Choose opens the system's folder picker over the page shown in cx (a picker needs the page's window, not the app's scope the State may live in) and scans the folder picked; cancelling it leaves the page as it is.
func (s *State) Choose(cx *core.Scope) {
	if s.Choosing.GetUntracked() {
		return
	}
	s.Err.Set(nil)
	s.Choosing.Set(true)
	cx.PickDirectories(core.PickDirectoriesOptions{}, func(dirs []core.Directory, err error) {
		s.Choosing.Set(false)
		if err != nil {
			s.Err.Set(say(locales.Messages.PickerFailed))
			return
		}
		if len(dirs) == 0 || dirs[0].Path == "" {
			return
		}
		s.scanFolder(dirs[0].Path)
	})
}

// scanFolder scans the folder path the user picked or dragged in, named after it.
func (s *State) scanFolder(path string) {
	name := format.BaseName(path)
	if name == "" {
		name = path
	}
	s.Scan(ScanRequest{Path: path, Name: name})
}

// CanDrop reports whether a folder dragged onto the page would be scanned: no scan runs and the folder picker is not open; reading it subscribes.
func (s *State) CanDrop() bool { return s.Scanning.Get() == nil && !s.Choosing.Get() }

// Drop scans the folder dragged onto the page as Choose does the one picked, uris being what was dropped, or returns why anything but one folder is refused.
func (s *State) Drop(uris []string) (refused sentence) {
	dirs, _ := kit.DroppedFolders(uris)
	switch {
	case len(uris) > 1:
		return say(locales.Messages.DropOne)
	case len(dirs) == 0:
		return say(locales.Messages.DropFolder)
	}
	s.scanFolder(dirs[0])
	return nil
}

// ChangeLocation shows the start screen over the results (更换位置).
func (s *State) ChangeLocation() { s.Picking.Set(true) }

// Return goes back from the start screen to the last scan's results, scanning them again when an undo changed them meanwhile.
func (s *State) Return() {
	s.Err.Set(nil)
	s.Picking.Set(false)
	s.rescanIfUndone()
}

// Open is called as the page opens with what the link that opened it asked for, "" for none: the start screen then shows, over the results, until they are found to be what was asked for (atDisk). A scan that runs is not for a link to hide.
func (s *State) Open(view nav.SpaceView) {
	if s.Scanning.GetUntracked() != nil {
		view = ""
	}
	s.arrive.Set(view)
	if view != "" {
		s.Picking.Set(true)
	}
}

// atDisk ends the arrival at the startup disk, startup, and reports whether its card is what to show: a kept scan of the disk shows instead.
func (s *State) atDisk(startup app.SpaceVolume) bool {
	s.arrive.Set("")
	if cur := s.Current.GetUntracked(); cur != nil && samePath(startup.Path, cur.Root.Path) {
		s.Return()
		return false
	}
	return true
}

// name gives the running scan what is known of its location when it was asked for by path alone (ScanPath): the name the start screen shows, and for a disk how much there is to count.
func (s *State) name(known app.SpaceLocations) {
	r := s.Scanning.GetUntracked()
	if r == nil || r.Expected > 0 {
		return
	}
	next := *r
	for _, t := range known.Targets {
		if samePath(t.Path, r.Path) {
			next.Name, next.Label = t.Name, t.Label
		}
	}
	for _, v := range known.Volumes {
		if samePath(v.Path, r.Path) {
			next.Name, next.Label, next.Expected = v.Name, v.Label, max(0, v.Total-v.Free)
		}
	}
	if next.Name != r.Name || next.Expected != r.Expected {
		s.Scanning.Set(&next)
	}
}

// ScanPath scans the folder path, named after it (空间变化's 在空间透视中查看), in place of a scan that runs: the user asked for this folder.
func (s *State) ScanPath(path string) {
	name := format.BaseName(path)
	if name == "" {
		name = path
	}
	if r := s.Scanning.GetUntracked(); r != nil && r.Path == path {
		return
	}
	if cur := s.Current.GetUntracked(); cur != nil && samePath(path, cur.Root.Path) {
		s.start(ScanRequest{Path: path, Name: cur.Name, Label: cur.Label, Expected: cur.Root.Size})
		return
	}
	s.start(ScanRequest{Path: path, Name: name})
}

// Moved remembers runID, the history run of a move to the Trash this page made, so its undo scans again.
func (s *State) Moved(runID string) {
	if runID != "" {
		s.undo.moved[runID] = 0
	}
}

// Undone looks for moves of the page that undid (store.Overview.Undid) counts as put back, whole or in part, also while another page showed: then the last scan's sizes are out of date, so the page scans its location again, its results staying, at once when they show, else once they do. The page calls it as it opens and after every undo.
func (s *State) Undone(undid func(runID string) int) {
	for id, seen := range s.undo.moved {
		if n := undid(id); n > seen {
			s.undo.moved[id] = n
			s.undo.pending = true
		}
	}
	s.rescanIfUndone()
}

// rescanIfUndone scans the last scan's location again when an undo asked for it and its results show; a scan running already reads the disk as it is.
func (s *State) rescanIfUndone() {
	if !s.undo.pending || !s.Loaded.GetUntracked() || s.Current.GetUntracked() == nil || s.Picking.GetUntracked() || s.Scanning.GetUntracked() != nil {
		return
	}
	s.undo.pending = false
	s.Rescan()
}

// trashed replaces the root of the scan scanID, if it is still the current one, with root corrected after a move to the Trash.
func (s *State) trashed(scanID string, root app.SpaceEntry) {
	cur := s.Current.GetUntracked()
	if cur == nil || cur.ScanID != scanID {
		return
	}
	next := *cur
	next.Root = root
	s.Current.Set(&next)
}
