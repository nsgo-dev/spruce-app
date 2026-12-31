package health

import (
	"runtime"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

// Page is the 健康监测 page: the CPU alert (as on 维护), live overview cards with two-minute sparklines, the apps using the most CPU and memory, and what the CPU alert is set to. Sampling runs while the page is shown and stops when it goes.
func Page(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return healthPage(cx, s) })
}

// dashboardRanks is how many apps the dashboard ranks: with them the page fits a window of the usual size.
const dashboardRanks = 6

func healthPage(cx *core.Scope, s *State) core.Node {
	m := locales.For(cx)
	var actions []core.Node
	if runtime.GOOS == "darwin" {
		actions = append(actions, kit.Button{Text: m.DashboardIndicators(), Variant: kit.ButtonLink, TestID: "indicator-settings-link", OnPress: func() { nav.Use(cx).GoSettings(nav.SettingsTray) }})
	}
	actions = append(actions, kit.Button{Text: m.DashboardAllProcesses(), Glyph: "processes", TestID: "all-processes", OnPress: func() { nav.Use(cx).Go(nav.Processes) }})
	return kit.Page{TestID: "health-page", ScrollKey: nav.Health, Header: kit.PageHeader{Route: nav.Health, Actions: actions, Subtitle: func() string {
		switch v := s.Latest(); {
		case s.Failed.Get():
			return m.WatchPaused()
		case v != nil:
			return m.DashboardUpdated(v.At.Local())
		}
		return m.Reading()
	}}, Children: []core.Node{
		cpuAlert(), watchErrorBanner(s), dashboardGrid(cx, s, newCards(cx, s)),
		tablePair(
			appRanking(cx, s, "top-cpu", m.TopCPU(), dashboardRanks, colCPU),
			appRanking(cx, s, "top-memory", m.TopMemory(), dashboardRanks, colMemory),
		),
		alertNote(cx),
	}}
}

// lastCard is what the dashboard's sixth card shows.
type lastCard uint8

const (
	noCard lastCard = iota
	batteryCard
	powerCard
	heatCard
)

// threeColumns is the narrowest grid with its cards in rows of three: one narrower than that has no room for the two rates of a card.
const threeColumns core.Points = 868

// dashboardGrid lays the cards out in rows of three, or of two in little room. A computer that tells of neither a battery nor its power or temperature has five, which fill the rows all the same.
func dashboardGrid(cx *core.Scope, s *State, c cards) core.Node {
	last := batteryCard
	sixth := core.NewMemo(cx, func() lastCard {
		v := s.Latest()
		_, watts := v.MachineWatts()
		_, heat := v.CPUHeat()
		switch {
		case v == nil || v.Battery == nil || v.Battery.Present:
			last = batteryCard
		case watts:
			last = powerCard
		case heat:
			last = heatCard
		case last == batteryCard:
			// One reading without the figure leaves its card, which says so.
			last = noCard
		}
		return last
	})
	wide := core.NewSignal(cx, true)
	place := func(i int, card core.Node) core.Node {
		return core.View{StyleFunc: func() core.Style {
			st := core.Style{MinWidth: core.Pt(0)}
			if sixth.Get() != noCard {
				return st
			}
			switch {
			case wide.Get() && i < 3:
				st.GridColumn.Start = core.GridSpan(2)
			case wide.Get():
				st.GridColumn.Start = core.GridSpan(3)
			case i == 4:
				st.GridColumn.Start = core.GridSpan(2)
			}
			return st
		}, Children: []core.Node{card}}
	}
	return core.View{TestID: "dashboard", OnLayout: func(b core.Bounds) { wide.Set(b.Size.Width >= threeColumns) }, StyleFunc: func() core.Style {
		var columns core.GridTracks = "repeat(2, minmax(0, 1fr))"
		switch {
		case wide.Get() && sixth.Get() == noCard:
			columns = "repeat(6, minmax(0, 1fr))"
		case wide.Get():
			columns = "repeat(3, minmax(0, 1fr))"
		}
		return core.Style{Display: core.DisplayGrid, GridTemplateColumns: columns, Gap: 14}
	}, Children: []core.Node{
		place(0, c.CPU()), place(1, c.Memory()), place(2, c.GPU()), place(3, c.Disk()), place(4, c.Network()),
		core.Dynamic(func(*core.Scope) core.Node {
			switch sixth.Get() {
			case batteryCard:
				return place(5, c.Battery())
			case powerCard:
				return place(5, c.Power())
			case heatCard:
				return place(5, c.Heat())
			}
			return nil
		}),
	}}
}
