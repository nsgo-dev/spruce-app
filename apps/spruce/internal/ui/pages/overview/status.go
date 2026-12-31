package overview

import (
	"runtime"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/overview/locales"
	"spruce/apps/spruce/internal/ui/shared"
	"spruce/apps/spruce/internal/ui/store"
)

// historyLimit is how many runs the 维护 row reads: everything the store keeps (history.MaxRuns), as the history page does.
const historyLimit = history.MaxRuns

// statusRow is one line of 其他检查: its tile and name, its Value on the right and Actions after it. While Attention says there is something to act on, it moves to the top, its tile takes the page's Tone, its value the warning color, and Note says why under the name; else it only states that all is well and opens its page.
type statusRow struct {
	Title     string
	Tone      kit.Tone
	Glyph     string
	Value     func() string
	Attention func() bool
	Note      func() string
	// Open is what pressing the row does, nil for a row with no page of its own.
	Open    func()
	Actions core.Node
	// Shown is whether there is such a row, always when nil.
	Shown  func() bool
	TestID string
}

// status is 其他检查: the sustained high CPU alert, Full Disk Access (macOS) and when 维护 last ran. It cleans nothing; each row leads to where it is acted on.
func status(cx *core.Scope, p *page) core.Node {
	st, pal := p.stores, kit.PaletteOf(cx)
	rows := []statusRow{cpuRow(cx, st)}
	if runtime.GOOS != "windows" {
		rows = append(rows, fullDiskAccessRow(cx, p))
	}
	rows = append(rows, maintenanceRow(cx, st))
	order := core.NewMemoFunc(cx, func() []int {
		var first, rest []int
		for i, r := range rows {
			switch {
			case r.Shown != nil && !r.Shown():
			case r.Attention():
				first = append(first, i)
			default:
				rest = append(rest, i)
			}
		}
		return append(first, rest...)
	}, slices.Equal)
	return core.View{Role: core.RoleRegion, Label: locales.StatusTitle(cx), TestID: "status", Style: core.Style{Gap: 12, FlexShrink: core.NoShrink}, Children: []core.Node{
		kit.SectionTitleOf(pal, locales.StatusTitle(cx)),
		kit.Card{Clip: true, Children: []core.Node{
			core.Dynamic(func(*core.Scope) core.Node {
				shown := order.Get()
				return core.Func(func(*core.Scope) core.Node {
					nodes := make([]core.Node, len(shown))
					for at, i := range shown {
						nodes[at] = rows[i].node(pal, at == 0)
					}
					return core.Group(nodes)
				})
			}),
		}},
	}}
}

// node draws the row; first is whether it is the top one, which has no line over it.
func (r statusRow) node(pal kit.Palette, first bool) core.Node {
	tile := core.Dynamic(func(*core.Scope) core.Node {
		tone := kit.ToneSlate
		if r.Attention() {
			tone = r.Tone
		}
		return core.Func(func(*core.Scope) core.Node {
			return kit.IconTile{Tone: tone, Size: 36, GlyphSize: 18, Glyph: r.Glyph, Radius: kit.RadiusCardIcon}
		})
	})
	value := core.Text{ContentFunc: r.Value, TestID: r.TestID + "-value", StyleFunc: func() core.Style {
		c := pal.TextSecondary
		if r.Attention() {
			c = pal.Warning
		}
		return core.Style{FlexShrink: core.NoShrink, MaxWidth: core.Pct(45), TextAlign: core.TextAlignRight, FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.4, Color: c}
	}}
	children := []core.Node{tile,
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
			kit.Text(r.Title, kit.FontBody, kit.Semibold, pal.Text),
			core.Show{When: func() bool { return r.Attention() && r.Note() != "" }, Then: func(*core.Scope) core.Node {
				return mutedText(pal, r.Note, nil, r.TestID+"-note")
			}},
		}},
		value,
	}
	if r.Actions != nil {
		children = append(children, r.Actions)
	}
	v := core.View{Role: core.RoleRegion, Label: r.Title, TestID: r.TestID, Children: children, StyleFunc: func() core.Style {
		st := listRow(pal, first)
		// As tall as with a one-line note, so a row that learns it has one leaves the page where it is scrolled.
		st.Padding, st.MinHeight = core.Symmetric(8, 18), core.Pt(56)
		if r.Open != nil {
			st.Cursor = core.CursorPointer
			st.Hover = &core.Style{Background: pal.SurfaceRowHover}
			st.FocusVisible = kit.FocusRingOf(pal, 2, -2)
		}
		return st
	}}
	if r.Open != nil {
		v.Role, v.Label = core.RoleLink, ""
		v.LabelFunc = func() string { return r.Title + ", " + r.Value() }
		v.OnPress = func(core.PressEvent) { r.Open() }
	}
	return v
}

func cpuRow(cx *core.Scope, st *store.Stores) statusRow {
	enabled := func() bool { return !st.Settings.Loaded() || st.Settings.Value().Health.Enabled }
	meta, n := nav.Health.Meta(), nav.Use(cx)
	return statusRow{Title: locales.CpuTitle(cx), Tone: meta.Tone, Glyph: meta.Glyph, TestID: "status-cpu",
		Attention: func() bool { return enabled() && len(st.Alerts.List()) > 0 },
		Value: func() string {
			alerts := st.Alerts.List()
			switch {
			case !enabled():
				return locales.CpuOff(cx)
			case len(alerts) > 0:
				return shared.AlertTitle(i18n.Language(cx), alerts[0])
			}
			return locales.CpuNone(cx)
		},
		Note: func() string {
			if n := len(st.Alerts.List()); n > 1 {
				return locales.CpuOthers(cx, n-1)
			}
			return locales.CpuOne(cx)
		},
		Open: func() { n.Go(nav.Health) },
		Actions: core.Show{When: func() bool { return !enabled() }, Then: func(*core.Scope) core.Node {
			return kit.Link{TestID: "cpu-link", Text: func() string { return locales.CpuSettings(cx) }, OnPress: func() { n.GoSettings(nav.SettingsHealth) }}
		}},
	}
}

// fullDiskAccessRow is the Full Disk Access row, absent where the system does not ask for it and while the notice over the suggestions already asks for it. It reads the state again as it shows, since it changes in System Settings; until the store first answers it says 正在检查… and offers no guide.
func fullDiskAccessRow(cx *core.Scope, p *page) statusRow {
	perm := p.stores.Permission
	perm.Recheck()
	failed := core.NewSignal(cx, false)
	granted := func() bool { return perm.FullDiskAccess() == maintenance.PermissionGranted }
	missing := func() bool { return perm.Checked() && !granted() }
	return statusRow{Title: locales.AccessTitle(cx), Tone: kit.ToneAmber, Glyph: "lock", TestID: "status-fda",
		Shown:     func() bool { return perm.FullDiskAccess() != maintenance.PermissionNotRequired && !p.denied() },
		Attention: missing,
		Value: func() string {
			if !perm.Checked() {
				return locales.Checking(cx)
			}
			switch perm.FullDiskAccess() {
			case maintenance.PermissionGranted:
				return locales.AccessOn(cx)
			case maintenance.PermissionDenied:
				return locales.AccessOff(cx)
			}
			return locales.AccessUnknown(cx)
		},
		Note: func() string { return FullDiskAccessNote(i18n.Language(cx)) },
		Actions: core.Show{When: missing, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{AlignItems: core.AlignEnd, Gap: 4, FlexShrink: core.NoShrink}, Children: []core.Node{
				kit.Button{Variant: kit.ButtonGhost, TestID: "grant", Disabled: perm.Guiding,
					TextFunc: func() string {
						if perm.Guiding() {
							return locales.AccessWaiting(cx)
						}
						return locales.AccessGrant(cx)
					},
					OnPress: func() {
						failed.Set(false)
						perm.Guide(func(_ maintenance.PermissionState, err error) { failed.Set(err != nil) })
					}},
				kit.ErrorLine{TestID: "grant-error", Text: func() string {
					if failed.Get() {
						return locales.AccessError(cx)
					}
					return ""
				}},
			}}
		}},
	}
}

// maintenanceRow says when 维护 last ran, read from the history again whenever it records a run, and offers it when it is due.
func maintenanceRow(cx *core.Scope, st *store.Stores) statusRow {
	type state struct {
		run            *history.Run
		loaded, failed bool
	}
	s := core.NewSignalFunc(cx, state{}, nil)
	ctx := cx.Context()
	seq := 0
	cx.Effect(func() {
		st.History.Generation()
		seq++
		mine := seq
		st.History.Load(cx, ctx, historyLimit, func(runs []history.Run, err error) {
			if mine != seq {
				return
			}
			if err != nil {
				s.Set(state{failed: true})
				return
			}
			s.Set(state{run: LastMaintenance(runs), loaded: true})
		})
	})
	due := func() bool { v := s.Get(); return v.loaded && MaintenanceDue(v.run, cx.WallTime()) }
	meta, n := nav.Maintenance.Meta(), nav.Use(cx)
	open := func() { n.Go(nav.Maintenance) }
	return statusRow{Title: nav.Maintenance.Title(cx), Tone: meta.Tone, Glyph: meta.Glyph, TestID: "status-maintenance", Attention: due,
		Value: func() string {
			switch v := s.Get(); {
			case v.loaded:
				return MaintenanceValue(i18n.Language(cx), v.run, cx.WallTime())
			case v.failed:
				return locales.MaintenanceError(cx)
			}
			return locales.MaintenanceReading(cx)
		},
		Note: func() string { return MaintenanceNote(i18n.Language(cx), s.Get().run) },
		Open: open,
		Actions: core.Show{When: due, Then: func(*core.Scope) core.Node {
			return kit.Button{Variant: kit.ButtonGhost, TextFunc: func() string { return locales.MaintenanceLink(cx) }, TestID: "maintenance-link", OnPress: open}
		}},
	}
}
