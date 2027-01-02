package health

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

func matchProcess(v *sysinfo.Vitals, target sysinfo.ProcessUsage) *sysinfo.ProcessUsage {
	list := allProcesses(v)
	for i := range list {
		if p := &list[i]; p.PID == target.PID && p.Created == target.Created && p.Executable == target.Executable {
			found := *p
			return &found
		}
	}
	return nil
}

// quitNote is what the inspector says after an action.
type quitNote uint8

const (
	quitNoNote quitNote = iota
	quitChanged
	quitFailed
	quitSent
	forceQuitSent
	revealFailed
)

func (n quitNote) text(m locales.Messages) string {
	switch n {
	case quitChanged:
		return m.QuitChanged()
	case quitFailed:
		return m.QuitFailed()
	case quitSent:
		return m.QuitSent()
	case forceQuitSent:
		return m.ForceQuitSent()
	case revealFailed:
		return m.RevealFailed()
	}
	return ""
}

// relative is a process that started another, or that it started.
type relative struct {
	sysinfo.ProcessUsage
	child bool
}

// relatives are p's parent and children among list; none of nil.
func relatives(list []sysinfo.ProcessUsage, p *sysinfo.ProcessUsage) []relative {
	if p == nil {
		return nil
	}
	var out []relative
	for _, other := range list {
		if other.PID == p.Parent && other.Created <= p.Created {
			out = append(out, relative{other, false})
		}
		if other.Parent == p.PID && other.Created >= p.Created {
			out = append(out, relative{other, true})
		}
	}
	return out
}

// quits is the process a quit of t ends, false while none may be asked for: t itself, or an app's main process, never several. It goes by the newest sample, also while the page is paused.
func (l *processList) quits(t target) (sysinfo.ProcessUsage, bool) {
	p := t.Process
	if t.App != "" {
		main := mainProcess(t.App, t.members(l.s.Newest()), runtime.GOOS)
		if main == nil {
			return p, false
		}
		p = *main
	}
	return p, l.quittable(p)
}

func (l *processList) canQuit(t target) bool {
	_, ok := l.quits(t)
	return ok
}

// quittable reports whether p runs and is one Spruce may ask to quit.
func (l *processList) quittable(p sysinfo.ProcessUsage) bool {
	return matchProcess(l.s.Newest(), p) != nil && p.Created > 0 && p.PID > 1 && p.Executable != "" && int(p.PID) != os.Getpid() && l.deps.Quit != nil
}

// mainProcess is the process of the app called name that the others belong to, nil when it cannot be told: on macOS the program of the app's own bundle, which is in no other bundle, elsewhere the one that none of the others started.
func mainProcess(name string, members []sysinfo.ProcessUsage, goos string) *sysinfo.ProcessUsage {
	var main *sysinfo.ProcessUsage
	for i, p := range members {
		own := !slices.ContainsFunc(members, func(o sysinfo.ProcessUsage) bool { return o.PID == p.Parent && o.Created <= p.Created })
		if goos == "darwin" {
			bundle, program, found := strings.Cut(p.Executable, ".app/Contents/MacOS/")
			own = found && !strings.Contains(program, "/") && !strings.Contains(bundle, ".app/") && path.Base(bundle) == name
		}
		if !own {
			continue
		}
		if main != nil {
			return nil
		}
		main = &members[i]
	}
	return main
}

// reveal shows the program at path, or the app bundle it is in, in the file manager.
func (l *processList) reveal(path string) {
	if path == "" {
		return
	}
	if i := strings.Index(path, ".app/"); i > 0 {
		path = path[:i+len(".app")]
	}
	l.note.Set(quitNoNote)
	of := l.selected.GetUntracked()
	async.Do(l.s.cx, l.s.cx.Context(), func(ctx context.Context) (struct{}, error) { return struct{}{}, l.deps.Reveal(ctx, path) }, func(_ struct{}, err error) {
		if err != nil && l.selected.GetUntracked() == of {
			l.note.Set(revealFailed)
		}
	})
}

// relativesShown bounds the relatives the inspector lists: launchd has hundreds, which the table shows better.
const relativesShown = 40

// inspector is the panel of the selected row, nothing while there is none.
func (l *processList) inspector() core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		t := l.selected.Get()
		if t == nil {
			return core.Group{}
		}
		return l.inspect(cx, *t)
	})
}

func (l *processList) inspect(cx *core.Scope, t target) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	// now are the figures shown, and gone goes by the newest sample, which a paused page does not show.
	now := core.NewMemoFunc(cx, func() sysinfo.ProcessUsage { return together(t.members(l.s.WithProcesses())) }, nil)
	gone := core.NewMemo(cx, func() bool {
		v := l.s.Newest()
		return v != nil && v.Processes != nil && len(t.members(v)) == 0
	})
	name, detail := t.App, func() string { return m.ProcessCount(len(t.members(l.s.WithProcesses()))) }
	if t.App == "" {
		name, detail = cmp.Or(t.Process.Command, t.Process.Name), func() string { return "PID " + strconv.Itoa(int(t.Process.PID)) }
	}
	chart := func(title string, tint core.Color, least float64, value func(sysinfo.ProcessUsage) string, of func(sysinfo.ProcessUsage) (float64, bool)) core.Node {
		return core.View{Style: core.Style{Gap: 5, FlexShrink: core.NoShrink}, Children: []core.Node{
			core.HStack(core.Style{JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignBaseline, Gap: 12},
				kit.Text(title, kit.FontBody, kit.Medium, p.TextSecondary), kit.Tabular(kit.TextFunc(func() string { return value(now.Get()) }, kit.FontCardTitle, kit.Semibold, tint))),
			Sparkline{Series: func() []chartSeries { return []chartSeries{{tint, withAlpha(tint, 0.14)}} }, MinTop: least, Chart: func() Chart {
				return ChartData(l.s.shownSamples(), func(v sysinfo.Vitals) (float64, bool) { return of(together(t.members(&v))) })
			}},
		}}
	}
	return panel{TestID: "process-inspector", Label: name, Title: func() string { return name }, Detail: detail, Close: l.aside.close,
		Icon: l.icons.icon(cx, 32, func() program {
			if t.App == "" {
				return programOf(t.Process)
			}
			return programOf(now.Get())
		}),
		Body: []core.Node{
			core.Show{When: gone.Get, Then: func(*core.Scope) core.Node {
				return kit.Text(m.InspectorGone(), kit.FontSmall, kit.Medium, p.Warning)
			}},
			l.origin(cx, t, now.Get),
			chart("CPU", p.ChartCPU, 10, ProcessCPU, func(u sysinfo.ProcessUsage) (float64, bool) {
				if u.CPUPercent == nil {
					return 0, false
				}
				return *u.CPUPercent, true
			}),
			chart(m.MemoryColumn(), p.ChartMemory, 1e6, ProcessMemory, func(u sysinfo.ProcessUsage) (float64, bool) {
				if u.Memory == nil {
					return 0, false
				}
				return float64(*u.Memory), true
			}),
			l.facts(p, m, t, now.Get),
			l.family(cx, p, m, t),
		},
		Footer: l.actions(cx, t),
	}
}

// origin is when the target started, and its program with the button that shows it in the file manager.
func (l *processList) origin(cx *core.Scope, t target, now func() sysinfo.ProcessUsage) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	started := startedText(cx, m, t.Process)
	program := func() string {
		if t.App == "" {
			return t.Process.Executable
		}
		return now().Executable
	}
	var lines []core.Node
	if started != "" {
		lines = append(lines, kit.Text(started, kit.FontSmall, kit.Regular, p.TextSecondary))
	}
	lines = append(lines, core.Show{When: func() bool { return program() != "" }, Then: func(*core.Scope) core.Node {
		path := kit.TextFunc(program, kit.FontSmall, kit.Regular, p.TextSecondary)
		path.Selectable, path.MaxLines = core.SelectableOn, 4
		return path
	}})
	children := []core.Node{core.View{Style: core.Style{Gap: 2, FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}, Children: lines}}
	if l.deps.Reveal != nil {
		children = append(children, core.Show{When: func() bool { return l.program(t, l.s.WithProcesses()) != "" }, Then: func(cx *core.Scope) core.Node {
			return kit.IconButton{Glyph: "reveal", TestID: "inspector-reveal", LabelFunc: func() string { return kit.RevealItem(cx, format.For(cx).FileManager(), nil).Label },
				OnPress: func() { l.reveal(core.Untracked(cx, func() string { return l.program(t, l.s.WithProcesses()) })) }}
		}})
	}
	return core.Show{When: func() bool { return started != "" || program() != "" }, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, FlexShrink: core.NoShrink}, Children: children}
	}}
}

// facts are the figures the table may have no room for.
func (l *processList) facts(p kit.Palette, m locales.Messages, t target, now func() sysinfo.ProcessUsage) core.Node {
	of := func(by column) func() string {
		return func() string {
			if r := (processRow{ProcessUsage: now()}); rowValue(r, by) >= 0 {
				return rowText(r, by)
			}
			return ""
		}
	}
	net := func(pick func(sysinfo.NetworkIO) float64) func() string {
		return func() string {
			if sum := trafficOf(l.traffic(), t.members(l.s.WithProcesses())...); sum != nil {
				return rateText(pick(*sum))
			}
			return ""
		}
	}
	type fact struct {
		label string
		value func() string
	}
	all := []fact{
		{m.ColumnUser(), func() string { return now().User }},
		{m.ColumnThreads(), of(colThreads)},
		{m.ColumnCPUTime(), of(colTime)},
		{m.ColumnPower(), of(colEnergy)},
		{m.ReadSpeed(), of(colRead)},
		{m.WriteSpeed(), of(colWrite)},
		{m.Download(), net(func(r sysinfo.NetworkIO) float64 { return r.DownloadPerSec })},
		{m.Upload(), net(func(r sysinfo.NetworkIO) float64 { return r.UploadPerSec })},
	}
	return core.Show{When: func() bool { return slices.ContainsFunc(all, func(f fact) bool { return f.value() != "" }) }, Then: func(*core.Scope) core.Node {
		lines := make([]core.Node, len(all))
		for i, f := range all {
			lines[i] = factLine(p, f.label, f.value)
		}
		return panelPart(p, lines...)
	}}
}

// family lists a process's parent and children, or an app's processes, the busiest first. Each button stays with its process: in a list built anew, a press would go to the process that took its place.
func (l *processList) family(cx *core.Scope, p kit.Palette, m locales.Messages, t target) core.Node {
	group := func(title string, list func() []relative) core.Node {
		return core.Show{When: func() bool { return len(list()) > 0 }, Then: func(*core.Scope) core.Node {
			return panelPart(p, kit.Text(title, kit.FontSmall, kit.Medium, p.TextSecondary),
				core.View{Style: core.Style{Margin: core.Edges{Left: -8, Right: -8, Bottom: -4}}, Children: []core.Node{
					core.Each(func() []relative { all := list(); return all[:min(len(all), relativesShown)] },
						func(r relative) string { return fmt.Sprint(r.child, " ", r.PID, " ", r.Created) },
						func(rcx *core.Scope, r func() relative, _ func() int) core.Node {
							return l.relativeRow(rcx, p, m, t, r)
						}),
				}},
				core.Show{When: func() bool { return len(list()) > relativesShown }, Then: func(*core.Scope) core.Node {
					return kit.TextFunc(func() string { return m.InspectorMore(len(list()) - relativesShown) }, kit.FontSmall, kit.Regular, p.TextSecondary)
				}})
		}}
	}
	if t.App != "" {
		// The rows stay where they are while the pointer is among them, so a press meets the process it was meant for.
		inside := core.NewSignal(cx, false)
		var order map[string]int
		members := core.NewMemoFunc(cx, func() []relative {
			var out []relative
			for _, p := range t.members(l.s.WithProcesses()) {
				out = append(out, relative{ProcessUsage: p})
			}
			slices.SortFunc(out, func(a, b relative) int {
				return cmp.Or(cmp.Compare(rowValue(processRow{ProcessUsage: b.ProcessUsage}, colCPU), rowValue(processRow{ProcessUsage: a.ProcessUsage}, colCPU)), cmp.Compare(a.PID, b.PID))
			})
			if inside.Get() && order != nil {
				at := func(r relative) int {
					if i, ok := order[processKey(r.ProcessUsage)]; ok {
						return i
					}
					return len(order)
				}
				slices.SortStableFunc(out, func(a, b relative) int { return cmp.Compare(at(a), at(b)) })
				return out
			}
			order = make(map[string]int, len(out))
			for i, r := range out {
				order[processKey(r.ProcessUsage)] = i
			}
			return out
		}, nil)
		return core.View{OnMouseEnter: func(core.MouseEvent) { inside.Set(true) }, OnMouseLeave: func(core.MouseEvent) { inside.Set(false) }, Children: []core.Node{group(m.Processes(), members.Get)}}
	}
	of := func(child bool) func() []relative {
		return func() []relative {
			list := relatives(allProcesses(l.s.WithProcesses()), matchProcess(l.s.WithProcesses(), t.Process))
			return slices.DeleteFunc(list, func(r relative) bool { return r.child != child })
		}
	}
	return core.Group{group(m.InspectorParents(), of(false)), group(m.InspectorChildren(), of(true))}
}

func (l *processList) relativeRow(cx *core.Scope, p kit.Palette, m locales.Messages, t target, r func() relative) core.Node {
	name := func() string { return cmp.Or(r().Command, r().Name) }
	pid := func() string { return strconv.Itoa(int(r().PID)) }
	texts := []core.Node{clippedFunc(name, p.Text), kit.Tabular(kit.TextFunc(pid, kit.FontSmall, kit.Regular, p.TextSecondary))}
	if t.App != "" {
		cpu := kit.Tabular(kit.TextFunc(func() string { return ProcessCPU(r().ProcessUsage) }, kit.FontSmall, kit.Medium, p.Text))
		cpu.Style.FlexGrow, cpu.Style.FlexShrink, cpu.Style.TextAlign = 1, core.NoShrink, core.TextAlignRight
		texts = append(texts, cpu)
	}
	return core.View{Role: core.RoleButton, LabelFunc: func() string {
		switch {
		case t.App != "":
			return m.ProcessName(name(), pid()) + m.ListSeparator() + ProcessCPU(r().ProcessUsage)
		case r().child:
			return m.InspectorChild(name(), pid())
		}
		return m.InspectorParent(name(), pid())
	}, OnPress: func(core.PressEvent) { l.relate(core.Untracked(cx, r).ProcessUsage) },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 12, MinHeight: core.Pt(26), Padding: core.Symmetric(0, 8), CornerRadius: 7,
			Cursor: core.CursorPointer, Hover: &core.Style{Background: p.SurfaceRowHover}, FocusVisible: kit.FocusRingOf(p, 2, -2)},
		Children: texts}
}

// actions are what the panel ends with: the buttons that quit a process, their confirmations, and what came of the last action.
func (l *processList) actions(cx *core.Scope, t target) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	note := core.Show{When: func() bool { return l.note.Get() != quitNoNote }, Then: func(*core.Scope) core.Node {
		text := kit.TextFunc(func() string { return l.note.Get().text(m) }, kit.FontSmall, kit.Regular, p.TextSecondary)
		text.LiveRegion = core.LiveRegionPolite
		return text
	}}
	// The confirmation names the process that ends, also of an app.
	title := func() string {
		q := l.ask.Get().process
		return fmt.Sprintf("%s   ·   PID %d", cmp.Or(q.Command, q.Name), q.PID)
	}
	busy := core.NewSignal(cx, false)
	quitButton := func(force bool) core.Node {
		text, ask, sent := m.Quit(), m.QuitTitle(), quitSent
		id := "quit-process"
		if force {
			text, ask, sent = m.ForceQuit(), m.ForceQuitTitle(), forceQuitSent
			id = "force-quit-process"
		}
		message := m.QuitMessage()
		if t.App != "" {
			text, ask, message = m.QuitApp(t.App), m.QuitAppTitle(t.App), m.QuitAppMessage()
		}
		disabled := func() bool { return busy.Get() || !l.canQuit(t) }
		open := func() bool { q := l.ask.Get(); return q.key == t.key() && q.force == force }
		return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(100), MinWidth: core.Pt(0)}, Children: []core.Node{
			kit.Button{Text: text, TestID: id, Disabled: disabled, FullWidth: true, OnPress: func() {
				if !disabled() {
					l.askQuit(t, force)
				}
			}},
			kit.ConfirmDialog{Open: open, Title: ask, Message: core.Text{ContentFunc: func() string { return title() + "\n" + message }}, ConfirmLabel: text, Danger: true, TestID: id + "-dialog", OnCancel: func() { l.ask.Set(quitAsk{}) }, OnConfirm: func() {
				if !open() {
					return
				}
				ends := l.ask.GetUntracked().process
				l.ask.Set(quitAsk{})
				if busy.GetUntracked() || !l.quittable(ends) {
					l.note.Set(quitChanged)
					return
				}
				busy.Set(true)
				async.Do(cx, cx.Context(), func(ctx context.Context) (struct{}, error) { return struct{}{}, l.deps.Quit(ctx, ends, force) }, func(_ struct{}, err error) {
					busy.Set(false)
					if err != nil {
						l.note.Set(quitFailed)
						return
					}
					l.note.Set(sent)
				})
			}},
		}}
	}
	if t.App != "" {
		return core.Show{When: func() bool { return l.canQuit(t) || l.note.Get() != quitNoNote || busy.Get() }, Then: func(*core.Scope) core.Node {
			return panelFooter(p, note, core.Show{When: func() bool { return l.canQuit(t) }, Then: func(*core.Scope) core.Node {
				return core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{quitButton(false)}}
			}})
		}}
	}
	return panelFooter(p, note, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8}, Children: []core.Node{quitButton(false), quitButton(true)}})
}
