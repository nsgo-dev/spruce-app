package overview

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/overview/locales"
)

// checkProgress is the conclusion's place while the first check runs (state A): the overall ring, what the check does, one row per source with its own bar and state, and 停止.
func checkProgress(p *page) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		pal, m := kit.PaletteOf(cx), p.msgs()
		overall := func() (float64, bool) { return OverallFraction(p.progress()) }
		percent := core.Text{ContentFunc: func() string {
			v, ok := overall()
			if !ok {
				return ""
			}
			return strconv.Itoa(int(v*100+0.5)) + "%"
		}}
		rows := make([]core.Node, len(Sources))
		for i, id := range Sources {
			rows[i] = sourceRow{ID: id, Index: i, Row: func() SourceRow { return SourceRows(p.progress())[i] }}
		}
		return core.View{Role: core.RoleRegion, Label: m.CheckingLabel(), TestID: "check-progress", Busy: func() bool { return true },
			Style: core.Style{FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, Gap: 14, Padding: core.Edges{Top: 16, Bottom: 8}, TextAlign: core.TextAlignCenter},
			Children: []core.Node{
				kit.ProgressRing{Value: overall, Size: 96, Label: m.ProgressLabel(), Children: []core.Node{percent}, TestID: "check-ring"},
				kit.Text(m.ProgressTitle(), kit.FontTitle, kit.Bold, pal.Text),
				core.Text{Content: m.ProgressText(), Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody,
					LineHeightMultiple: 1.5, Color: pal.TextMuted}},
				core.View{Role: core.RoleGroup, Label: m.ProgressLabel(), Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(620), Gap: 10, Margin: core.Edges{Top: 4}},
					Children: rows},
				kit.Button{Text: m.Stop(), Variant: kit.ButtonGhost, OnPress: p.ov.StopCheck, TestID: "check-stop"},
			}}
	})
}

// sourceRow is one source while the check runs (.smart-scan-row): its tile, name and scope over its bar, and its state on the right.
type sourceRow struct {
	ID    app.CleanerID
	Index int
	Row   func() SourceRow
}

// Render implements core.Node.
func (r sourceRow) Render(cx *core.Scope) core.Node {
	meta, lang := nav.Route(r.ID).Meta(), i18n.Language(cx)
	id, title := string(r.ID), nav.Route(r.ID).TitleIn(lang)
	known := core.NewMemo(cx, func() bool { return r.Row().Known })
	// The bar fills once the source knows how much there is; until then the band of light sweeps across it.
	bar := core.Dynamic(func(*core.Scope) core.Node {
		if !known.Get() {
			return core.Func(func(*core.Scope) core.Node { return kit.SweepBar{Height: 6, TestID: "sweep-" + id} })
		}
		return core.Func(func(*core.Scope) core.Node {
			return kit.Meter{Value: func() float64 { return r.Row().Fraction }, Height: 6, Label: locales.In(lang).SourceProgress(title), TestID: "bar-" + id,
				Active: func() bool { return r.Row().Status == RowStatus(cleanup.SourceScanning) }}
		})
	})
	pal := kit.PaletteOf(cx)
	status := core.Text{TestID: "row-status-" + id, ContentFunc: func() string { return RowStatusText(lang, r.Row()) }, StyleFunc: func() core.Style {
		c := pal.TextSecondary
		if r.Row().Status == RowStatus(cleanup.SourceFailed) {
			c = pal.Warning
		}
		return core.Style{FlexGrow: 0, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(220), TextAlign: core.TextAlignRight, FontFamily: kit.FontSans(),
			FontSize: kit.FontBody, LineHeightMultiple: 1.4, Color: c, FontVariant: core.FontTabularNums}
	}}
	return core.View{TestID: "row-" + id,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14, Padding: core.Symmetric(14, 18), CornerRadius: kit.RadiusCard,
			Background: pal.SurfaceCard, BorderWidth: 1, BorderColor: pal.BorderCard, TextAlign: core.TextAlignLeft,
			Animated: kit.Enter(cx, kit.EnterRise, kit.StaggerDelay(r.Index+1))},
		Children: []core.Node{
			kit.IconTile{Tone: meta.Tone, Size: 36, GlyphSize: 18, Glyph: meta.Glyph, Radius: kit.RadiusCardIcon},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 4}, Children: []core.Node{
				kit.Text(title, kit.FontCardTitle, kit.Semibold, pal.Text),
				kit.Text(SourceScope(lang, r.ID), kit.FontSection, kit.Regular, pal.TextSection),
				core.View{Style: core.Style{Margin: core.Edges{Top: 4}}, Children: []core.Node{bar}},
			}},
			status,
		}}
}
