package settings_test

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/settings/settingsfake"
	"spruce/apps/spruce/internal/ui/store/storefake"
)

// speak changes the language of the app, as the shell does once 语言 is stored.
func (p *page) speak(lang string) {
	p.t.Helper()
	p.Post(func() { p.root.SetLocale(lang) })
	p.Settle()
}

// A change of language writes the page again at once and keeps what the user is in the middle of: a number that is not saved, and why a save failed.
func TestTheLanguageChangesInPlace(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.Stored.General.LowDiskAlert = true
	p := start(t, options{svc: svc})
	svc.SetUpdateErr(&app.Error{Msg: msg.New("app.unknownMessage", nil)})
	p.Press("role:switch 登录时启动 Spruce")
	if got := p.WaitFor("id:launch-at-login-error", wait).Text; got != "没有更多信息" {
		t.Errorf("error %q", got)
	}
	p.Clear("id:low-disk-threshold-field")
	p.Type("id:low-disk-threshold-field", "9999")

	p.speak("en")
	p.Find("role:tab General")
	p.Find("role:tab \"Menu bar\"")
	p.Find("role:switch \"Open Spruce at login\"")
	p.Find("id:appearance >> role:button Light")
	p.Find("id:reset >> text:Restore defaults…")
	if got := p.text("launch-at-login-error"); got != "No details available" {
		t.Errorf("error %q in English", got)
	}
	if got := p.field("low-disk-threshold"); got != "9999" {
		t.Errorf("the number typed is %q after the change", got)
	}
	if got := p.text("low-disk-threshold-error"); got != "Enter a whole number from 1 to 500" {
		t.Errorf("range %q", got)
	}
	if got := p.Find("id:section-background").Props.Label; got != "Background checks" {
		t.Errorf("the group is %q", got)
	}

	p.speak("zh-Hans")
	p.Find("role:switch 登录时启动 Spruce")
	if got := p.text("launch-at-login-error"); got != "没有更多信息" {
		t.Errorf("error %q back in Chinese", got)
	}
}

// Every tab speaks English, down to what assistive technology reads. The names of other pages, which package nav writes, and of the languages are not this page's.
func TestEveryTabInEnglish(t *testing.T) {
	theirs := map[string]bool{"简体中文": true, "繁體中文": true, "日本語": true, "한국어": true, nav.DevJunk.TitleIn("en"): true, nav.Installers.TitleIn("en"): true, nav.Space.TitleIn("en"): true}
	for _, goos := range []string{"darwin", "windows"} {
		p := start(t, options{goos: goos, updater: selfManaged, logs: dataDir + "/logs", diagnostics: &exporter{}})
		p.speak("en")
		for _, tab := range []string{"general", "tray", "auto", "cleanup", "health", "history", "about"} {
			p.tab(tab)
			var check func(v *nsgotest.View)
			check = func(v *nsgotest.View) {
				for _, s := range []string{v.Text, v.Props.Label} {
					if !theirs[s] && strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
						t.Errorf("%s %s: %q", goos, tab, s)
					}
				}
				for _, c := range v.Children {
					check(c)
				}
			}
			check(p.Find("id:page-toolbar >> role:tablist"))
			check(p.Find("id:settings-tab-" + tab))
		}
	}
}

// The questions name in English what they delete, and a run counts as one.
func TestQuestionsInEnglish(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Runs = []history.Run{{ID: "a", Kind: history.KindSmartScan, StartedAt: wallClock.Add(-40 * 24 * time.Hour)}}
	svc := settingsfake.New(dataDir)
	p := start(t, options{fakes: fakes, svc: svc, diagnostics: &exporter{err: errors.New("disk full")}})
	p.speak("en")

	p.tab("history")
	p.Clear("id:retention-days-field")
	p.Type("id:retention-days-field", "30")
	p.Submit("id:retention-days-field")
	p.WaitFor("id:retention-dialog >> text:Keep fewer days of history?", wait)
	if got := p.text("retention-message"); !strings.HasPrefix(got, "Only the last 30 days will be kept. 1 older history record will be deleted immediately and can't be recovered.") {
		t.Errorf("message %q", got)
	}
	p.Find("id:retention-dialog >> role:button \"Delete records\"")
	p.Press("id:retention-dialog >> id:confirm-cancel")
	p.WaitForGone("id:retention-dialog", wait)

	p.tab("general")
	p.Press("id:reset")
	p.WaitFor("id:reset-dialog >> text:Restore default settings?", wait)
	p.Find("id:reset-dialog >> text:The history isn't affected.")
	p.Press("id:confirm-cancel")
	p.WaitForGone("id:reset-dialog", wait)

	p.tab("about")
	p.Press("id:export-diagnostics")
	p.WaitFor("id:diagnostics-dialog >> text:isn't uploaded", wait)
	p.Press("id:confirm-ok")
	if got := p.WaitFor("id:diagnostics-error", wait).Text; got != "Couldn’t save the diagnostics: disk full" {
		t.Errorf("error %q", got)
	}
}

// At the smallest window, 960 by 680 beside the sidebar, no text of a language half as long again leaves the page: the tabs and the wide choices go on in another line.
func TestLongerTextsFitTheSmallestWindow(t *testing.T) {
	const width, height, margin = 960 - kit.SidebarWidth, 680, kit.PageMargin
	for _, goos := range []string{"darwin", "windows"} {
		p := start(t, options{goos: goos, updater: selfManaged, logs: dataDir + "/logs", diagnostics: &exporter{}})
		p.Resize(width, height)
		p.speak("en-XA")
		for _, tab := range []string{"general", "tray", "auto", "cleanup", "health", "history", "about"} {
			p.tab(tab)
			var check func(n *nsgotest.LayoutNode, inPage bool)
			check = func(n *nsgotest.LayoutNode, inPage bool) {
				if inPage && (n.Frame.Origin.X < margin || n.Frame.Origin.X+n.Frame.Size.Width > width-margin+0.5) {
					t.Errorf("%s %s: %q (%s) spans %v", goos, tab, n.View.Text, n.View.Props.TestID, n.Frame)
				}
				if inPage && n.View.Text != "" && n.Frame.Size.Height > n.Frame.Size.Width {
					t.Errorf("%s %s: %q is squeezed to %v", goos, tab, n.View.Text, n.Frame)
				}
				for _, c := range n.Children {
					check(c, inPage || n.View.Props.TestID == "settings-page")
				}
			}
			check(p.LayoutTree(), false)
		}
		p.tab("general")
		p.Press("id:reset")
		card := p.WaitFor("id:reset-dialog", wait).Bounds()
		for _, id := range []string{"confirm-cancel", "confirm-ok"} {
			if b := p.Find("id:" + id).Bounds(); b.Origin.X < card.Origin.X || b.Origin.X+b.Size.Width > card.Origin.X+card.Size.Width {
				t.Errorf("%s: %s spans %v outside the dialog's %v", goos, id, b, card)
			}
		}
	}
}

// A language that cannot be stored says why under its row, although the page has spoken the other one meanwhile.
func TestALanguageThatIsNotStoredSaysWhy(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.UpdateErr = &app.Error{Msg: msg.New("app.unknownMessage", nil)}
	release := make(chan struct{})
	svc.Wait = func(enginesettings.AppSettings) { <-release }
	p := start(t, options{svc: svc})
	p.Post(func() {
		p.root.Effect(func() {
			lang := p.stores.Settings.Value().General.Language
			if lang == "" {
				lang = "zh-Hans"
			}
			p.root.SetLocale(lang)
		})
	})
	p.Settle()
	p.Press("id:language-en")
	p.Find("id:language >> text:Language")
	close(release)
	if got := p.WaitFor("id:language-error", wait).Text; got != "没有更多信息" {
		t.Errorf("error %q", got)
	}
	p.Find("id:language >> text:语言")
}
