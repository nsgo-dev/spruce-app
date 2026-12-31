package kit_test

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/testlang"
)

// A line of Chinese and one of Latin letters take the same height, so texts beside each other share their lines whatever language they are in.
func TestTextsShareLineBoxes(t *testing.T) {
	a := testlang.Start(t, func(*core.Scope) core.Node {
		var texts []core.Node
		for _, size := range []core.Points{kit.FontSmall, kit.FontBody, kit.FontCardTitle, kit.FontTitle} {
			for i, s := range []string{"处理器", "Energy", "CPU 能耗 87%"} {
				line := kit.Text(s, size, kit.Medium, core.RGB(0))
				line.TestID = fmt.Sprintf("line-%v-%d", size, i)
				texts = append(texts, line)
			}
		}
		return core.View{Style: core.Style{AlignItems: core.AlignStart}, Children: texts}
	})
	for _, size := range []core.Points{kit.FontSmall, kit.FontBody, kit.FontCardTitle, kit.FontTitle} {
		first := a.Find(fmt.Sprintf("id:line-%v-0", size))
		if h := float64(first.Frame.Size.Height); math.Abs(h-math.Round(h)) > 0.01 {
			t.Errorf("%v points: a line of %v points is no whole number", size, h)
		}
		for i := 1; i < 3; i++ {
			if got := a.Find(fmt.Sprintf("id:line-%v-%d", size, i)).Frame.Size.Height; got != first.Frame.Size.Height {
				t.Errorf("%v points: line %d is %v high, the first %v", size, i, got, first.Frame.Size.Height)
			}
		}
	}
}

// textColor is the color of the first text in the view selector matches.
func textColor(a *nsgotest.App, selector string) core.Color {
	v := a.Find(selector)
	for v.Text == "" && len(v.Children) > 0 {
		v = v.Children[0]
	}
	return v.TextStyle.Color
}

// Text actions are blue in every palette and the quiet ones grey, so orange is left to problems.
func TestTextActionColors(t *testing.T) {
	var p kit.Palette
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		p = kit.PaletteOf(cx)
		return core.View{Children: []core.Node{
			kit.Button{Text: "撤销", Variant: kit.ButtonLink, TestID: "link-button"},
			kit.Button{Text: "全不选", Variant: kit.ButtonLink, Quiet: true, TestID: "quiet"},
			kit.Link{Text: func() string { return "查看" }, TestID: "link"},
			kit.Link{Text: func() string { return "设置" }, Inline: true, TestID: "inline"},
		}}
	})
	for id, want := range map[string]core.Color{"link-button": p.Accent, "quiet": p.TextSecondary, "link": p.Accent, "inline": p.Accent} {
		if got := textColor(a, "id:"+id); got != want {
			t.Errorf("%s is %v, want %v", id, got, want)
		}
	}
	for _, p := range []kit.Palette{kit.DarkPalette, kit.LightPalette, kit.HighContrastDarkPalette, kit.HighContrastLightPalette} {
		if red, blue := p.Accent>>24&0xff, p.Accent>>8&0xff; red >= blue {
			t.Errorf("the accent %v is not blue", p.Accent)
		}
	}
}

func TestSegmentedChoosesAsARadioGroup(t *testing.T) {
	var value *core.Signal[string]
	var off *core.Signal[bool]
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		value, off = core.NewSignal(cx, "a"), core.NewSignal(cx, false)
		return core.View{Children: []core.Node{kit.Segmented[string]{Label: "排序", TestID: "order", Value: value.Get, OnChange: value.Set, Disabled: off.Get, Options: []kit.Option[string]{
			{Value: "a", Label: "名称", TestID: "by-name"}, {Value: "b", Label: "大小", TestID: "by-size"}, {Value: "c", Label: "时间", TestID: "by-time"}}}}}
	}, macDesktop)
	if g := a.Find("id:order"); g.Props.Role != core.RoleRadioGroup || g.Props.Label != "排序" {
		t.Errorf("the group is a %v named %q", g.Props.Role, g.Props.Label)
	}
	if o := a.Find("id:by-name"); o.Props.Role != core.RoleRadio || !o.Props.Selected {
		t.Errorf("the chosen option: %+v", o.Props)
	}
	width := a.Find("id:by-size").Frame.Size.Width
	a.Press("id:by-size")
	if value.GetUntracked() != "b" || !a.Find("id:by-size").Props.Selected || a.Find("id:by-name").Props.Selected {
		t.Errorf("chose %q", value.GetUntracked())
	}
	if got := a.Find("id:by-size").Frame.Size.Width; got != width {
		t.Errorf("the option is %v wide once chosen, %v before", got, width)
	}
	a.Focus("id:by-size")
	a.Key("right")
	if got := value.GetUntracked(); got != "c" {
		t.Errorf("→ chose %q", got)
	}
	a.Post(func() { off.Set(true) })
	a.Settle()
	if !a.Find("id:by-name").Props.Disabled {
		t.Error("the options stay enabled")
	}
}

func TestSelectShowsAndTakesAValue(t *testing.T) {
	var value *core.Signal[int]
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignal(cx, 2)
		sample := core.View{TestID: "sample", Style: core.Style{Width: core.Pt(20), Height: core.Pt(10)}}
		return core.View{Style: core.Style{Padding: core.All(20)}, Children: []core.Node{kit.Select[int]{Label: "样式", TestID: "look", Width: 220, Value: value.Get, OnChange: value.Set, Options: []kit.Option[int]{
			{Value: 1, Label: "数值", TestID: "look-1"}, {Value: 2, Label: "曲线", TestID: "look-2", Sample: sample}}}}}
	}, nsgotest.Size(600, 400), macDesktop)
	a.Find("id:look >> text:曲线")
	a.Find("id:look >> id:sample")
	a.Press("id:look")
	a.Advance(time.Second)
	a.Press("id:look-1")
	a.Advance(time.Second)
	if got := value.GetUntracked(); got != 1 {
		t.Errorf("chose %d", got)
	}
	a.Find("id:look >> text:数值")
	if a.Exists("id:look-2") {
		t.Error("the list stays open")
	}
}

// The tabs drop their glyphs before they share the row evenly, and never leave it.
func TestTabsFitTheRow(t *testing.T) {
	options := []kit.Option[int]{{Value: 1, Label: "General", Glyph: "folder", TestID: "one"}, {Value: 2, Label: "Automatic cleanup", Glyph: "folder", TestID: "two"}, {Value: 3, Label: "Notifications", Glyph: "folder", TestID: "three"}}
	show := func(width core.Points) *nsgotest.App {
		return testlang.Start(t, func(*core.Scope) core.Node {
			return core.View{TestID: "row", Style: core.Style{Width: core.Pt(width)}, Children: []core.Node{kit.Tabs[int]{Label: "tabs", Options: options, Value: func() int { return 1 }}}}
		}, nsgotest.Size(900, 200))
	}
	wide := show(800)
	needed := wide.Find("id:three").Frame.Origin.X + wide.Find("id:three").Frame.Size.Width
	if needed >= 800 {
		t.Fatalf("the tabs take %v of 800 points", needed)
	}
	bare := show(needed - 4)
	if got, whole := bare.Find("id:two").Frame.Size.Width, wide.Find("id:two").Frame.Size.Width; got >= whole {
		t.Errorf("a tab is %v wide without room for the glyphs, %v with it", got, whole)
	}
	for _, a := range []*nsgotest.App{bare, show(200)} {
		row, last := a.Find("id:row").Frame, a.Find("id:three").Frame
		if last.Origin.X+last.Size.Width > row.Origin.X+row.Size.Width+0.5 {
			t.Errorf("the last tab ends at %v in a row of %v", last.Origin.X+last.Size.Width, row.Size.Width)
		}
	}
}

func TestHeaderCollapsesTheSubtitleAndOrdersTheActions(t *testing.T) {
	var sub *core.Signal[string]
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		sub = core.NewSignal(cx, "")
		return core.View{Children: []core.Node{
			core.View{TestID: "live", Children: []core.Node{kit.PageHeader{Route: nav.Settings, Subtitle: sub.Get, Reread: kit.Reread{Text: "重新检查", TestID: "reread"}, Actions: []core.Node{kit.Button{Text: "导出", TestID: "export"}}}}},
			core.View{TestID: "none", Children: []core.Node{kit.PageHeader{Route: nav.Settings}}},
			core.View{TestID: "node", Children: []core.Node{kit.PageHeader{Route: nav.Overview, SubtitleNode: core.Text{Content: "正在检查", TestID: "status"}}}},
		}}
	}, macDesktop, nsgotest.Size(900, 400))
	low := a.Find("id:none").Frame.Size.Height
	a.Post(func() { sub.Set("3 个磁盘") })
	a.Settle()
	a.Find("id:live >> text:3 个磁盘")
	if withNode := a.Find("id:node").Frame.Size.Height; withNode <= low {
		t.Errorf("a header without a subtitle is %v high, one with it %v", low, withNode)
	}
	a.Find("id:status")
	if a.Exists("text:" + nav.Overview.TitleIn("zh-Hans") + " >> text:3") {
		t.Error("the subtitle shows twice")
	}
	reread, export := a.Find("id:reread"), a.Find("id:export")
	if reread.Frame.Origin.X <= export.Frame.Origin.X {
		t.Error("the button that reads the page again is not the last")
	}
	a.Hover("id:reread")
	a.Advance(2 * time.Second)
	if !a.Exists("text:⌘R") {
		t.Error("the button does not name its shortcut")
	}
}

func TestSearchFieldClearButtonAndEscape(t *testing.T) {
	var query *core.Signal[string]
	leaves := 0
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		query = core.NewSignal(cx, "")
		return kit.SearchField{Label: "搜索", TestID: "search", Value: query.Get, OnChange: query.Set, OnEscape: func() { leaves++ }}
	})
	if a.Exists("id:search-clear") {
		t.Error("an empty field can be cleared")
	}
	width := a.Find("id:search").Frame.Size.Width
	a.Type("id:search", "ab")
	if got := a.Find("id:search").Frame.Size.Width; got != width {
		t.Errorf("the text has %v points, %v before the button came", got, width)
	}
	a.Press("id:search-clear")
	if query.GetUntracked() != "" || a.Exists("id:search-clear") {
		t.Errorf("query %q after the button", query.GetUntracked())
	}
	a.Type("id:search", "ab")
	a.Key("Escape")
	if query.GetUntracked() != "" || leaves != 0 {
		t.Errorf("query %q, left %d times after the first Escape", query.GetUntracked(), leaves)
	}
	a.Key("Escape")
	if leaves != 1 {
		t.Errorf("left %d times after the second Escape", leaves)
	}
}

// A fixed page gives its height to its children and raises them, or its footer, above the toast.
func TestFixedPageRisesAboveTheToast(t *testing.T) {
	for _, footer := range []bool{false, true} {
		var toast *core.Signal[bool]
		a := testlang.Start(t, func(cx *core.Scope) core.Node {
			toast = core.NewSignal(cx, false)
			kit.ToastShownKey.Provide(cx, toast.Get)
			page := kit.Page{Fixed: true, TestID: "page", Header: core.Text{Content: "头部"}, Toolbar: core.Text{Content: "搜索", TestID: "tools"},
				Children: []core.Node{core.View{TestID: "body", Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}}}}
			if footer {
				page.Footer = core.Text{Content: "底部", TestID: "foot"}
			}
			return core.View{Style: core.Style{Width: core.Pt(800), Height: core.Pt(600)}, Children: []core.Node{page}}
		}, nsgotest.Size(800, 600))
		// span is where a view starts and ends in the window.
		span := func(id string) (top, bottom core.Points) {
			v := a.Find("id:" + id)
			for up := v; up != nil; up = up.Parent {
				top += up.Frame.Origin.Y
			}
			return top, top + v.Frame.Size.Height
		}
		last, bottom := "body", core.Points(600-24)
		if footer {
			last = "foot"
		}
		if _, got := span(last); got != bottom {
			t.Errorf("footer %v: the page ends at %v, want %v", footer, got, bottom)
		}
		a.Post(func() { toast.Set(true) })
		a.Settle()
		if _, got := span(last); got > 600-24-44 {
			t.Errorf("footer %v: the page ends at %v while the toast shows", footer, got)
		}
		_, tools := span("tools")
		if body, _ := span("body"); body-tools != 14 {
			t.Errorf("footer %v: %v points from the toolbar to the content", footer, body-tools)
		}
	}
}

func TestCompactEmptyStateIsSmallerThanAPageTitle(t *testing.T) {
	a := testlang.Start(t, func(*core.Scope) core.Node {
		return core.View{Children: []core.Node{kit.EmptyState{Compact: true, Title: "选择一个应用", Tone: kit.ToneBlue, Glyph: "app"}}}
	})
	if size := a.Find("text:选择一个应用").TextStyle.Font.Size; size <= 0 || size >= kit.FontTitle {
		t.Errorf("the hint is %v points", size)
	}
}
