package uninstall

import (
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/uninstall/locales"
)

// text is a run of the app's font at size and weight in color.
func text(s string, size core.Points, weight core.FontWeight, color core.Color) core.Node {
	return kit.Text(s, size, weight, color)
}

// note is a paragraph of the detail card in the muted color, or the warning color.
func note(pal kit.Palette, content func() string, warning bool) core.Node {
	color := pal.TextMuted
	if warning {
		color = pal.Warning
	}
	return core.Text{ContentFunc: content, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: color}}
}

// banner is the amber box of a running app or a failed lookup, with its button.
func banner(pal kit.Palette, message func() string, button core.Node, testID string) core.Node {
	return core.View{Role: core.RoleAlert, TestID: testID,
		Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 12, Padding: core.Symmetric(12, 16), CornerRadius: 16,
			Background: pal.SurfaceBanner, BorderWidth: 1, BorderColor: pal.BorderBanner},
		Children: []core.Node{
			core.Text{ContentFunc: message, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(160), FontFamily: kit.FontSans(), FontSize: kit.FontBody,
				LineHeightMultiple: 1.5, Color: pal.Warning}},
			button,
		}}
}

// detail is the right column: the picked app's facts and, on macOS, the files it would take along, with their checkboxes; a prompt to pick one while none is.
func detail(cx *core.Scope, lang string, s *State) core.Node {
	picked := core.NewMemo(cx, func() string {
		if a, ok := s.App(); ok {
			return a.ID
		}
		return ""
	})
	return kit.Card{Clip: true, TestID: "detail", Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			if picked.Get() == "" {
				return core.Func(func(*core.Scope) core.Node {
					return kit.EmptyState{Compact: true, Title: locales.In(lang).PickApp(), Tone: kit.ToneBlue, Glyph: "app", TestID: "detail-empty"}
				})
			}
			// Each app picked fades in.
			return core.Func(func(cx *core.Scope) core.Node {
				return kit.Appear{Entrance: kit.EnterFade, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)},
					Children: []core.Node{appDetail(cx, lang, s)}}
			})
		}),
	}}
}

// appDetail is the picked app's part of the detail card.
func appDetail(cx *core.Scope, lang string, s *State) core.Node {
	pal := kit.PaletteOf(cx)
	windows := s.Windows()
	t := locales.In(lang)
	current := func() app.UninstallApp { a, _ := s.App(); return a }
	name := current().Name
	sub := func() string {
		a := current()
		var parts []string
		if a.Version != "" {
			parts = append(parts, t.Version(a.Version))
		}
		identity := a.BundleID
		if windows {
			identity = a.Publisher
		}
		if identity != "" {
			parts = append(parts, identity)
		}
		return strings.Join(parts, " · ")
	}
	head := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14}, Children: []core.Node{
		appIcon(cx, func() string { return s.DetailsOf(current().ID).Icon }, 56),
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
			core.Text{ContentFunc: func() string { return current().Name }, Role: core.RoleHeader,
				Style: core.Style{FontFamily: kit.FontSans(), FontSize: 18, FontWeight: kit.Bold, Color: pal.Text}},
			core.Text{ContentFunc: sub, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, Color: pal.TextMuted}},
		}},
		core.Show{When: func() bool { return current().AppStore }, Then: func(*core.Scope) core.Node { return badge(pal, "App Store", false) }},
		core.Show{When: s.Running, Then: func(*core.Scope) core.Node { return badge(pal, t.Running(), true) }},
	}}

	fact := func(label string, value func() string) core.Node {
		return core.View{Style: core.Style{Gap: 2}, Children: []core.Node{
			text(label, kit.FontSmall, kit.Regular, pal.TextMuted),
			kit.Tabular(core.Text{ContentFunc: value, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontCardTitle,
				FontWeight: kit.Semibold, Color: pal.Text}}),
		}}
	}
	usedLabel := t.LastUsed()
	if windows {
		usedLabel = t.InstallDate()
	}
	facts := []core.Node{
		fact(t.Size(), func() string { return SizeText(lang, s.DetailsOf(current().ID), s.Measuring.Get(), windows) }),
		fact(usedLabel, func() string {
			a := current()
			if u := UsageText(lang, a, s.DetailsOf(a.ID), windows, time.Now()); u != "" {
				return u
			}
			return t.Unknown()
		}),
		core.Show{When: func() bool { return current().Path != "" }, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{GridColumn: core.GridLines{Start: core.GridLine(1), End: core.GridLine(-1)}, Gap: 2}, Children: []core.Node{
				text(t.Location(), kit.FontSmall, kit.Regular, pal.TextMuted),
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
					core.View{Tooltip: kit.TooltipOf(pal, current().Path), Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
						core.Text{ContentFunc: func() string { return format.TruncateMiddle(current().Path, 56) }, MaxLines: 1,
							Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.TextSecondary}},
					}},
					kit.IconButton{Glyph: "reveal", Label: t.ShowItemIn(name, fileManagerName(lang, windows)), TestID: "reveal-app",
						OnPress: func() { s.Reveal(current().Path) }},
				}},
			}}
		}},
	}
	children := []core.Node{
		head,
		core.View{Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: "repeat(2, minmax(0, 1fr))", RowGap: 10, ColumnGap: 16},
			Children: facts},
		kit.ErrorLine{Text: func() string { return s.RevealErr.Get().in(lang) }, TestID: "reveal-error"},
	}
	if windows {
		children = append(children, core.View{Style: core.Style{Gap: 10}, Children: []core.Node{
			kit.SectionTitleOf(pal, t.Method()),
			note(pal, func() string {
				return t.MethodNote(current().Name, trashName(lang, windows))
			}, false),
		}})
	} else {
		children = append(children, macLeftovers(cx, lang, s, current))
	}
	return core.Scroll{TestID: "detail-scroll", Label: t.DetailsOf(name),
		Style:    core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), Gap: 16, Padding: core.All(22)},
		Children: children}
}

// planMode is what the leftovers section shows.
type planMode uint8

const (
	planLoading planMode = iota
	planFailed
	planNone
	planList
)

// macLeftovers is the files the picked app would take along (macOS): the running app's prompt, the lookup's state, the list and the notes under it.
func macLeftovers(cx *core.Scope, lang string, s *State, current func() app.UninstallApp) core.Node {
	t := locales.In(lang)
	type key struct {
		mode planMode
		err  string
	}
	mode := core.NewMemo(cx, func() key {
		p := s.Plan.Get()
		switch {
		case s.PlanLoading.Get() && p == nil:
			return key{mode: planLoading}
		case s.PlanErr.Get() != nil:
			return key{mode: planFailed, err: s.PlanErr.Get().in(lang)}
		case p != nil && len(p.Leftovers) == 0:
			return key{mode: planNone}
		case p != nil:
			return key{mode: planList}
		}
		return key{mode: planLoading}
	})
	pal := kit.PaletteOf(cx)
	state := core.Dynamic(func(cx *core.Scope) core.Node {
		k := mode.Get()
		return core.Func(func(cx *core.Scope) core.Node {
			switch k.mode {
			case planLoading:
				return core.View{Busy: func() bool { return true }, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12},
					Children: []core.Node{
						kit.ProgressRing{Size: 28, Label: t.FindingLabel()},
						core.Text{Content: t.Finding(), Style: core.Style{FlexShrink: core.Shrink(1), FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.TextSecondary}},
					}}
			case planFailed:
				return banner(pal, func() string { return k.err }, kit.Button{Text: t.Retry(), Variant: kit.ButtonGhost, OnPress: s.LoadPlan, TestID: "plan-retry"}, "plan-error")
			case planNone:
				return note(pal, t.NoLeftovers, false)
			}
			return LeftoverList{
				Lang: lang,
				Leftovers: func() []app.UninstallLeftover {
					if p := s.Plan.Get(); p != nil {
						return p.Leftovers
					}
					return nil
				},
				Checked:  s.Checked.Get,
				OnToggle: s.Toggle,
				OnSet:    s.SetChecked,
				OnReveal: s.Reveal,
				Windows:  false,
			}
		})
	})
	plan := func() app.UninstallPlan {
		if p := s.Plan.Get(); p != nil {
			return *p
		}
		return app.UninstallPlan{}
	}
	return core.View{Style: core.Style{Gap: 10}, Children: []core.Node{
		core.Show{When: s.Running, Then: func(*core.Scope) core.Node {
			return banner(pal, func() string { return t.QuitBefore(current().Name) },
				kit.Button{Text: t.Recheck(), Variant: kit.ButtonGhost, Disabled: s.PlanLoading.Get, OnPress: s.LoadPlan, TestID: "recheck-running"}, "running")
		}},
		kit.SectionTitleOf(pal, t.RelatedFiles()),
		state,
		core.Show{When: func() bool { return plan().SharedWith != "" }, Then: func(*core.Scope) core.Node {
			return note(pal, func() string {
				return t.SharedWith(current().Name, format.TruncateMiddle(plan().SharedWith, 48))
			}, true)
		}},
		core.Show{When: func() bool { return plan().Denied > 0 }, Then: func(*core.Scope) core.Node {
			return note(pal, t.Denied, false)
		}},
	}}
}
