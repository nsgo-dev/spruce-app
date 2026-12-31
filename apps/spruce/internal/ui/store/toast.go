package store

import (
	"errors"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/ui/shared/locales"
)

// Toast is one message of the toast at the bottom of the main area: after a move to the Trash 「已移到废纸篓 3.1 GB」 with 撤销, after a clean that left items 查看.
type Toast struct {
	// Text is what it says, in Simplified Chinese when Says is set.
	Text string
	// Says, when set, writes the text in the language shown, so the toast follows a change of it (In).
	Says Sentence
	// UndoRun, when set, shows 撤销, which puts back what that history run moved (macOS).
	UndoRun string
	// ViewRun, when set, shows 查看, which opens that run in 操作历史.
	ViewRun string
	// Recycled is set when items went to a Recycle Bin Spruce cannot restore from, and shows 打开回收站 there (Trash.CanOpen).
	Recycled bool
	// Duration is how long it stays: 6 s, or 10 s with 撤销 or 查看.
	Duration time.Duration
}

// Sentence is what a toast says, kept as what it is about and written in the language the app shows. Its implementations compare with ==, as Toast does.
type Sentence interface {
	// In writes the sentence in lang, a BCP 47 tag.
	In(lang string) string
}

// In is what the toast says in lang, a BCP 47 tag.
func (t Toast) In(lang string) string {
	if t.Says != nil {
		return t.Says.In(lang)
	}
	return t.Text
}

// Toasts holds the one toast the shell shows, shared by 概览, the drill-down views, 空间透视 and the automatic rules; a new one replaces the one shown, whose 撤销 stays possible in 操作历史.
type Toasts struct {
	current *core.Signal[*Toast]
	// later is a passing message (ShowLater) that waits for the toast with 撤销 to go.
	later *Toast
}

func newToasts(cx *core.Scope) *Toasts {
	return &Toasts{current: core.NewSignal[*Toast](cx, nil)}
}

// Show replaces the toast with x; showing the same message again starts its time again.
func (t *Toasts) Show(x Toast) {
	t.later = nil
	t.current.Set(&x)
}

// ShowLater shows x, a passing message (a failed 在访达中显示), as Show does; while the toast shown offers 撤销, x waits until that one goes, so the message does not take 撤销 out of sight. A newer Show drops it.
func (t *Toasts) ShowLater(x Toast) {
	if c := t.current.GetUntracked(); c != nil && c.UndoRun != "" {
		t.later = &x
		return
	}
	t.Show(x)
}

// Current returns the toast shown, nil for none; reading it subscribes.
func (t *Toasts) Current() *Toast { return t.current.Get() }

// Dismiss takes the toast away, and shows the message that waited for it (ShowLater).
func (t *Toasts) Dismiss() {
	next := t.later
	t.later = nil
	t.current.Set(next)
}

// ToastText is text, what a run did in lang, a BCP 47 tag, followed by a sentence when the run is missing from 操作历史 (notRecorded).
func ToastText(lang, text string, notRecorded bool) string {
	if notRecorded {
		return locales.In(lang).ToastNotRecorded(text)
	}
	return text
}

// ErrorText is the sentence of an error of the stores or of what is behind them in lang, a BCP 47 tag.
func ErrorText(lang string, err error) string {
	if errors.Is(err, errNoOverview) {
		return locales.In(lang).OverviewMissing()
	}
	return app.ErrorText(lang, err)
}

// failure is the Sentence of an error.
type failure struct{ err error }

func (f failure) In(lang string) string { return ErrorText(lang, f.err) }

// ErrorToast says why something did not work.
func ErrorToast(err error) Toast {
	return Toast{Text: err.Error(), Says: failure{err}, Duration: 6 * time.Second}
}

// BrowserFailedToast says that no browser opened an address.
func BrowserFailedToast() Toast { return said(browserFailed{}, 6*time.Second) }

type browserFailed struct{}

func (browserFailed) In(lang string) string { return locales.In(lang).BrowserFailed() }

// undone is what an Undo put back.
type undone struct {
	restored, failed int
	notRecorded      bool
}

func (u undone) In(lang string) string {
	text := locales.In(lang).UndoneAll(u.restored)
	if u.failed > 0 {
		text = locales.In(lang).UndoneSome(u.restored, u.failed)
	}
	return ToastText(lang, text, u.notRecorded)
}

// said is a toast that says s for d.
func said(s Sentence, d time.Duration) Toast {
	return Toast{Text: s.In("zh-Hans"), Says: s, Duration: d}
}

// UndoneToast is the toast after a 撤销, from the toast or 应用卸载's done card: all put back, some put back with 查看 to read why the rest was not, or the error.
func UndoneToast(out app.RestoreOutcome, err error) Toast {
	if err != nil {
		return ErrorToast(err)
	}
	says := undone{restored: out.Restored, failed: out.Failed, notRecorded: out.NotRecorded}
	if out.Failed == 0 {
		return said(says, 6*time.Second)
	}
	t := said(says, 10*time.Second)
	t.ViewRun = out.RunID
	return t
}
