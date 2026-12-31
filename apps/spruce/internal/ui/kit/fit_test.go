package kit_test

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/kit/kittest"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/testlang"
)

// mainArea is what the sidebar leaves of the smallest window.
const mainArea = 960 - kit.SidebarWidth

func long(s string) string { return i18n.Pseudo("en-XA", s) }

// inPseudo shows children in the main area of a 960 by 680 window in the pseudo-language.
func inPseudo(t *testing.T, children func(cx *core.Scope) []core.Node) *nsgotest.App {
	t.Helper()
	return testlang.Start(t, func(cx *core.Scope) core.Node {
		return core.View{TestID: "area", Style: core.Style{Width: core.Pt(mainArea), Height: core.Pt(680), Padding: core.Symmetric(0, 32), Gap: 18}, Children: children(cx)}
	}, nsgotest.Locale("en-XA"), nsgotest.Size(960, 680))
}

// Texts longer than the Chinese ones the components were drawn with wrap or shrink instead of being cut.
func TestLongTextsFit(t *testing.T) {
	option := func(s string) kit.Option[string] { return kit.Option[string]{Value: s, Label: long(s)} }
	tabs := []kit.Option[string]{option("General"), option("Cleaning"), option("Notifications"), option("Protected folders"), option("Automatic cleanup"), option("Privacy")}
	pick := func() string { return "General" }
	narrow := func(n core.Node) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(180), Background: core.RGB(0x202020)}, Children: []core.Node{n}}
	}
	for name, children := range map[string][]core.Node{
		"page header": {kit.PageHeader{Route: nav.Maintenance, Actions: []core.Node{
			kit.Button{Text: long("Check everything again")}, kit.Button{Text: long("Open the settings of the system")}}}},
		"tabs":      {kit.Tabs[string]{Options: tabs, Value: pick}},
		"segmented": {kit.Segmented[string]{Options: tabs, Value: pick}},
		"action bar": {kit.ActionBar{
			Start:  func() kit.Stat { return kit.Stat{Label: long("Selected in this category"), Value: long("1,234 items")} },
			End:    func() kit.Stat { return kit.Stat{Label: long("Space that will be freed"), Value: "123.4 GB"} },
			Button: kit.ActionButton{Label: long("Uninstall")}}},
		"button in a card": {narrow(kit.Button{Text: long("Move the selected items to the Trash"), Glyph: "check"})},
		"badge in a card":  {narrow(kit.Badge{Text: long("Can be undone from the history"), Glyph: "check"})},
		"empty":            {kit.EmptyState{Title: long("Nothing was found that can be cleaned on this disk"), Description: long("Check again after you have used the computer for some time.")}},
		"toast": {kit.Toast{Text: func() string {
			return long("Moved 1,234 items to the Trash and freed 12.3 GB; 3 items were skipped because they are in use")
		}, Duration: time.Hour,
			Actions: []kit.ToastAction{{Text: long("Undo")}, {Text: long("View in History")}}}},
	} {
		t.Run(name, func(t *testing.T) {
			a := inPseudo(t, func(*core.Scope) []core.Node { return children })
			a.Advance(time.Second)
			kittest.Fits(t, a, "id:area", mainArea)
		})
	}
}

// A dialog's buttons go under each other when they do not fit side by side, and its texts wrap in the card.
func TestLongDialogsFit(t *testing.T) {
	open := func() bool { return true }
	message := []string{long("The selected items are deleted at once and can't be restored."), long("Items in use are skipped.")}
	for name, dialog := range map[string]core.Node{
		"dialog": kit.Dialog{Open: open, TestID: "dialog", Title: long("Delete the selected items permanently from this computer?"), Children: []core.Node{core.Text{Content: message[0]}},
			Actions: []kit.DialogAction{{Text: long("Cancel")}, {Text: long("Open the settings")}, {Text: long("Move to the Trash"), Variant: kit.ButtonLight}}},
		"confirm": kit.ConfirmDialog{Open: open, TestID: "dialog", Title: long("Delete the selected items permanently from this computer?"), Lines: message, Danger: true,
			ConfirmLabel: long("Delete permanently now"), CancelLabel: long("Keep the selected items")},
		"done": kit.DoneDialog{Open: open, TestID: "dialog", Title: long("The cleanup of all the selected categories finished"), Big: long("123.4 GB freed"), Lines: message},
		"overlay": kit.Overlay{Open: open, TestID: "dialog", Title: long("Moving the selected items to the Trash, one after the other"), Sub: func() string { return long("This may take several minutes; you can keep using the computer.") },
			OnCancel: func() {}, CancelLabel: long("Stop after the current item")},
	} {
		t.Run(name, func(t *testing.T) {
			a := inPseudo(t, func(*core.Scope) []core.Node { return []core.Node{dialog} })
			a.Advance(time.Second)
			kittest.Fits(t, a, "id:dialog", 960)
		})
	}
}

// Every page's title and subtitle fit above the page, in the pseudo-language and in English.
func TestPageHeadersFit(t *testing.T) {
	for _, locale := range []string{"en", "en-XA"} {
		a := testlang.Start(t, func(*core.Scope) core.Node {
			var headers []core.Node
			for _, r := range append([]nav.Route{nav.SystemJunk, nav.DevJunk, nav.Installers}, nav.Pages...) {
				headers = append(headers, kit.PageHeader{Route: r})
			}
			return core.View{TestID: "area", Style: core.Style{Width: core.Pt(mainArea), Padding: core.Symmetric(0, 32)}, Children: headers}
		}, nsgotest.Locale(locale), nsgotest.Size(960, 3000))
		kittest.Fits(t, a, "id:area", mainArea)
		if locale == "en" && !a.Exists("text:Clears app caches, logs and temporary files without touching your documents or photos") {
			t.Error("System junk has no English subtitle")
		}
	}
}

// The components' own words, for a caller that gives none, are in the language shown.
func TestOwnWordsInEnglish(t *testing.T) {
	open := func() bool { return true }
	for _, c := range []struct {
		dialog core.Node
		texts  []string
	}{
		{kit.ConfirmDialog{Open: open, Title: "Question"}, []string{"Cancel", "OK"}},
		{kit.DoneDialog{Open: open, Title: "Finished"}, []string{"Done"}},
		{kit.Overlay{Open: open, Title: "Working", OnCancel: func() {}}, []string{"Stop"}},
		{kit.NoMatches{}, []string{"No matching items"}},
		{core.Func(func(cx *core.Scope) core.Node {
			return core.View{Children: []core.Node{core.Text{Content: kit.ShownText(cx, 1, 1)}, core.Text{Content: kit.ShownText(cx, 12, 1300)}}}
		}), []string{"Showing 1 of 1 item", "Showing 12 of 1,300 items"}},
	} {
		a := testlang.Start(t, func(*core.Scope) core.Node { return c.dialog }, nsgotest.Locale("en"), nsgotest.Size(960, 680))
		for _, text := range c.texts {
			if !a.Exists("text:" + text) {
				t.Errorf("%T does not say %q", c.dialog, text)
			}
		}
	}
}

// Long notes in the action bar wrap in the room that is left; the figures keep the width they have without notes.
func TestNotesLeaveTheFiguresTheirRoom(t *testing.T) {
	width := func(notes func() []string) core.Points {
		a := inPseudo(t, func(*core.Scope) []core.Node {
			return []core.Node{kit.ActionBar{
				Start:  func() kit.Stat { return kit.Stat{Label: "Selected", Value: "7 items"} },
				End:    func() kit.Stat { return kit.Stat{Label: "Selected size", Value: "13.7 GB"} },
				Notes:  notes,
				Button: kit.ActionButton{Label: "Clean up…"}}}
		})
		a.Advance(time.Second)
		return a.Find("id:action-start").Frame.Size.Width
	}
	bare := width(nil)
	if got := width(func() []string { return []string{long(strings.Repeat("12.4 GB deleted for good · ", 6))} }); got != bare {
		t.Errorf("the first figure is %v wide beside notes, %v without", got, bare)
	}
}
