package overview

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/overview/locales"
)

// sources is what the first check looks at, under the conclusion that sums it up: one row per source with its own bar and state.
func sources(p *page) core.Node {
	rows := make([]core.Node, len(Sources))
	for i, id := range Sources {
		rows[i] = sourceRow{ID: id, Index: i, Row: func() SourceRow { return SourceRows(p.progress())[i] }}
	}
	return core.View{Role: core.RoleGroup, Label: p.msgs().ProgressLabel(), TestID: "sources", Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{
		kit.Card{Clip: true, Children: rows}}}
}

// sourceRow is one source while the check runs (.smart-scan-row): its tile and name over its bar, and its state on the right.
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
			return core.Func(func(*core.Scope) core.Node { return kit.SweepBar{Height: 4, TestID: "sweep-" + id} })
		}
		return core.Func(func(*core.Scope) core.Node {
			return kit.Meter{Value: func() float64 { return r.Row().Fraction }, Height: 4, Label: locales.In(lang).SourceProgress(title), TestID: "bar-" + id,
				Active: func() bool { return r.Row().Status == RowStatus(cleanup.SourceScanning) }}
		})
	})
	pal := kit.PaletteOf(cx)
	status := core.Text{TestID: "row-status-" + id, ContentFunc: func() string { return RowStatusText(lang, r.Row()) }, StyleFunc: func() core.Style {
		c := pal.TextSecondary
		if r.Row().Status == RowStatus(cleanup.SourceFailed) {
			c = pal.Warning
		}
		return core.Style{FlexGrow: 0, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(250), TextAlign: core.TextAlignRight, FontFamily: kit.FontSans(),
			FontSize: kit.FontBody, LineHeightMultiple: 1.4, Color: c, FontVariant: core.FontTabularNums}
	}}
	st := listRow(pal, r.Index == 0)
	st.Padding = core.Symmetric(14, 18)
	return core.View{TestID: "row-" + id, Style: st, Children: []core.Node{
		kit.IconTile{Tone: meta.Tone, Size: 36, GlyphSize: 18, Glyph: meta.Glyph, Radius: kit.RadiusCardIcon},
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 8}, Children: []core.Node{
			kit.Text(title, kit.FontBody, kit.Semibold, pal.Text), bar,
		}},
		status,
	}}
}
