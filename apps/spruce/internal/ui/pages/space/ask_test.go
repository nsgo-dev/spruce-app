package space_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/askai"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/space/spacefake"
)

// askButton is 这是什么？ of name's row in the 大文件 list, whose rows have the room for it.
func askButton(name string) string {
	return largeList + ` >> role:button "` + name + ` 是什么？"`
}

// startAsking shows the 大文件 tab with asker.
func startAsking(t *testing.T, asker *spacefake.Asker, opts ...nsgotest.Option) *page {
	t.Helper()
	p := &page{svc: spacefake.New(time.Now()), files: &spacefake.Files{}, fakes: newFakes(t), ask: asker}
	p.fakes.Locations = spacefake.Locations()
	mount(t, p, true, opts...)
	p.WaitFor("id:tab-large", wait)
	p.Press("id:tab-large")
	p.WaitFor(largeList, wait)
	p.Settle()
	return p
}

func (p *page) asked(t *testing.T, asker *spacefake.Asker, want ...string) {
	t.Helper()
	p.WaitUntil(wait, func() bool { got, _ := asker.Asked(); return slices.Equal(got, want) })
}

// TestAsk: nothing is sent before the button is pressed, the dialog shows what is, and then what the tool said.
func TestAsk(t *testing.T) {
	asker := &spacefake.Asker{OnAsk: func(string, askai.Question) (askai.Answer, error) {
		return askai.Answer{Owner: "虚拟机", What: "一张系统盘。", Consequence: "要重新下载。", Verdict: askai.VerdictRebuilt}, nil
	}}
	p := startAsking(t, asker)
	p.WaitFor(askButton("big.iso"), wait)
	p.Press(askButton("big.iso"))
	p.WaitFor("id:ask-dialog", wait)
	p.Settle()
	for _, text := range []string{"text:/^文件 · .*年.*月.*日 修改$/", "text:以上信息会发送给 Claude，这个项目里的内容不会。"} {
		if !p.Exists("id:ask-dialog >> " + text) {
			t.Errorf("the dialog does not show %s", text)
		}
	}
	if sent := p.Find("id:ask-sent >> text:/~/").Text; sent != "~"+strings.TrimPrefix(spacefake.ISO.Path, spacefake.Home) {
		t.Errorf("the dialog shows %q", sent)
	}
	if got, _ := asker.Asked(); len(got) > 0 {
		t.Fatalf("asked before the button was pressed: %q", got)
	}
	p.Press("id:ask-send")
	p.WaitFor("id:ask-answer", wait)
	p.asked(t, asker, "claude "+spacefake.ISO.Path+" zh-Hans")
	for _, text := range []string{"虚拟机", "多半能重新生成", "一张系统盘。", "要重新下载。"} {
		if !p.Exists("id:ask-answer >> text:" + text) {
			t.Errorf("the answer does not say %q", text)
		}
	}
	if p.Exists("id:ask-send") {
		t.Error("the question can be sent again over its answer")
	}
	if want := []string{"正在询问…", "虚拟机\n多半能重新生成\n一张系统盘。\n要重新下载。"}; !slices.Equal(p.Announced, want) {
		t.Errorf("announced %q, want %q", p.Announced, want)
	}

	// Another tool is asked anew, and is the one asked from then on.
	p.Press("id:ask-tool-codex")
	p.WaitForGone("id:ask-answer", wait)
	p.WaitFor("id:ask-send", wait)
	p.Press("id:ask-send")
	p.asked(t, asker, "claude "+spacefake.ISO.Path+" zh-Hans", "codex "+spacefake.ISO.Path+" zh-Hans")
	p.WaitUntil(wait, func() bool { return p.stores.Settings.Value().General.AskTool == "codex" })
	p.Press("id:ask-close")
	p.WaitForGone("id:ask-dialog", wait)
	if len(p.svc.Trashes()) > 0 {
		t.Error("asking moved something")
	}
}

// TestAskKeepsAnswers: what a tool said shows again without another question, for its tool and its entry, until the app quits; a failure is not kept.
func TestAskKeepsAnswers(t *testing.T) {
	var err error
	asker := &spacefake.Asker{OnAsk: func(tool string, _ askai.Question) (askai.Answer, error) {
		return askai.Answer{What: "来自 " + tool, Verdict: askai.VerdictUnknown}, err
	}}
	p := startAsking(t, asker)
	iso := " " + spacefake.ISO.Path + " zh-Hans"
	p.WaitFor(askButton("big.iso"), wait)
	p.Press(askButton("big.iso"))
	p.Press("id:ask-send")
	p.WaitFor("text:来自 claude", wait)
	p.Press("id:ask-tool-codex")
	p.WaitFor("id:ask-send", wait)
	err = askai.ErrNoAnswer
	p.Press("id:ask-send")
	p.WaitFor("id:ask-error", wait)
	p.Press("id:ask-tool-claude")
	p.WaitFor("text:来自 claude", wait)
	if p.Exists("id:ask-error") || p.Exists("id:ask-send") {
		t.Error("the answer kept does not stand alone")
	}
	p.Press("id:ask-tool-codex")
	p.WaitFor("id:ask-send", wait)
	err = nil
	p.Press("id:ask-send")
	p.WaitFor("text:来自 codex", wait)
	p.Press("id:ask-close")
	p.WaitForGone("id:ask-dialog", wait)
	p.Press(askButton("data.bin"))
	p.WaitFor("id:ask-send", wait)
	p.Press("id:ask-close")
	p.WaitForGone("id:ask-dialog", wait)
	p.Press(askButton("big.iso"))
	p.WaitFor("text:来自 codex", wait)
	p.asked(t, asker, "claude"+iso, "codex"+iso, "codex"+iso)
}

// TestAskThenTrash: after an answer the entry can be moved to the Trash by the page's own rules, and nothing of the dialog does it by itself.
func TestAskThenTrash(t *testing.T) {
	asker := &spacefake.Asker{OnAsk: func(string, askai.Question) (askai.Answer, error) {
		return askai.Answer{What: "一张系统盘。", Verdict: askai.VerdictRebuilt}, nil
	}}
	p := startAsking(t, asker)
	p.WaitFor(askButton("big.iso"), wait)
	p.Press(askButton("big.iso"))
	p.WaitFor("id:ask-send", wait)
	if p.Exists("id:ask-trash") {
		t.Error("the entry can be moved from the dialog before an answer")
	}
	p.Press("id:ask-reveal")
	p.WaitUntil(wait, func() bool { return slices.Equal(p.files.Reveals(), []string{spacefake.ISO.Path}) })
	p.Press("id:ask-send")
	p.WaitFor("id:ask-trash", wait)
	p.Press("id:ask-trash")
	p.WaitForGone("id:ask-dialog", wait)
	// Without an undo from Spruce every move asks first.
	p.WaitFor("id:confirm-ok", wait)
	if len(p.svc.Trashes()) > 0 {
		t.Error("the dialog moved the entry by itself")
	}
}

// TestAskAboutTheOpenFolder: the path asks about the folder open, which the dialog does not offer to move, and the scanned location has no such button.
func TestAskAboutTheOpenFolder(t *testing.T) {
	asker := &spacefake.Asker{OnAsk: func(string, askai.Question) (askai.Answer, error) {
		return askai.Answer{What: "一个文件夹。", Verdict: askai.VerdictUnknown}, nil
	}}
	p := startAsking(t, asker)
	p.Press("id:tab-map")
	p.WaitFor("id:space-path", wait)
	p.Settle()
	if p.Exists("id:ask-open-folder") {
		t.Error("the scanned location can be asked about")
	}
	p.Press(`id:space-list >> role:button "` + spacefake.Projects.Name + `"`)
	p.WaitFor("id:ask-open-folder", wait)
	p.Press("id:ask-open-folder")
	p.WaitFor("id:ask-send", wait)
	p.Press("id:ask-send")
	p.WaitFor("id:ask-answer", wait)
	p.asked(t, asker, "claude "+spacefake.Projects.Path+" zh-Hans")
	if p.Exists("id:ask-trash") {
		t.Error("the open folder can be moved from the dialog")
	}
}

// TestAskFromTheMenu: 操作 > 这是什么？ asks about the row chosen, one that cannot be moved included.
func TestAskFromTheMenu(t *testing.T) {
	asker := &spacefake.Asker{}
	p := startAsking(t, asker)
	p.WaitFor(askButton("big.iso"), wait)
	if p.nav.Commands().Can(nav.CommandAsk) {
		t.Error("the command can run without a row chosen")
	}
	p.Press(largeList + ` >> text:"big.iso"`)
	p.WaitUntil(wait, func() bool { return p.nav.Commands().Can(nav.CommandAsk) })
	p.Post(func() { p.nav.Commands().Ask() })
	p.WaitFor("id:ask-send", wait)
	if p.nav.Commands().Can(nav.CommandAsk) {
		t.Error("the command can run under the dialog")
	}
}

// TestAskStops: closing the dialog ends the question, and its answer does not show over the next entry.
func TestAskStops(t *testing.T) {
	asker := &spacefake.Asker{}
	p := startAsking(t, asker)
	p.WaitFor(askButton("big.iso"), wait)
	p.Press(askButton("big.iso"))
	p.WaitFor("id:ask-send", wait)
	p.Press("id:ask-send")
	p.asked(t, asker, "claude "+spacefake.ISO.Path+" zh-Hans")
	p.Press("id:ask-close")
	p.WaitUntil(wait, func() bool { _, stopped := asker.Asked(); return stopped == 1 })
	p.WaitForGone("id:ask-dialog", wait)
	p.Press(askButton("data.bin"))
	p.WaitFor("id:ask-send", wait)
	p.Settle()
	if p.Exists("id:ask-answer") || p.Exists("id:ask-error") || p.Find("id:ask-send").Props.Busy {
		t.Error("the stopped question left something behind")
	}
}

// TestAskFails: the dialog says what to do, and the question can be sent again.
func TestAskFails(t *testing.T) {
	err := askai.ErrTimeout
	asker := &spacefake.Asker{OnAsk: func(string, askai.Question) (askai.Answer, error) { return askai.Answer{}, err }}
	p := startAsking(t, asker)
	p.WaitFor(askButton("big.iso"), wait)
	p.Press(askButton("big.iso"))
	p.WaitFor("id:ask-send", wait)
	p.Press("id:ask-send")
	p.WaitFor("text:/^Claude 没有及时回答/", wait)
	if n := len(p.Announced); n != 2 || !strings.HasPrefix(p.Announced[1], "Claude 没有及时回答") {
		t.Errorf("announced %q", p.Announced)
	}
	for _, c := range []struct {
		err  error
		says string
	}{{askai.ErrNoAnswer, "在终端里运行「claude」"}, {askai.ErrOutdated, "这个版本的 Claude 太旧"}, {askai.ErrNotInstalled, "已经不在这台电脑上"}, {errors.New("disk"), "磁盘是否已满"}} {
		err = c.err
		p.Press("id:ask-send")
		p.WaitFor("text:/"+c.says+"/", wait)
	}
}

// TestAskNeedsATool: without a tool there is nothing to ask, so nothing offers it.
func TestAskNeedsATool(t *testing.T) {
	p := startAsking(t, &spacefake.Asker{Installed: []askai.Tool{}})
	if p.Exists(askButton("big.iso")) {
		t.Error("the button shows without a tool")
	}
}

// TestAskKeepsTheFocus: on Windows, where Return presses the button with the focus, a failure leaves the question to be sent again and an answer leaves the dialog to be closed.
func TestAskKeepsTheFocus(t *testing.T) {
	err := askai.ErrTimeout
	asker := &spacefake.Asker{OnAsk: func(string, askai.Question) (askai.Answer, error) {
		return askai.Answer{What: "一张系统盘。", Verdict: askai.VerdictUnknown}, err
	}}
	p := startAsking(t, asker, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Locale: "zh-Hans"}))
	focused := func(id string) {
		t.Helper()
		p.WaitUntil(wait, func() bool { return p.Exists(id) && p.Find(id).Focused })
	}
	p.WaitFor(askButton("big.iso"), wait)
	p.Press(askButton("big.iso"))
	focused("id:ask-send")
	p.Press("id:ask-send")
	p.WaitFor("id:ask-error", wait)
	focused("id:ask-send")
	err = nil
	p.Press("id:ask-send")
	p.WaitFor("id:ask-answer", wait)
	focused("id:ask-close")
	p.Press("id:ask-close")
	p.WaitForGone("id:ask-dialog", wait)
	p.Press(askButton("big.iso"))
	p.WaitFor("id:ask-answer", wait)
	focused("id:ask-close")
}

// TestAskLongOwner: a long name of a program wraps in the answer.
func TestAskLongOwner(t *testing.T) {
	asker := &spacefake.Asker{OnAsk: func(string, askai.Question) (askai.Answer, error) {
		return askai.Answer{Owner: strings.Repeat("Visual Studio Code ", 6), What: "一张系统盘。", Verdict: askai.VerdictUnknown}, nil
	}}
	p := startAsking(t, asker)
	p.WaitFor(askButton("big.iso"), wait)
	p.Press(askButton("big.iso"))
	p.WaitFor("id:ask-send", wait)
	p.Press("id:ask-send")
	p.WaitFor("id:ask-answer", wait)
	p.Settle()
	if got, room := p.Find("id:ask-answer >> text:/^Visual/").Frame.Size.Width, p.Find("id:ask-answer").Frame.Size.Width; got > room {
		t.Errorf("the name is %v wide with room for %v", got, room)
	}
}

// TestAskRevealFails: the dialog says why its entry could not be shown, once, and the page does not say it after it.
func TestAskRevealFails(t *testing.T) {
	p := startAsking(t, &spacefake.Asker{})
	p.files.Err = errors.New("gone")
	p.WaitFor(askButton("big.iso"), wait)
	p.Press(askButton("big.iso"))
	p.WaitFor("id:ask-reveal", wait)
	p.Press("id:ask-reveal")
	p.WaitFor("id:ask-reveal-error", wait)
	p.Settle()
	if len(p.Announced) != 1 || p.Exists("id:space-reveal-error") {
		t.Errorf("announced %q, on the page too: %v", p.Announced, p.Exists("id:space-reveal-error"))
	}
	p.Press("id:ask-close")
	p.WaitForGone("id:ask-dialog", wait)
	p.Settle()
	if len(p.Announced) != 1 || p.Exists("id:space-reveal-error") {
		t.Errorf("after the dialog announced %q, on the page: %v", p.Announced, p.Exists("id:space-reveal-error"))
	}
}
