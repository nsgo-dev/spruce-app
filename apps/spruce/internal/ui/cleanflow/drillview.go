package cleanflow

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/cleanflow/locales"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
)

// DrillPage is a drill-down view that lists its source as one CategoryList (系统垃圾, 安装包), whose texts are functions of the scope that shows them, such as a catalog's: the header with its link back, the status of the check, the source's notices, the list, 清理 and the checked total pinned under it, the confirmation, the cleaning overlay and, after a clean, the toast.
type DrillPage struct {
	Route nav.Route
	Toast Toaster
	// ListLabel names the list for assistive technology; SizeLabel labels the checked size beside 清理.
	ListLabel, SizeLabel func(cx *core.Scope) string
	// EmptyTitle and EmptyDescription are the view when the check found nothing of the source.
	EmptyTitle, EmptyDescription func(cx *core.Scope) string
	// Empty, when set and returning a node, replaces that empty state (安装包 without folders to search); it is called again when what it reads changes.
	Empty func(cx *core.Scope, d *Drill) core.Node
	// Reveal shows an item in Finder or Explorer: Files.Reveal.
	Reveal func(ctx context.Context, path string) error
}

// Render implements core.Node.
func (p DrillPage) Render(cx *core.Scope) core.Node {
	d := NewDrill(cx, string(p.Route), p.Toast)
	cleanRef := new(core.Ref)
	return InLanguage(func(cx *core.Scope) core.Node { return p.view(cx, d, cleanRef) })
}

// view is the page over d, in the language the app shows.
func (p DrillPage) view(cx *core.Scope, d *Drill, cleanRef *core.Ref) core.Node {
	meta := p.Route.Meta()
	has := func() bool { return d.Result() != nil }
	empty := core.NewMemo(cx, func() bool { return len(d.Categories()) == 0 })
	failed := core.NewMemo(cx, d.Failed)
	body := core.Show{When: has, Then: func(*core.Scope) core.Node {
		return core.Dynamic(func(*core.Scope) core.Node {
			if empty.Get() && failed.Get() {
				// A source that failed found nothing because it was not read; its notice says so, and the clean empty state would say the opposite.
				return core.Func(func(cx *core.Scope) core.Node { return DrillFailed(cx, d) })
			}
			if empty.Get() && d.Checking() {
				// Nothing is known to be missing until the check, whose progress the status row shows, has looked.
				return core.Group{}
			}
			if empty.Get() {
				def := kit.EmptyState{Title: textOf(cx, p.EmptyTitle), Description: textOf(cx, p.EmptyDescription), Tone: meta.Tone, Glyph: meta.Glyph, TestID: "drill-empty"}
				if p.Empty == nil {
					return core.Func(func(*core.Scope) core.Node { return def })
				}
				// What Empty reads (the settings) decides again when it changes.
				return core.Func(func(*core.Scope) core.Node {
					return core.Dynamic(func(cx *core.Scope) core.Node {
						n := p.Empty(cx, d)
						if n == nil {
							n = def
						}
						return core.Func(func(*core.Scope) core.Node { return n })
					})
				})
			}
			return core.Func(func(*core.Scope) core.Node {
				return core.Group{
					CategoryList{Categories: d.Categories, Selection: d.Selection.Get, OnChange: d.Change, OnRecommend: func() { d.Recommend(d.cats.GetUntracked()) }, CanUndo: d.CanUndo, Label: textOf(cx, p.ListLabel), Reveal: p.Reveal,
						Disabled: d.Cleaning, Open: d.Open, OnOpen: d.SetOpen, Expand: d.Reveal, Scroll: d.ScrollTo, TestID: "category-list"},
				}
			})
		})
	}}
	// 清理 and the totals stay pinned under the page while it lists something.
	listed := func() bool { return has() && !empty.Get() }
	footer := core.Show{When: listed, Then: func(*core.Scope) core.Node {
		totals := func() Totals { return SelectedTotals(d.Categories(), d.Selection.Get()) }
		return DrillBar(d,
			func() kit.Stat {
				return kit.Stat{Label: locales.Selected(cx), Value: locales.Items(cx, totals().Count)}
			},
			func() kit.Stat { return kit.Stat{Label: textOf(cx, p.SizeLabel), Value: format.Bytes(totals().Bytes)} },
			d.Categories, func() {
				cats := d.cats.GetUntracked()
				sel := d.Selection.GetUntracked()
				d.RequestClean(cats, CleanPlanDialog, func(lang string) string { return CleanSub(lang, cats, sel) }, cleanRef)
			}, cleanRef)
	}}
	return core.Group{
		kit.Page{TestID: "drill-" + string(p.Route), Ref: d.Page, ScrollKey: p.Route, Header: kit.PageHeader{Route: p.Route, Reread: DrillRecheck(d)},
			Footer: footer, Children: []core.Node{
				DrillStatus(cx, d), DrillNotices(cx, d, DeniedText), body,
			}},
		DrillLayers(cx, d),
	}
}

// textOf is text under cx, "" for none.
func textOf(cx *core.Scope, text func(cx *core.Scope) string) string {
	if text == nil {
		return ""
	}
	return text(cx)
}

// DeniedText is the warning in lang about the places a source could not read, "" when it read them all.
func DeniedText(lang string, denied int64) string {
	if denied <= 0 {
		return ""
	}
	return locales.In(lang).Denied(int(denied))
}

// DrillBar is a drill-down view's action bar, which the view pins under its page (kit.Page's Footer, which rises above the shell's toast): the two figures and what they hold (BarNotes) beside the clean of what is checked among cats, named after what it does (ActionLabel) and disabled while nothing is or CanClean says no (naming why while another clean runs, Drill.BusyElsewhere), and over it why 清理 waits while the Trash is checked and the toast offers 撤销 (Drill.TrashWait).
func DrillBar(d *Drill, start, end func() kit.Stat, cats func() []cleanup.Category, clean func(), ref *core.Ref) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		elsewhere := core.NewMemo(cx, d.BusyElsewhere)
		count := core.NewMemo(cx, func() int { return SelectedTotals(cats(), d.Selection.Get()).Count })
		label := core.NewMemo(cx, func() string {
			if count.Get() == 0 {
				return locales.Clean(cx)
			}
			return ActionLabel(i18n.Language(cx), advice.ActionOf(d.Scan(), Refs(cats(), d.Selection.Get())), d.CanUndo(), false, 0)
		})
		notes := func() []string { return BarNotes(i18n.Language(cx), cats(), d.Selection.Get()) }
		bar := core.Dynamic(func(*core.Scope) core.Node {
			b := kit.ActionButton{LabelFunc: label.Get, OnPress: clean, Ref: ref, TestID: "clean", Disabled: func() bool { return !d.CanClean(count.Get()) }}
			if elsewhere.Get() {
				b.Why = locales.BusyElsewhere(cx)
			}
			return core.Func(func(*core.Scope) core.Node { return kit.ActionBar{Start: start, End: end, Notes: notes, Button: b} })
		})
		return core.View{TestID: "drill-action-bar", Children: []core.Node{
			core.Show{When: d.TrashWait, Then: func(cx *core.Scope) core.Node {
				return core.Text{Content: locales.TrashWait(cx, format.For(cx).Trash()), TestID: "drill-trash-wait", Style: core.Style{FontFamily: kit.FontSans(),
					FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: kit.PaletteOf(cx).TextMuted, TextAlign: core.TextAlignCenter}}
			}},
			bar,
		}}
	})
}

// DrillRecheck is a drill-down view's 重新检查 in its header, as 概览's: 正在检查… while a check runs, disabled while a clean does.
func DrillRecheck(d *Drill) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		busy := core.NewMemo(cx, d.Busy)
		return core.Dynamic(func(*core.Scope) core.Node {
			b := kit.Reread{TestID: "recheck", OnPress: d.CheckNow, Busy: d.Checking, Disabled: busy.Get,
				TextFunc: func() string {
					if d.Checking() {
						return locales.Checking(cx)
					}
					return locales.CheckAgain(cx)
				}}
			if busy.Get() {
				b.Reason = locales.CheckAgainBusy(cx)
			}
			return core.Func(func(*core.Scope) core.Node { return b })
		})
	})
}

// DrillFailed is the view of a source that failed and found nothing, under its notice (DrillNotices): no result yet, with 重新检查 unless the status row above already offers it.
func DrillFailed(cx *core.Scope, d *Drill) kit.EmptyState {
	meta := nav.Route(d.Source).Meta()
	retry := core.Show{When: func() bool { return d.Actionable() && !d.Checking() }, Then: func(*core.Scope) core.Node {
		return kit.Button{Text: locales.CheckAgain(cx), Variant: kit.ButtonGhost, TestID: "drill-retry", OnPress: d.CheckNow, Disabled: d.Busy}
	}}
	return kit.EmptyState{Title: locales.FailedTitle(cx), Description: locales.FailedDescription(cx), Tone: meta.Tone, Glyph: meta.Glyph, Action: retry, TestID: "drill-failed"}
}

// StaleText is why, in lang, a drill-down view may not clean now while no check runs: the refused check, the failed one, no result yet, or a result to check again.
func StaleText(lang string, checkErr error, err string, hasResult bool) string {
	m := locales.In(lang)
	switch {
	case checkErr != nil:
		return app.ErrorText(lang, checkErr)
	case err != "":
		return m.StaleFailed(err)
	case !hasResult:
		return m.StaleNoResult()
	}
	return m.StaleOutdated()
}

// DrillStatus is the row under the header: why the header's 重新检查 was refused, 正在检查… while a check runs, 正在清理其他项目… while a clean elsewhere holds 清理, else, while the result may not be cleaned, why and 重新检查.
func DrillStatus(cx *core.Scope, d *Drill) core.Node {
	stale := func() bool { return !d.Checking() && !d.Actionable() && !d.BusyElsewhere() }
	line := func(p kit.Palette, text func() string, testID string) core.Text {
		return core.Text{ContentFunc: text, TestID: testID, Style: core.Style{MaxWidth: core.Pct(100), FontFamily: kit.FontSans(), FontSize: kit.FontBody,
			LineHeightMultiple: 1.5, Color: p.TextMuted}}
	}
	row := func(children ...core.Node) core.View {
		return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, ColumnGap: 8, RowGap: 4, FlexShrink: core.NoShrink},
			Children: children}
	}
	return core.Group{
		// A 重新检查 from the header refused on a result that may be cleaned; on one that may not, the row below says it.
		kit.ErrorLine{TestID: "recheck-error", Text: func() string {
			err := d.CheckErr.Get()
			if err == nil || stale() {
				return ""
			}
			return app.ErrorText(i18n.Language(cx), err)
		}},
		core.Show{When: d.Checking, Then: func(cx *core.Scope) core.Node {
			r := row(kit.Spinner{Size: 14, Label: locales.CheckingLabel(cx)}, line(kit.PaletteOf(cx), func() string { return locales.Checking(cx) }, ""))
			r.TestID = "drill-checking"
			return r
		}},
		core.Show{When: func() bool { return d.BusyElsewhere() && !d.Checking() }, Then: func(cx *core.Scope) core.Node {
			r := row(kit.Spinner{Size: 14, Label: locales.BusyElsewhere(cx)}, line(kit.PaletteOf(cx), func() string { return locales.BusyElsewhere(cx) }, ""))
			r.TestID = "drill-busy"
			return r
		}},
		core.Show{When: stale, Then: func(cx *core.Scope) core.Node {
			r := row(line(kit.PaletteOf(cx), func() string {
				return StaleText(i18n.Language(cx), d.CheckErr.Get(), engmsg.For(cx, d.State().Error), d.Result() != nil)
			}, "drill-stale-text"),
				kit.Button{Text: locales.CheckAgain(cx), Variant: kit.ButtonLink, TestID: "drill-recheck", OnPress: d.CheckNow, Disabled: d.Busy})
			r.TestID = "drill-stale"
			return r
		}},
	}
}

// DrillNotices are what the check left out of the source: that it failed (source-failed-<source>), and the places it could not read, worded by denied.
func DrillNotices(cx *core.Scope, d *Drill, denied func(lang string, denied int64) string) core.Node {
	failed := func() string {
		if s, ok := d.SourceState(); ok && s.Status == cleanup.SourceFailed {
			title := nav.Route(d.Source).Title(cx)
			if why := engmsg.For(cx, s.Error); why != "" {
				return locales.SourceFailed(cx, title, why)
			}
			return locales.SourceFailedUnknown(cx, title)
		}
		return ""
	}
	deniedText := func() string {
		if s, ok := d.SourceState(); ok {
			return denied(i18n.Language(cx), s.Denied)
		}
		return ""
	}
	return core.Group{
		kit.Notice{Tone: kit.LevelWarning, TestID: "source-failed-" + d.Source, Text: failed},
		kit.Notice{Tone: kit.LevelWarning, TestID: "denied-notice", Text: deniedText},
	}
}

// DrillLayers are what a drill-down view draws over its page: the confirmation it asked and the cleaning overlay, with what the screen reader hears.
func DrillLayers(cx *core.Scope, d *Drill) core.Node {
	dialog := core.Dynamic(func(*core.Scope) core.Node {
		q := d.Dialog.Get()
		if q == nil {
			return core.Group{}
		}
		return core.Func(func(cx *core.Scope) core.Node {
			c := q(i18n.Language(cx))
			c.Open = func() bool { return true }
			if c.TestID == "" {
				c.TestID = "confirm"
			}
			return c
		})
	})
	sub := func() string {
		if write := d.Sub.Get(); write != nil {
			return write(i18n.Language(cx))
		}
		return ""
	}
	overlay := CleaningOverlay{Open: d.Cleaning, Progress: d.Progress.Get, OnCancel: d.Stop, Sub: sub, TestID: "clean-overlay"}
	live := kit.LiveStatus{Text: func() string {
		switch {
		case d.Cleaning():
			return locales.Cleaning(cx)
		case d.Checking():
			return locales.Checking(cx)
		}
		return ""
	}}
	return core.Group{live, dialog, overlay}
}
