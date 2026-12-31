package overview

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/cleanflow"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/overview/locales"
)

// The conclusion's frame is the same in every state, but for the second line a long text takes in a narrow window, so what is under it stays where it is when a check or a clean starts or ends: heroHeight holds the label, the figure, one line and the action slot, and heroColumn and heroShare cap all of them beside the mountains, whose haze reaches to heroClear percent of the width.
const (
	heroHeight core.Points = 222
	heroColumn core.Points = 420
	heroShare              = 48
	heroClear              = 46
	slotHeight core.Points = 46
)

// Storage card padding, the same for its two halves so their texts start at one edge.
const storageInset core.Points = 26

// heroKind is what the conclusion shows.
type heroKind uint8

const (
	// heroNone is before the controller has answered.
	heroNone heroKind = iota
	// heroFigure is a size: what the first check has found so far, then what the cards would free.
	heroFigure
	heroEmpty
	heroFailed
	heroStopped
)

// storageCard is the page's conclusion over the mountains and, under it, the disk and the Trash. It is there in every state.
func storageCard(cx *core.Scope, p *page, mode func() view, hasCards func() bool) core.Node {
	kind := core.NewMemo(cx, func() heroKind {
		switch mode() {
		case viewLoading:
			return heroNone
		case viewFailed:
			return heroFailed
		case viewStopped:
			return heroStopped
		case viewResult:
			if !hasCards() {
				return heroEmpty
			}
		}
		return heroFigure
	})
	conclusion := core.Dynamic(func(*core.Scope) core.Node {
		k := kind.Get()
		return core.Func(func(cx *core.Scope) core.Node {
			switch k {
			case heroNone:
				return core.Group{}
			case heroFigure:
				return kit.Appear{Entrance: kit.EnterRise, Style: core.Style{Gap: 5, AlignItems: core.AlignStretch}, Children: []core.Node{figure(cx, p)}}
			}
			return kit.Appear{Entrance: kit.EnterRise, Style: core.Style{Gap: 8, AlignItems: core.AlignStart, AutoMargin: core.SideTop | core.SideBottom}, Children: message(p, k)}
		})
	})
	head := core.View{Role: core.RoleRegion, Label: p.msgs().ResultLabel(), TestID: "conclusion",
		Busy:  p.checking,
		Style: core.Style{FlexShrink: core.NoShrink, MinHeight: core.Pt(heroHeight), Padding: core.Symmetric(22, storageInset), Position: core.Relative, Overflow: core.Hidden},
		Children: []core.Node{
			kit.LandscapeBeside(kit.PaletteOf(cx), heroClear),
			core.View{TestID: "conclusion-column", Style: core.Style{Width: core.Pct(heroShare), MaxWidth: core.Pt(heroColumn), FlexGrow: 1}, Children: []core.Node{conclusion}},
		}}
	disk := func() bool { return p.state().Disk != nil }
	trash := newTrash(cx, p)
	return kit.Card{Clip: true, TestID: "storage-summary", Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{head,
		core.Show{When: func() bool { return disk() || trash.shown.Get() }, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Gap: 10, Padding: core.Symmetric(15, storageInset)}, Children: []core.Node{
				core.Show{When: disk, Then: func(cx *core.Scope) core.Node { return diskRow(cx, p) }},
				trash.row(cx, p),
			}}
		}}}}
}

// message is the conclusion without a figure: a result with nothing to clean, or no result, with the one button that checks.
func message(p *page, k heroKind) []core.Node {
	pal, m := kit.PaletteOf(p.cx), p.msgs()
	title := func(s string) core.Node { return kit.Text(s, kit.FontTitle, kit.Bold, pal.Text) }
	check := func(text, testID string) core.Node {
		return core.View{Style: core.Style{Margin: core.Edges{Top: 8}}, Children: []core.Node{
			kit.Button{Text: text, Variant: kit.ButtonLight, TestID: testID, Ref: p.checkRef, OnPress: p.checkFromCard, Disabled: p.cleaning}}}
	}
	switch k {
	case heroFailed:
		return []core.Node{title(m.CheckFailedTitle()), kit.ErrorLine{TestID: "check-error", Text: func() string {
			if why := p.refusal(); why != "" {
				return why
			}
			return engmsg.Render(p.lang(), p.state().Error)
		}}, check(m.Retry(), "check-retry")}
	case heroStopped:
		return []core.Node{title(m.StoppedTitle()), bodyText(m.StoppedText, pal.TextMuted, "stopped-text"),
			kit.ErrorLine{TestID: "check-error", Text: p.refusal}, check(m.Start(), "check-start")}
	}
	return []core.Node{
		core.View{TestID: "overview-empty", Style: core.Style{Gap: 8}, Children: []core.Node{
			kit.IconTile{Tone: kit.ToneGreen, Size: 36, GlyphSize: 18, Glyph: "check", Radius: kit.RadiusCardIcon},
			core.View{Style: core.Style{Margin: core.Edges{Top: 4}}, Children: []core.Node{title(m.EmptyTitle())}},
			core.Show{When: func() bool {
				return p.trouble() == "" && p.stores.Settings.Loaded() && p.stores.Settings.Value().Background.Enabled
			}, Then: func(*core.Scope) core.Node { return bodyText(m.EmptyText, pal.TextMuted, "") }},
		}},
		troubleLine(p),
		core.Show{When: p.outdated, Then: func(*core.Scope) core.Node { return check(m.Recheck(), "hero-recheck") }},
	}
}

// trouble is why the last check brought no newer result, or was refused, "" when neither is so.
func (p *page) trouble() string {
	if why := p.refusal(); why != "" {
		return why
	}
	if e := p.state().Error; !e.IsZero() && !p.checking() {
		return p.msgs().CheckFailed(engmsg.Render(p.lang(), e))
	}
	return ""
}

func troubleLine(p *page) core.Node { return kit.ErrorLine{Text: p.trouble, TestID: "check-error"} }

// outdated reports whether the result may not be acted on and nothing that would change that runs.
func (p *page) outdated() bool {
	return p.result() != nil && !p.actionable() && !p.checking() && !p.cleaning()
}

// figure is the conclusion with a size: a label, the size, one line about it and the action slot.
func figure(cx *core.Scope, p *page) core.Node {
	pal := kit.PaletteOf(cx)
	all := core.NewMemoFunc(cx, func() CleanAll { return AllOf(p.recs(), p.choice.Choice.Get(), p.scan()) }, nil)
	first := func() bool { return p.result() == nil }
	low := func() bool { d := p.state().Disk; return d != nil && d.Low }
	auto := func() *app.AutoRun {
		a := p.state().LastAuto
		if first() || !p.canUndo() || a == nil || a.Trashed <= 0 || p.now.Get().Sub(a.At) > autoRecent || a.At.Equal(p.autoSeen.Get()) {
			return nil
		}
		// Told now, so not again by a page opened later.
		seenAuto.Store(p.ov, a.At)
		return a
	}
	sub := bodyText(func() string {
		if first() {
			return p.msgs().ReadOnly()
		}
		return ConclusionSub(p.lang(), p.recs(), all.Get().Commands, p.now.Get())
	}, pal.TextMuted, "conclusion-sub")
	// A long one takes a second line rather than running over the mountains.
	sub.Style.MinWidth, sub.Style.FlexShrink = core.Pt(0), core.Shrink(1)
	line := core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter}, Children: []core.Node{
		sub,
		core.Show{When: func() bool { return auto() != nil }, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter}, Children: []core.Node{
				bodyText(func() string {
					if a := auto(); a != nil {
						return AutoJustRanText(p.lang(), a.Trashed)
					}
					return ""
				}, pal.TextMuted, ""),
				kit.Link{Text: p.text(locales.Messages.View), TestID: "auto-just-ran", OnPress: func() {
					if a := auto(); a != nil {
						p.autoSeen.Set(a.At)
					}
					p.nav.GoHistory(history.KindAuto, "")
				}},
			}}
		}},
	}}
	return core.Group{
		core.Text{ContentFunc: func() string {
			if first() {
				return p.msgs().FoundSoFar()
			}
			return ConclusionLabel(p.lang(), low())
		}, TestID: "conclusion-label", Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontCardTitle, Color: pal.TextSecondary}},
		gradientFigure(pal, func() string {
			if r := p.result(); r != nil {
				return format.Bytes(r.Headline)
			}
			return format.Bytes(FoundSoFar(p.progress()))
		}, "conclusion-value"),
		// Why there is no newer result takes the line's place: what the cards hold is right below.
		core.Show{When: func() bool { return p.trouble() == "" }, Then: func(*core.Scope) core.Node { return line }},
		troubleLine(p),
		actionSlot(cx, p, all),
	}
}

// slot is what the conclusion's action slot holds.
type slot uint8

const (
	slotNone slot = iota
	slotChecking
	slotCleaning
	slotRecheck
	slotClean
)

// actionSlot is the one place of the page's main action, under the figure, as tall whatever is in it: the first check's progress, 清理 {size}… while it does more than one card's button (off while a check may still change the result), 重新检查 once the result may no longer be acted on, or the progress of a clean of every card with 停止. The clean asks once with the plan, then takes every card's checked items but a command's (AllOf).
func actionSlot(cx *core.Scope, p *page, all *core.Memo[CleanAll]) core.Node {
	bytes := core.NewMemo(cx, func() int64 { a := all.Get(); return cleanflow.SelectedTotals(a.Categories, a.Sel).Bytes })
	action := core.NewMemo(cx, func() advice.Action {
		a := all.Get()
		return advice.ActionOf(p.scan(), cleanflow.Refs(a.Categories, a.Sel))
	})
	state := core.NewMemo(cx, func() slot {
		o, running := p.ov.Running()
		switch {
		case p.result() == nil:
			return slotChecking
		case running && o.All:
			return slotCleaning
		case p.outdated():
			return slotRecheck
		case len(all.Get().Cards) > 1:
			return slotClean
		}
		return slotNone
	})
	why := core.NewMemo(cx, func() string {
		switch {
		case p.cleaning():
			return p.msgs().OtherCleaning()
		case !p.actionable():
			return p.msgs().Verifying()
		}
		return ""
	})
	ask := p.asker(cx)
	press := func() {
		a := all.GetUntracked()
		if len(a.Cards) == 0 {
			return
		}
		d := cleanflow.CleanPlanDialog(p.lang(), a.Categories, a.Sel)
		d.TestID = "all-confirm"
		act := action.GetUntracked()
		ask(d, func() { p.cleanAll(a, act) })
	}
	box := func(children ...core.Node) core.Node {
		return core.View{Style: core.Style{MinHeight: core.Pt(slotHeight), JustifyContent: core.JustifyCenter, AlignItems: core.AlignStretch, Margin: core.Edges{Top: 8}}, Children: children}
	}
	button := func(b kit.Button) core.Node {
		b.Variant = kit.ButtonLight
		return box(core.View{Style: core.Style{AlignItems: core.AlignStart}, Children: []core.Node{b}})
	}
	return core.Dynamic(func(*core.Scope) core.Node {
		switch state.Get() {
		case slotChecking:
			return core.Func(func(*core.Scope) core.Node { return box(checkBar(p)) })
		case slotCleaning:
			return core.Func(func(cx *core.Scope) core.Node {
				return box(cleanBar(p, kit.PaletteOf(cx), action.Get, bytes.Get))
			})
		case slotRecheck:
			return core.Func(func(*core.Scope) core.Node {
				return button(kit.Button{Text: p.msgs().Recheck(), TestID: "hero-recheck", Ref: p.checkRef, OnPress: p.checkFromCard})
			})
		case slotClean:
			reason := why.Get()
			return core.Func(func(*core.Scope) core.Node {
				return button(kit.Button{TestID: "clean-all", OnPress: press, Disabled: func() bool { return reason != "" }, Label: reason, Tooltip: reason,
					TextFunc: func() string { return p.msgs().CleanAll(format.Bytes(bytes.Get())) }})
			})
		}
		return core.Func(func(*core.Scope) core.Node { return core.Group{} })
	})
}

// checkBar is the first check's progress in the action slot.
func checkBar(p *page) core.Node {
	overall := func() float64 { v, _ := OverallFraction(p.progress()); return v }
	percent := kit.Tabular(kit.TextFunc(func() string {
		if v, ok := OverallFraction(p.progress()); ok {
			return strconv.Itoa(int(v*100+0.5)) + "%"
		}
		return ""
	}, kit.FontBody, kit.Regular, kit.PaletteOf(p.cx).TextSecondary))
	percent.TestID = "check-percent"
	percent.Style.MinWidth, percent.Style.TextAlign = core.Pt(34), core.TextAlignRight
	return core.View{TestID: "check-progress", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(80)}, Children: []core.Node{
			kit.Meter{Height: 6, Label: p.msgs().ProgressLabel(), TestID: "check-bar", Active: p.checking, Value: overall}}},
		percent,
	}}
}

// cleanBar is the progress of a clean of every card: the bar over how far it is and 停止, so all of it stays within the column.
func cleanBar(p *page, pal kit.Palette, a func() advice.Action, total func() int64) core.Node {
	text := kit.Tabular(kit.TextFunc(func() string { return CleanProgressText(p.lang(), a(), p.ov.CleanProgress(), total()) }, kit.FontBody, kit.Regular, pal.TextSecondary))
	text.TestID = "clean-all-progress-text"
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		kit.Meter{Height: 6, Label: p.msgs().CleanProgressLabel(), TestID: "clean-all-progress", Active: func() bool { return true },
			Value: func() float64 { return CleanProgressFraction(p.ov.CleanProgress(), total()) }},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 12}, Children: []core.Node{
			text, stopButton(p, "clean-all", p.ov.StopClean),
		}},
	}}
}

// statusLine is the page's subtitle: when the result was checked and that a check updates it, why a scheduled check waits, and that automatic rules are on.
func statusLine(cx *core.Scope, p *page) core.Node {
	stale := func() bool {
		r := p.result()
		return r != nil && (r.Stale || !p.state().Error.IsZero())
	}
	pal := kit.PaletteOf(cx)
	text := kit.TextFunc(func() string {
		st, r := p.state(), p.result()
		switch {
		case r != nil:
			s := CheckedAtText(p.lang(), r.CheckedAt, stale(), p.checking(), p.progress(), p.now.Get())
			if !st.Waiting.IsZero() && !p.checking() {
				s += " · " + engmsg.Render(p.lang(), st.Waiting)
			}
			return s
		case p.checking():
			return p.msgs().CheckingFirst()
		case unanswered(st) && p.ov.Connected():
			return ""
		}
		return p.msgs().NoResult()
	}, kit.FontBody, kit.Regular, pal.TextSecondary)
	text.TestID = "checked-at"
	style := text.Style
	text.StyleFunc = func() core.Style {
		st := style
		if stale() && !p.checking() {
			st.Color = pal.Warning
		}
		st.FontVariant = core.FontTabularNums
		return st
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, ColumnGap: 6, RowGap: 2}, Children: []core.Node{
		core.Show{When: p.checking, Then: func(*core.Scope) core.Node { return kit.Spinner{Size: 14, Label: p.msgs().CheckingLabel()} }},
		text,
		core.Show{When: func() bool { return p.canUndo() && AnyRuleOn(p.stores.Settings.Value().Automation) }, Then: func(*core.Scope) core.Node {
			return core.View{Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff}, Style: core.Style{Margin: core.Edges{Left: 8}}, Children: []core.Node{
				kit.Link{Text: p.text(locales.Messages.AutoOn), TestID: "auto-summary", OnPress: func() { p.nav.GoSettings(nav.SettingsAuto) }}}}
		}},
	}}
}

// diskRow is the system volume's free space over a meter whose lighter end is what the cards would free; when space runs low, the way to 空间透视 and, while the alert is off, to turn it on.
func diskRow(cx *core.Scope, p *page) core.Node {
	disk := func() app.DiskState {
		if d := p.state().Disk; d != nil {
			return *d
		}
		return app.DiskState{}
	}
	low := func() bool { return disk().Low }
	offer := func() bool {
		return low() && p.stores.Settings.Loaded() && !p.stores.Settings.Value().General.LowDiskAlert
	}
	freeable := func() int64 {
		if r := p.result(); r != nil {
			return r.Headline
		}
		return 0
	}
	pal := kit.PaletteOf(cx)
	text := core.Text{TestID: "disk-text", ContentFunc: func() string { return DiskText(p.lang(), disk()) }, StyleFunc: func() core.Style {
		c := pal.TextSecondary
		if low() {
			c = pal.Warning
		}
		return core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: c, FontVariant: core.FontTabularNums}
	}}
	return core.View{Role: core.RoleRegion, Label: p.msgs().DiskLabel(), TestID: "disk", Style: core.Style{Gap: 8, FlexShrink: core.NoShrink}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, ColumnGap: 14, RowGap: 4}, Children: []core.Node{
			text,
			core.Show{When: offer, Then: func(*core.Scope) core.Node {
				return kit.Button{Text: p.msgs().DiskAlertOn(), Variant: kit.ButtonLink, Quiet: true, TestID: "enable-alert", OnPress: func() {
					next := p.stores.Settings.Value()
					next.General.LowDiskAlert = true
					p.stores.Settings.Save(next, nil)
					p.askToNotify(lowDiskOffer)
				}}
			}},
			core.Show{When: low, Then: func(*core.Scope) core.Node {
				return core.View{Style: core.Style{Margin: core.Edges{Right: -4}}, Children: []core.Node{
					kit.Link{Text: p.text(locales.Messages.DiskLowLink), OnPress: func() { p.nav.GoSpaceView(nav.SpaceDisk) }, TestID: "space-link"}}}
			}},
		}},
		kit.Meter{Value: func() float64 { return UsedFraction(disk()) }, Height: 6, Label: p.msgs().DiskUsedLabel(), TestID: "disk-meter",
			Part: func() float64 { return PartOf(disk(), freeable()) },
			Says: func() string { return DiskMeterText(p.lang(), disk(), freeable()) },
			Level: func() kit.Level {
				if low() {
					return kit.LevelCritical
				}
				return kit.LevelNormal
			}},
		p.mutedLine(lowDiskOffer, p.msgs().DiskAlertMuted()),
	}}
}
