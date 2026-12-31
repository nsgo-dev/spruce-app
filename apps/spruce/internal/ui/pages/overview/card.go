package overview

import (
	"context"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/cleanflow"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/overview/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// progressAfter is how long an action to the Trash runs before its card shows the progress; deleting and commands show it at once.
const progressAfter = 600 * time.Millisecond

// Card layout: the icon column and the gap after it, which the rows under the first are indented by.
const (
	iconColumn core.Points = 42
	iconGap    core.Points = 14
)

// The sizes and the buttons of the cards stand in columns of at least these widths, so they line up from card to card.
const (
	sizeColumn   core.Points = 76
	actionColumn core.Points = 134
)

// Long lists scroll inside the card past scrollItemsAfter items, scrollItemsHeight tall.
const (
	scrollItemsAfter              = 60
	scrollItemsHeight core.Points = 360
	itemRowHeight     core.Points = 48
)

// monoFont is the design's --font-mono, for a command in a confirmation.
const monoFont = "Menlo, Consolas, monospace"

// recCard is one recommendation card: what to do, why and what follows, its one button, and its items once expanded.
func recCard(cx *core.Scope, p *page, rec func() advice.Recommendation, index func() int) core.Node {
	id := core.Untracked(cx, rec).ID
	// What is checked, which cards are open and what a clean left are kept in the app's scope, so leaving 概览 loses none of them; what is checked is shared with the drill-down views.
	choice := p.choice.Choice
	pick := core.NewMemoFunc(cx, func() Pick { return CardPick(rec(), choice.Get(), p.scan()) }, nil)
	open := func() bool { return p.kept.isOpen(id) }
	showProgress := core.NewSignal(cx, false)
	ref := new(core.Ref)
	// The card's context, taken as it is made: a handler's own ends with it.
	cardCtx := cx.Context()
	// A confirmation the card opened closes when the card goes.
	ask := p.asker(cx)

	// GoOverviewCard: this card opens and the page scrolls to it.
	cx.Effect(func() {
		if p.focus.Get() != id {
			return
		}
		cx.Untrack(func() {
			p.focus.Set("")
			p.kept.setOpen(id, true)
			ref.Measure(func(_, b core.Bounds, ok bool) {
				content, ok2 := p.ref.ContentBounds()
				if ok && ok2 {
					p.ref.ScrollTo(core.Point{Y: max(0, b.Origin.Y-content.Origin.Y-12)}, !p.reduce())
				}
			})
		})
	})

	// The card's clean is the store's (store.Overview.Running), not the page's: it outlives 概览, so a page opened while it runs shows it as busy, with its progress and 停止. A 全部清理 that cleans the card shows it busy too, its progress and 停止 under the figure.
	own := func() bool { o, ok := p.ov.Running(); return ok && o.Recommendation == id }
	busy := func() bool { return own() || p.cleaningAll(id) }
	// Past progressAfter a running action shows its progress, at once when the card comes back to a clean that has run since; the timer goes with the effect when the action ends.
	showProgress.Set(core.Untracked(cx, own))
	cx.Effect(func() {
		if !own() {
			return
		}
		cx.AfterFunc(progressAfter, func() { showProgress.Set(true) })
	})

	scan := p.scan
	refs := func() []advice.ItemRef { return pick.Get().Refs(rec()) }
	action := core.NewMemo(cx, func() advice.Action {
		if a := advice.ActionOf(scan(), refs()); a != "" {
			return a
		}
		return rec().Action
	})
	bytes := core.NewMemo(cx, func() int64 { return Sum(scan(), refs()) })
	partial := func() bool { n := len(refs()); return n > 0 && n < len(rec().Items) }
	leaving := func() bool { return p.leaving(id) }
	other := core.NewMemo(cx, func() bool { return !busy() && p.cleaning() })
	canUndo := p.canUndo
	title := func() string { return engmsg.Render(p.lang(), rec().Title) }

	reveal := func(path string) {
		if p.deps.Files == nil {
			return
		}
		async.Do(cx, cardCtx, func(ctx context.Context) (struct{}, error) { return struct{}{}, p.deps.Files.Reveal(ctx, path) },
			func(_ struct{}, err error) {
				if err != nil {
					p.stores.Toasts.ShowLater(store.Toast{Text: app.ErrorText(p.lang(), err), Duration: toastShort})
				}
			})
	}

	// run cleans req, the card r's items as the user saw them when acting: a newer result that lands while a confirmation is open changes neither what nor how. The clean runs on the app's context, so leaving 概览 does not stop it, and its toast (with 撤销) and the refreshed disks are shown from the app's scope, its progress and 停止 from the store; the page's bookkeeping (the one-at-a-time lock, the held card) belongs to the page, so a card that goes while it runs cannot leave the page locked.
	run := func(a advice.Action, r advice.Recommendation, req cleanup.CleanRequest) {
		if len(req.ItemIDs) == 0 || !p.actionable() || p.cleaning() {
			return
		}
		undo := canUndo()
		stores, k := p.stores, p.kept
		p.active.Set(id)
		p.hold(r, index())
		k.setFailed(id, 0, "")
		showProgress.Set(a == advice.ActionDelete || a == advice.ActionCommand)
		p.ov.Clean(p.cx, req, app.CleanOrigin{Recommendation: r.ID}, nil,
			func(out app.OverviewOutcome, err error) {
				p.active.Set("")
				showProgress.Set(false)
				p.release(id)
			},
			func(out app.OverviewOutcome, err error) {
				// What could not be handled is kept with the card in the app's scope, also when 概览 went meanwhile.
				if err == nil {
					k.setFailed(id, len(out.Result.Failed), out.RunID)
				}
				cleaned(stores, p.lang(), a, out, err, undo)
			})
	}

	act := func() {
		r := rec()
		sel := pick.GetUntracked()
		req := CleanRequest(r, sel)
		a := action.GetUntracked()
		n, size := len(core.Untracked(cx, refs)), bytes.GetUntracked()
		if n == 0 {
			return
		}
		if !NeedsConfirm(a, canUndo()) {
			run(a, r, req)
			return
		}
		var d kit.ConfirmDialog
		switch a {
		case advice.ActionDelete:
			d = confirmDialog(DeleteConfirm(p.lang(), r, n, size))
		case advice.ActionCommand:
			command, effect := r.Command, ""
			for _, c := range cardCategories(scan(), r) {
				if c.Command != "" {
					command, effect = c.Command, engmsg.Render(p.lang(), c.Effect)
					break
				}
			}
			d = confirmDialog(CommandConfirm(p.lang(), command, effect, size))
		case advice.ActionMixed:
			d = cleanflow.CleanPlanDialog(p.lang(), cardCategories(scan(), r), sel.Sel)
		default:
			d = confirmDialog(RecycleConfirm(p.lang(), r, n, size))
		}
		d.TestID = "rec-confirm"
		ask(d, func() { run(a, r, req) })
	}

	// The button keeps saying what it does while it is off; why it is off is its name and tooltip.
	why := core.NewMemo(cx, func() string {
		switch {
		case busy():
			return ""
		case other.Get():
			return p.msgs().OtherCleaning()
		case p.actionable():
			return ""
		case p.checking():
			return p.msgs().Verifying()
		}
		return p.msgs().RecheckFirst()
	})
	actButton := core.Dynamic(func(*core.Scope) core.Node {
		reason := why.Get()
		return core.Func(func(*core.Scope) core.Node {
			return kit.Button{Variant: kit.ButtonGhost, TestID: "rec-" + id + "-act", OnPress: act, Busy: busy, FullWidth: true, Label: reason, Tooltip: reason,
				Disabled: func() bool { return reason != "" || len(refs()) == 0 || leaving() },
				TextFunc: func() string {
					if busy() {
						return BusyLabel(p.lang(), action.Get())
					}
					return cleanflow.ActionLabel(p.lang(), action.Get(), canUndo(), partial(), bytes.Get())
				}}
		})
	})
	pal := kit.PaletteOf(cx)
	auto := func() core.Node { return autoOffer(cx, p, id, rec, leaving) }

	badge := core.Dynamic(func(*core.Scope) core.Node {
		b := cleanflow.BadgeFor(p.lang(), action.Get(), canUndo())
		level := kit.LevelNormal
		if b.Warning {
			level = kit.LevelWarning
		}
		return core.Func(func(*core.Scope) core.Node {
			return kit.Badge{Text: b.Text, Glyph: b.Glyph, Level: level, TestID: "rec-" + id + "-badge"}
		})
	})
	indent := core.Edges{Left: iconColumn + iconGap}
	// The whole head opens and closes the items; the chevron stays the control the keyboard reaches.
	toggle := func() { p.kept.setOpen(id, !core.Untracked(cx, open)) }
	head := core.View{TestID: "rec-" + id + "-head", NoFocus: true, OnPress: func(core.PressEvent) { toggle() },
		Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Direction: core.Row, AlignItems: core.AlignCenter, Gap: iconGap, Cursor: core.CursorPointer}, Children: []core.Node{
			// The icon breathes while the card's clean runs.
			core.View{Style: core.Style{FlexShrink: core.NoShrink, Animated: kit.Breathing(cx, busy)}, Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node {
				icon := rec().Icon
				return core.Func(func(*core.Scope) core.Node { return kit.CategoryTile(icon) })
			})}},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
				core.Text{ContentFunc: title, TestID: "rec-" + id + "-title", Style: core.Style{FontFamily: kit.FontSans(),
					FontWeight: kit.Semibold, FontSize: kit.FontCardTitle, LineHeightMultiple: 1.4, Color: pal.Text}},
				bodyText(func() string { return ReasonText(p.lang(), rec(), p.now.Get()) }, pal.TextSecondary, "rec-"+id+"-reason"),
			}},
			core.View{Style: core.Style{AlignItems: core.AlignEnd, Gap: 2, FlexShrink: core.NoShrink, MinWidth: core.Pt(sizeColumn)}, Children: []core.Node{
				kit.Tabular(core.Text{ContentFunc: func() string { return format.Bytes(rec().Bytes) }, TestID: "rec-" + id + "-size",
					Style: core.Style{FontFamily: kit.FontSans(), FontWeight: kit.Bold, FontSize: kit.FontCardTitle, LineHeightMultiple: 1.4, Color: pal.Text}}),
				kit.Tabular(kit.TextFunc(func() string { return p.msgs().Items(len(rec().Items)) }, kit.FontSmall, kit.Regular, pal.TextMuted)),
			}},
		}}
	first := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14}, Children: []core.Node{
		head,
		core.View{Style: core.Style{MinWidth: core.Pt(actionColumn), FlexShrink: core.NoShrink}, Children: []core.Node{actButton}},
		core.View{Style: core.Style{Margin: core.Edges{Left: -6, Right: -4}}, Children: []core.Node{expandButton(p, pal, id, title, open, toggle)}},
	}}
	// What follows, or how far the card's clean is, in a line of the same height, so the cards under it stay where they are.
	follows := core.Dynamic(func(*core.Scope) core.Node {
		if own() && showProgress.Get() {
			return core.Func(func(*core.Scope) core.Node {
				return progressRow(p, pal, "rec-"+id, action.Get, bytes.Get, p.ov.CleanProgress, p.ov.StopClean)
			})
		}
		return core.Func(func(*core.Scope) core.Node {
			t := bodyText(func() string { return engmsg.Render(p.lang(), rec().Consequence) }, pal.TextMuted, "rec-"+id+"-consequence")
			t.Style.FlexGrow, t.Style.FlexShrink, t.Style.MinWidth = 1, core.Shrink(1), core.Pt(0)
			// On the badge's line, also when it wraps.
			t.Style.Margin.Top = 1
			return t
		})
	})
	second := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignStart, Gap: 8, MinHeight: core.Pt(24), Padding: indent}, Children: []core.Node{core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{badge}}, follows}}
	failed := func() bool { return p.kept.failedOf(id).n > 0 && !busy() }
	third := core.Show{When: func() bool { return !rec().Reason2.IsZero() || failed() || p.muted.Get() == id }, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Gap: 4, Padding: indent}, Children: []core.Node{
			core.Show{When: func() bool { return !rec().Reason2.IsZero() }, Then: func(*core.Scope) core.Node {
				return bodyText(func() string { return engmsg.Render(p.lang(), rec().Reason2) }, pal.TextMuted, "rec-"+id+"-held")
			}},
			core.Show{When: failed, Then: func(*core.Scope) core.Node { return failedLine(pal, p, id) }},
			p.mutedLine(id, p.msgs().RuleMuted()),
		}}
	}}
	top := core.View{Style: core.Style{Gap: 6, Padding: core.Symmetric(14, 18)}, Children: []core.Node{first, second, third}}
	items := core.Show{When: open, Then: func(cx *core.Scope) core.Node {
		return kit.Appear{Entrance: kit.EnterFade, Children: []core.Node{cardItems(cx, p, id, rec, pick, reveal, func() bool { return busy() || leaving() }, auto())}}
	}}
	// Cards come in one after another as the page shows them.
	card := core.View{Role: core.RoleRegion, LabelFunc: title, TestID: "rec-" + id, Ref: ref,
		Style: core.Style{CornerRadius: kit.RadiusCard, Background: pal.SurfaceCard, BorderWidth: 1, BorderColor: pal.BorderCard, Overflow: core.Hidden,
			FlexShrink: core.NoShrink, Animated: kit.Enter(cx, kit.EnterRise, kit.StaggerDelay(core.Untracked(cx, index)))},
		Children: []core.Node{top, items}}
	// A card acted on fades and folds away as it goes.
	return core.View{StyleFunc: func() core.Style {
		st := core.Style{FlexShrink: core.NoShrink, Transition: core.Transition{Duration: leaveTime, Easing: core.Ease, Properties: core.TransitionOpacity | core.TransitionLayout}}
		if leaving() {
			st.Opacity, st.Height, st.Overflow = core.Alpha(0), core.Pt(0), core.Hidden
		}
		return st
	}, Children: []core.Node{card}}
}

// autoOffer is 以后自动处理, for a card one of the automatic rules covers, while that rule is off.
func autoOffer(cx *core.Scope, p *page, id string, rec func() advice.Recommendation, leaving func() bool) core.Node {
	offered := func() bool {
		r := rec()
		_, known := RuleOf(p.lang(), r.Rule)
		return p.canUndo() && known && p.stores.Settings.Loaded() && !RuleOn(p.stores.Settings.Value().Automation, r.Rule)
	}
	return core.Show{When: offered, Then: func(cx *core.Scope) core.Node {
		ask := p.asker(cx)
		return kit.Button{Text: p.msgs().RuleOffer(), Variant: kit.ButtonLink, Quiet: true, TestID: "rec-" + id + "-auto", Disabled: leaving, OnPress: func() {
			r := rec()
			m := p.msgs()
			rule, _ := RuleOf(p.lang(), r.Rule)
			ask(kit.ConfirmDialog{TestID: "rule-confirm", Title: m.RuleTitle(rule.Label), Lines: []string{rule.Description},
				ConfirmLabel: m.RuleOn(), CancelLabel: m.Cancel()}, func() {
				next := p.stores.Settings.Value()
				next.Automation = WithRule(next.Automation, r.Rule)
				p.stores.Settings.Save(next, nil)
				// The weekly summary notifies of what the rule did.
				p.askToNotify(id)
			})
		}}
	}}
}

// confirmDialog is c as a confirmation; a command is drawn in the monospaced font.
func confirmDialog(c Confirm) kit.ConfirmDialog {
	d := kit.ConfirmDialog{Title: c.Title, ConfirmLabel: c.ConfirmLabel, Danger: c.Danger}
	if c.Command == "" {
		d.Lines = []string{c.Message}
		return d
	}
	d.Message = core.Text{TestID: "rec-confirm-message", Spans: []core.Span{
		{Content: c.Message},
		{Content: c.Command, Style: core.Style{FontFamily: monoFont}},
		{Content: c.After},
	}}
	return d
}

// progressRow is a card's action while it runs past progressAfter: the bar, how far it is (CleanProgressText of the action a and the total bytes it cleans) and 停止; its parts' TestIDs start with prefix.
func progressRow(p *page, pal kit.Palette, prefix string, a func() advice.Action, total func() int64, progress func() cleanup.Progress, stop func()) core.Node {
	text := kit.Tabular(kit.TextFunc(func() string { return CleanProgressText(p.lang(), a(), progress(), total()) }, kit.FontBody, kit.Regular, pal.TextSecondary))
	text.TestID = prefix + "-progress-text"
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(80)}, Children: []core.Node{
			// The row shows only while the clean runs, so the bar's light always sweeps: one long item or a command stands still until it ends.
			kit.Meter{Height: 4, Label: p.msgs().CleanProgressLabel(), TestID: prefix + "-progress", Active: func() bool { return true },
				Value: func() float64 { return CleanProgressFraction(progress(), total()) }},
		}},
		text,
		stopButton(p, prefix, stop),
	}}
}

// stopButton is 停止 at the right end of a progress, its text at the edge.
func stopButton(p *page, prefix string, stop func()) core.Node {
	return core.View{Style: core.Style{Margin: core.Edges{Right: -4}}, Children: []core.Node{
		kit.Button{Text: p.msgs().Stop(), Variant: kit.ButtonLink, TestID: prefix + "-stop", OnPress: stop}}}
}

// failedLine is 「{n} 项未能处理」 under a card whose last clean left items, with 查看, the run in 操作历史 that tells why, once the toast that offered it is gone.
func failedLine(pal kit.Palette, p *page, id string) core.Node {
	f := func() failure { return p.kept.failedOf(id) }
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter}, Children: []core.Node{
		bodyText(func() string { return p.msgs().FailedItems(f().n) }, pal.Warning, "rec-"+id+"-failed"),
		core.Show{When: func() bool { return f().run != "" }, Then: func(*core.Scope) core.Node {
			return kit.Link{Text: p.text(locales.Messages.View), TestID: "rec-" + id + "-failed-view", OnPress: func() { p.nav.GoHistory("", f().run) }}
		}},
	}}
}

// expandButton opens and closes a card's items (.icon-button.category-expand): open reports whether they show, toggle opens or closes them.
func expandButton(p *page, pal kit.Palette, id string, title func() string, open func() bool, toggle func()) core.Node {
	return core.View{Role: core.RoleButton, TestID: "rec-" + id + "-expand", Expandable: func() bool { return true }, Expanded: open,
		LabelFunc: func() string {
			if open() {
				return p.msgs().Collapse(title())
			}
			return p.msgs().Expand(title())
		},
		Style: core.Style{Width: core.Pt(30), Height: core.Pt(30), FlexShrink: core.NoShrink, CornerRadius: 15, AlignItems: core.AlignCenter,
			JustifyContent: core.JustifyCenter, Color: pal.TextSecondary, Cursor: core.CursorPointer,
			FocusVisible: kit.FocusRingOf(pal, 2, 2),
			Hover:        &core.Style{Background: pal.SurfaceButtonGhost, Color: pal.Text}},
		OnPress:  func(core.PressEvent) { toggle() },
		Children: []core.Node{kit.Chevron{Open: open}},
	}
}

// cardItems is an expanded card: how much is checked with 全选 and 全不选, what a newer check added unchecked, the items by category, the link to the drill-down view and auto, the offer to clean such items automatically.
func cardItems(cx *core.Scope, p *page, id string, rec func() advice.Recommendation, pick *core.Memo[Pick], reveal func(string), disabled func() bool, auto core.Node) core.Node {
	pal := kit.PaletteOf(cx)
	cats := core.NewMemoFunc(cx, func() []cleanup.Category { return cardCategories(p.scan(), rec()) }, nil)
	summary := func() string {
		refs := pick.Get().Refs(rec())
		return p.msgs().Selected(len(refs), len(rec().Items), format.Bytes(Sum(p.scan(), refs)))
	}
	choice := p.choice.Choice
	set := func(sel cleanflow.Selection) {
		choice.Set(ChangeCard(choice.GetUntracked(), core.Untracked(cx, rec), core.Untracked(cx, p.scan), sel))
	}
	toolbar := core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, RowGap: 6, ColumnGap: 12, Padding: core.Symmetric(10, 20)},
		Children: []core.Node{
			core.View{Style: core.Style{AutoMargin: core.SideRight}, Children: []core.Node{
				kit.Tabular(kit.TextFunc(summary, kit.FontBody, kit.Regular, pal.TextSecondary))}},
			kit.Button{Text: p.msgs().SelectAll(), Variant: kit.ButtonLink, Disabled: disabled, TestID: "rec-" + id + "-all",
				OnPress: func() { set(DefaultPick(core.Untracked(cx, rec)).Sel) }},
			kit.Button{Text: p.msgs().SelectNone(), Variant: kit.ButtonLink, Quiet: true, Disabled: disabled, TestID: "rec-" + id + "-none",
				OnPress: func() { set(cleanflow.NothingSelected) }},
			core.Show{When: func() bool { return pick.Get().Added > 0 }, Then: func(*core.Scope) core.Node {
				t := bodyText(func() string { return p.msgs().Added(pick.Get().Added) }, pal.TextMuted, "rec-"+id+"-added")
				t.Style.FlexBasis = core.Pct(100)
				return t
			}},
		}}
	list := core.Dynamic(func(*core.Scope) core.Node {
		groups := cats.Get()
		return core.Func(func(cx *core.Scope) core.Node {
			var children []core.Node
			for _, c := range groups {
				if len(groups) > 1 {
					children = append(children, core.Text{Content: engmsg.Render(p.lang(), c.Title), Style: core.Style{Padding: core.Edges{Top: 8, Bottom: 4, Left: 20, Right: 20},
						FontFamily: kit.FontSans(), FontWeight: kit.Semibold, FontSize: kit.FontSection,
						LetterSpacingEm: kit.LetterSpacingSection, Color: pal.TextSection}})
				}
				children = append(children, categoryItems(c, pick, set, disabled, reveal))
			}
			return core.View{Role: core.RoleGroup, Label: p.msgs().ItemsLabel(engmsg.Render(p.lang(), core.Untracked(cx, rec).Title)), TestID: "rec-" + id + "-items", Children: children}
		})
	})
	more := core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, ColumnGap: 12, RowGap: 6, Padding: core.Symmetric(10, 20)}, Children: []core.Node{
		kit.Link{Start: true, TestID: "rec-" + id + "-more",
			Text: func() string { return p.msgs().ViewAllIn(nav.Route(rec().Source).TitleIn(p.lang())) },
			OnPress: func() {
				r := rec()
				cat := ""
				if len(r.Categories) > 0 {
					cat = r.Categories[0]
				}
				p.drill(r.Source, cat, devTab(r))
			}},
		auto,
	}}
	return core.View{Style: core.Style{Background: pal.SurfaceList, Borders: core.Edges{Top: 1}, BorderColor: pal.BorderSubtle},
		Children: []core.Node{toolbar, list, more}}
}

// devTab is the 开发者 tab a card's link opens: 工具缓存 for a tool's card, else 项目.
func devTab(r advice.Recommendation) nav.DevTab {
	if strings.HasPrefix(r.ID, "tool-") {
		return nav.DevTools
	}
	return nav.DevProjects
}

// categoryItems lists one category's items of a card: in place up to scrollItemsAfter, else in a list that scrolls inside the card.
func categoryItems(c cleanup.Category, pick *core.Memo[Pick], set func(cleanflow.Selection),
	disabled func() bool, reveal func(string)) core.Node {
	// anchor is the item the user checked or unchecked last, and how: a Shift-press gives the rows from it to the one pressed the same.
	anchor, anchorOn := "", false
	row := func(it cleanup.Item) core.Node {
		return cleanflow.ItemRow{Item: it, Disabled: disabled, Reveal: reveal,
			Checked: func() bool { return pick.Get().Sel.Has(c.ID, it.ID) },
			OnChange: func(on bool) {
				anchor, anchorOn = it.ID, on
				set(cleanflow.SetItem(pick.GetUntracked().Sel, c, it.ID, on))
			},
			OnRange: func() {
				if anchor == "" {
					anchor, anchorOn = it.ID, !pick.GetUntracked().Sel.Has(c.ID, it.ID)
				}
				set(cleanflow.SetItems(pick.GetUntracked().Sel, c, cleanflow.Between(c.Items, anchor, it.ID), anchorOn))
			}}
	}
	if len(c.Items) <= scrollItemsAfter {
		children := make([]core.Node, len(c.Items))
		for i, it := range c.Items {
			children[i] = row(it)
		}
		return core.View{Style: core.Style{Padding: core.Symmetric(4, 0)}, Children: children}
	}
	return core.List{Style: core.Style{Height: core.Pt(scrollItemsHeight)}, EstimatedSize: itemRowHeight,
		Count: func() int { return len(c.Items) },
		Key:   func(i int) any { return c.Items[i].ID },
		Row: func(cx *core.Scope, r core.ListRow) core.Node {
			return core.Dynamic(func(*core.Scope) core.Node {
				it := c.Items[r.Index()]
				return core.Func(func(*core.Scope) core.Node { return row(it) })
			})
		}}
}
