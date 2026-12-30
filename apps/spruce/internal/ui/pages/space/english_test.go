package space

import (
	"testing"
	"time"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/growth"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/pages/space/locales"
	"spruce/apps/spruce/internal/ui/pages/space/spacefake"
)

func TestEnglishPlurals(t *testing.T) {
	m := locales.In("en")
	for _, tc := range []struct{ got, want string }{
		{EntryLabel("en", app.SpaceEntry{Kind: app.SpaceOther, Count: 1}), "1 other item"},
		{EntryLabel("en", app.SpaceEntry{Kind: app.SpaceOther, Count: 4}), "4 other items"},
		{EntryLabel("en", app.SpaceEntry{Kind: app.SpaceFiles, Count: 1}), "1 small file"},
		{EntryLabel("en", app.SpaceEntry{Kind: app.SpaceFiles, Count: 30}), "30 small files"},
		{FileCount("en", 1), "1 file"},
		{FileCount("en", 1204), "1,204 files"},
		{m.SelectedItems(1), "1 item"},
		{m.SelectedItems(2), "2 items"},
		{m.DeniedFolders(1), "1 folder couldn't be read for lack of permission"},
		{m.DeniedFolders(3), "3 folders couldn't be read for lack of permission"},
		{m.NoneMoved(1, "in use"), "The 1 item wasn't moved: in use"},
		{m.NoneMoved(2, "in use"), "None of the 2 items was moved: in use"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

func TestEnglishVolume(t *testing.T) {
	u := UsageOf("en", app.SpaceVolume{Total: 500e9, Free: 120e9})
	if want := spacefake.Size(120e9) + " free of " + spacefake.Size(500e9); u.Text != want {
		t.Errorf("usage %q", u.Text)
	}
	if got := UsedText("en", u.Share); got != "76% used" {
		t.Errorf("used %q", got)
	}
}

// TestEnglishConfirmations checks that the question says what moves, where to, what may be in use, and whether Spruce can undo it or the user puts it back from the Trash.
func TestEnglishConfirmations(t *testing.T) {
	now := time.Now()
	entry := func(name string, size int64, ago time.Duration) app.SpaceEntry {
		return app.SpaceEntry{Kind: app.SpaceFile, Name: name, Path: "/x/" + name, Size: size, ModTime: now.Add(-ago)}
	}
	old, other := entry("big.iso", 3e9, 48*time.Hour), entry("old.zip", 1e9, 48*time.Hour)
	recent, fresh := entry("live.db", 1e9, 5*time.Minute), entry("new.db", 1e9, 0)
	trash := format.In("en").Trash()
	size := spacefake.Size
	undo, restore := " You can undo the move afterwards.", " If you need to, you can put items back where they were from the "+trash+"."
	for _, tc := range []struct {
		name    string
		undo    bool
		entries []app.SpaceEntry
		want    string
	}{
		{"one", true, []app.SpaceEntry{old}, "“big.iso” (" + size(3e9) + ") will be moved to the " + trash + "." + undo},
		{"one, not undoable", false, []app.SpaceEntry{old}, "“big.iso” (" + size(3e9) + ") will be moved to the " + trash + "." + restore},
		{"several", true, []app.SpaceEntry{old, other}, "2 items (" + size(4e9) + ") will be moved to the " + trash + "." + undo},
		{"one in use", true, []app.SpaceEntry{recent}, "“live.db” (" + size(1e9) + ") will be moved to the " + trash + ". It was still being changed 5 minutes ago and may be in use." + undo},
		{"one in use now", true, []app.SpaceEntry{fresh}, "“new.db” (" + size(1e9) + ") will be moved to the " + trash + ". It was still being changed just now and may be in use." + undo},
		{"one of several in use", false, []app.SpaceEntry{old, recent}, "2 items (" + size(4e9) + ") will be moved to the " + trash + ". 1 of the files was still being changed within the last hour and may be in use." + restore},
		{"two of several in use", false, []app.SpaceEntry{old, recent, fresh}, "3 items (" + size(5e9) + ") will be moved to the " + trash + ". 2 of the files were still being changed within the last hour and may be in use." + restore},
	} {
		r := &Results{moves: Moves{Undo: func() bool { return tc.undo }}}
		if got := r.ConfirmMessage("en", tc.entries, now); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

func TestEnglishTrashToast(t *testing.T) {
	trash := format.In("en").Trash()
	moved := app.SpaceTrashResult{Trashed: 3e9, Items: 1, Failed: []app.SpaceFailure{}, RunID: "run-1", Undoable: true}
	text := spacefake.Size(3e9) + " moved to the " + trash
	restore := ". If you need to, you can restore it from the " + trash
	failed := func(n int) func(*app.SpaceTrashResult) {
		return func(r *app.SpaceTrashResult) {
			for range n {
				r.Failed = append(r.Failed, app.SpaceFailure{Path: "/a", Reason: msg.Raw("x")})
			}
		}
	}
	for _, tc := range []struct {
		name string
		res  app.SpaceTrashResult
		undo bool
		want string
	}{
		{"undoable", moved, true, text},
		{"one not undoable", with(moved, func(r *app.SpaceTrashResult) { r.NotUndoable = 1 }), true, text + ". The move of 1 item can't be undone"},
		{"two not undoable", with(moved, func(r *app.SpaceTrashResult) { r.NotUndoable = 2 }), true, text + ". The move of 2 items can't be undone"},
		{"one left", with(moved, failed(1)), true, text + ". 1 item couldn't be processed"},
		{"two left", with(moved, failed(2)), true, text + ". 2 items couldn't be processed"},
		{"recycle bin", with(moved, func(r *app.SpaceTrashResult) { r.Undoable = false }), false, text + restore},
		{"not recorded", with(moved, func(r *app.SpaceTrashResult) { r.NotRecorded = true }), true, text + ". This action wasn't written to the history."},
	} {
		if got := TrashToast("en", tc.res, tc.undo).Text; got != tc.want {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}

func TestEnglishGrowth(t *testing.T) {
	now := time.Date(2026, 11, 15, 14, 0, 0, 0, time.Local)
	for since, want := range map[time.Time]string{
		now.Add(-30 * time.Minute):    "1 hour ago",
		now.Add(-6 * time.Hour):       "6 hours ago",
		now.Add(-5 * 24 * time.Hour):  "Tuesday",
		now.Add(-20 * 24 * time.Hour): format.In("en").MonthDay(now.Add(-20*24*time.Hour), now),
	} {
		g := growth.Growth{Before: 1e9, After: 7e9, Since: since}
		if got := GrowthSentence("en", g, now); got != "Up "+spacefake.Size(6e9)+" from "+want {
			t.Errorf("sentence %q", got)
		}
		g.AtLeast = true
		if got := GrowthSentence("en", g, now); got != "Up at least "+spacefake.Size(6e9)+" from "+want {
			t.Errorf("sentence %q", got)
		}
	}
	if got := GrowthNone("en", GrowthDay); got != "No location grew noticeably in the last 24 hours." {
		t.Errorf("none %q", got)
	}
}
