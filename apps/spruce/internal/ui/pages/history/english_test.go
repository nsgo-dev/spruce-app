package history_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	enginehist "spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/history"
	"spruce/apps/spruce/internal/ui/pages/history/historyfake"
	"spruce/apps/spruce/internal/ui/pages/history/locales"
	"spruce/apps/spruce/internal/ui/store/storefake"
)

// said is a message the engine's catalogs hold in every language, with the Chinese a record keeps beside it.
var said = enginehist.Line{Msg: msg.New("app.unknownMessage", nil), Text: "没有更多信息"}

// The texts of a run in English, with one and with several of what they count.
func TestEnglishTexts(t *testing.T) {
	en, f := locales.In("en"), format.In("en")
	totals := func(kind enginehist.Kind, s enginehist.Totals) string {
		r := span("x", kind, daysAgo(0, 1, 0, 0), 1)
		r.Summary = &s
		return history.RunSummary(en, f, "en", r).String()
	}
	tasks := func(outcomes ...taskresult.Outcome) string {
		r := span("m", enginehist.KindMaintenance, daysAgo(0, 1, 0, 0), 1)
		for _, o := range outcomes {
			r.Results = append(r.Results, taskresult.Result{Outcome: o})
		}
		return history.RunSummary(en, f, "en", r).String()
	}
	moved := enginehist.Run{ID: "m"}
	note := func(items, failed int) string {
		return history.RestoredNote(en, moved, []enginehist.Run{{Kind: enginehist.KindRestore, RestoreOf: "m", Summary: &enginehist.Totals{Items: items, Failed: failed}}})
	}
	toast := func(out app.RestoreOutcome) string {
		text, _, _ := history.RestoreToast(en, out)
		return text
	}
	gb, trash := format.Bytes(1_000_000_000), f.Trash()
	now := time.Date(2026, 11, 14, 15, 0, 0, 0, time.Local)
	for _, c := range []struct{ got, want string }{
		{totals(enginehist.KindSystemJunk, enginehist.Totals{Freed: 1_000_000_000, Items: 1}), "Freed " + gb + ", 1 item"},
		{totals(enginehist.KindSystemJunk, enginehist.Totals{Freed: 1_000_000_000, Items: 1260, Failed: 1}), "Freed " + gb + ", 1,260 items · 1 item couldn't be processed"},
		{totals(enginehist.KindUninstall, enginehist.Totals{Trashed: 1_000_000_000, Items: 2, Failed: 2}), "Moved " + gb + " to the " + trash + ", 2 items · 2 items couldn't be processed"},
		{totals(enginehist.KindSmartScan, enginehist.Totals{Freed: 1_000_000_000, Trashed: 1_000_000_000, Items: 3}), "Freed " + gb + ", moved " + gb + " to the " + trash + ", 3 items"},
		{totals(enginehist.KindRestore, enginehist.Totals{Trashed: 1_000_000_000, Items: 1}), "Put back 1 item (" + gb + ")"},
		{totals(enginehist.KindRestore, enginehist.Totals{Trashed: 1_000_000_000, Items: 3, Failed: 2}), "Put back 3 items (" + gb + ") · 2 items couldn't be put back"},
		{history.RunSummary(en, f, "en", enginehist.Run{Kind: enginehist.KindDevJunk}).String(), "No result was recorded"},
		{tasks(taskresult.Applied), "Done"},
		{tasks(taskresult.Applied, taskresult.Applied), "2 tasks completed"},
		{tasks(taskresult.Applied, taskresult.Unchanged, taskresult.Failed), "2 tasks completed · 1 task not completed"},
		{history.CountText(en, 1, 1, true), "1 record, kept for the last 1 day"},
		{history.CountText(en, 3, 180, true), "3 records, kept for the last 180 days"},
		{history.CountText(en, 3, 0, false), "3 records"},
		{note(1, 0), "Put back"},
		{note(1, 1), "Put back 1 item"},
		{note(2, 1), "Put back 2 items"},
		{toast(app.RestoreOutcome{Restored: 1}), "Put back 1 item"},
		{toast(app.RestoreOutcome{Restored: 4, NotRecorded: true}), "Put back 4 items. This wasn't recorded in the history."},
		{toast(app.RestoreOutcome{Restored: 2, Failed: 1}), "Put back 2 items; 1 item couldn't be put back"},
		{toast(app.RestoreOutcome{Restored: 1, Failed: 2, NotRecorded: true}), "Put back 1 item; 2 items couldn't be put back. This wasn't recorded in the history."},
		{history.DayLabel(en, f, now, now), "Today"},
		{history.DayLabel(en, f, now.AddDate(0, 0, -1), now), "Yesterday"},
		{history.DayLabel(en, f, now.AddDate(0, 0, -12), now), "Nov 2"},
		{history.DayLabel(en, f, now.AddDate(-1, 0, 0), now), "Nov 14, 2025"},
		{history.KindTitle(en, "en", enginehist.KindAuto), "Automatic cleanup"},
		{history.KindTitle(en, "en", "future"), "Other operation"},
		{history.RunTitle(en, "en", enginehist.Run{Kind: enginehist.KindAuto, Rule: "build-output"}, nil, ""), "Build output of idle projects"},
	} {
		if c.got != c.want {
			t.Errorf("%q, want %q", c.got, c.want)
		}
	}
}

// Large counts stay without separators in Chinese, as they were.
func TestChineseKeepsItsFigures(t *testing.T) {
	r := span("d", enginehist.KindDevJunk, daysAgo(0, 1, 0, 0), 1)
	r.Summary = &enginehist.Totals{Freed: 1_000_000_000, Items: 1260, Failed: 1001}
	if got, want := history.RunSummary(locales.In("zh-Hans"), format.In("zh-Hans"), "zh-Hans", r).String(), "释放 "+format.Bytes(1_000_000_000)+"，1260 项 · 1001 项未能处理"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

// englishRuns are a clean-up and a maintenance run recorded with messages, and one of an older version, which has only its Chinese.
func englishRuns() []enginehist.Run {
	clean := span("j1", enginehist.KindSystemJunk, daysAgo(0, 9, 0, 0), 5)
	clean.Summary = &enginehist.Totals{Freed: 1_200_000_000, Items: 34, Failed: 1}
	clean.Lines = []enginehist.Line{said}
	clean.Details = enginehist.Texts(clean.Lines)
	tasks := span("m1", enginehist.KindMaintenance, daysAgo(0, 8, 0, 0), 5)
	tasks.Results = []taskresult.Result{{TaskID: "dns", Outcome: taskresult.Applied, Msg: said.Msg, Message: said.Text},
		{TaskID: "databases", Outcome: taskresult.Skipped, Message: "Safari 仍在运行，已跳过"}}
	old := span("o1", enginehist.KindSpace, daysAgo(0, 7, 0, 0), 1)
	old.Summary = &enginehist.Totals{Freed: 100, Items: 1}
	old.Details = []string{"~/Movies/b.mov：没有权限移动这个项目"}
	return []enginehist.Run{clean, tasks, old}
}

func TestShowsAndFindsTheRunsInEnglish(t *testing.T) {
	p := startWith(t, historyfake.New(englishRuns()...), options{locale: "en"})
	p.WaitFor("id:run-j1", wait)
	p.WaitUntil(wait, func() bool { return p.Find("id:history-count").Text == "3 records, kept for the last 180 days" })
	if got := p.Find("id:day-" + dayKey(0)).Props.Label; got != "Today" {
		t.Errorf("today's region is %q", got)
	}
	p.Find("id:run-j1 >> text:Freed " + format.Bytes(1_200_000_000) + ", 34 items")
	p.Find("id:run-j1 >> text: · 1 item couldn't be processed")
	p.Find("id:run-j1 >> text:9:00 AM")
	for _, id := range []string{"j1", "m1", "o1"} {
		p.Press("id:run-" + id + "-head")
		p.WaitFor("id:run-"+id+" >> id:run-details", wait)
	}
	p.Find("id:run-j1 >> text:No details available")
	if got := p.Find("id:run-j1 >> id:run-times").Text; got != "Started 9:00:00 AM · Ended 9:00:05 AM · Took 5 sec" {
		t.Errorf("times %q", got)
	}
	if status, text := p.Find("id:task-dns-status").Text, p.Find("id:task-dns-message").Text; status != "Done" || text != "No details available" {
		t.Errorf("task %q %q", status, text)
	}
	// A record of an older version reads as it was written.
	if status, text := p.Find("id:task-databases-status").Text, p.Find("id:task-databases-message").Text; status != "Skipped" || text != "Safari 仍在运行" {
		t.Errorf("old task %q %q", status, text)
	}
	p.Find("id:run-o1 >> text:~/Movies/b.mov：没有权限移动这个项目")

	// The search looks for what is shown: the Chinese kept beside a message is not.
	for _, tc := range []struct {
		query string
		want  []string
	}{{"no details", []string{"j1", "m1"}}, {"没有更多信息", nil}, {"movies/b", []string{"o1"}}} {
		p.Clear("id:history-search")
		p.Type("id:history-search", tc.query)
		p.WaitUntil(wait, func() bool { return reflect.DeepEqual(p.rows("role:region"), tc.want) })
	}
	if got := p.Find("id:history-shown").Text; got != "Showing 1 of 3" {
		t.Errorf("count %q", got)
	}
}

// The page follows a change of the language while it is open: the error, the rows and the runs shown open.
func TestFollowsTheLanguage(t *testing.T) {
	svc := historyfake.New(englishRuns()...)
	svc.FailList(errors.New("disk"))
	p := startWith(t, svc, options{})
	p.WaitFor("id:history-error", wait)
	english := func() { p.scope.SetLocale("en") }
	p.Post(english)
	p.WaitFor("text:Couldn't read the history: disk", wait)
	p.Press("id:history-retry")
	p.WaitFor("id:run-j1-head", wait)
	p.Post(func() { p.scope.SetLocale("zh-Hans") })
	p.WaitUntil(wait, func() bool { return p.Find("id:day-"+dayKey(0)).Props.Label == "今天" })
	p.Press("id:run-j1-head")
	p.WaitFor("id:run-j1 >> text:没有更多信息", wait)
	p.Post(english)
	p.WaitFor("id:run-j1 >> text:No details available", wait)
	if n := len(svc.Limits()); n != 2 {
		t.Errorf("the change of language loaded the runs again: %d loads", n)
	}
}

// A 放回原处 that ends after the user left the page still says so, in the language the app shows.
func TestRestoreToastInEnglishAfterLeaving(t *testing.T) {
	svc := historyfake.New(trashRun("t1"))
	svc.SetRestorable("t1")
	ov := storefake.NewOverview(app.OverviewState{Phase: app.OverviewIdle})
	ov.UndoRelease = make(chan struct{})
	ov.OnUndo = func(context.Context, string) (app.RestoreOutcome, error) {
		return app.RestoreOutcome{RunID: "r1", Restored: 1, Failed: 2}, nil
	}
	p := startWith(t, svc, options{overview: ov, locale: "en", kept: true})
	p.WaitFor("id:run-t1-restore", wait)
	p.Find("id:run-t1-restore >> text:Put back")
	p.Press("id:run-t1-restore")
	p.WaitFor("id:run-t1-restore >> text:Putting back…", wait)
	p.Post(func() { p.nav.Go(nav.Space) })
	p.WaitFor("text:elsewhere", wait)
	close(ov.UndoRelease)
	p.WaitUntil(wait, func() bool { return p.stores.Toasts.Current() != nil })
	if got := p.stores.Toasts.Current(); got.Text != "Put back 1 item; 2 items couldn't be put back" || got.ViewRun != "r1" {
		t.Errorf("toast %+v", got)
	}
}

// Long words, as the pseudo locale writes them, stay inside the page in a small window.
func TestLongTextsFit(t *testing.T) {
	r := trashRun("t1")
	r.Summary.Failed = 2
	r.Lines = []enginehist.Line{{Msg: said.Msg, Text: said.Text, Path: filepath.FromSlash("/Users/me/x")}}
	svc := historyfake.New(append(englishRuns(), r)...)
	svc.SetRestorable("t1")
	p := startWith(t, svc, options{locale: "en-XA", size: nsgotest.Size(732, 680)})
	p.WaitFor("id:run-t1-restore", wait)
	for _, id := range []string{"m1", "t1"} {
		p.Press("id:run-" + id + "-head")
		p.WaitFor("id:run-"+id+" >> id:run-details", wait)
	}
	for _, v := range p.Query("text:/./") {
		f := v.WindowFrame()
		if f.Origin.X < 0 || f.Origin.X+f.Size.Width > 732 || f.Size.Width < 10 && strings.TrimSpace(v.Text) != "" {
			t.Errorf("%q at %v", v.Text, f)
		}
		for a := v.Parent; a != nil; a = a.Parent {
			if b := a.WindowFrame(); f.Origin.X+f.Size.Width > b.Origin.X+b.Size.Width+core.Points(0.5) {
				t.Errorf("%q at %v leaves %v", v.Text, f, b)
				break
			}
		}
	}
}
