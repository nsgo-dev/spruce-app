package table_test

import (
	"slices"
	"strconv"
	"testing"
	"time"

	// The app package is what a test that runs in a real window needs linked.
	_ "github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/kit/table"
	"spruce/apps/spruce/internal/ui/testlang"
)

// screenRow is an invented process of the screenshots, its figures as a page would write them.
type screenRow struct {
	name                                string
	children                            []string
	cpu, gpu, mem, power, threads, time string
	pid                                 int
	user                                string
	child                               bool
}

func (r screenRow) key() string { return strconv.Itoa(r.pid) }

func screenRows() []screenRow {
	names := []string{"Lantern", "orbitd", "Pinebook", "Sketchbox", "quilltool", "Harbor Mail", "tidewatch", "Marble Player", "Cobalt Editor", "ferrylink",
		"Meadow Notes", "windowd", "Juniper", "kitesync", "Papercut Studio", "larkspur", "Granite Helper Service", "moss", "Thistle Browser", "beacon", "Copperfield", "drift", "Saffron", "Willow Agent"}
	rows := make([]screenRow, 0, 4*len(names))
	for i := range 4 * len(names) {
		r := screenRow{name: names[i%len(names)], pid: 4210 + i*317, user: "tester", cpu: strconv.FormatFloat(float64((i*37)%90)/10, 'f', 1, 64), gpu: "0.0",
			mem: strconv.FormatFloat(4.4-float64(i)*0.04, 'f', 2, 64) + " GB", power: strconv.Itoa((i*53)%160) + " mW", threads: strconv.Itoa(3 + (i*71)%180), time: "1:" + strconv.Itoa(10+(i*13)%49) + ":" + strconv.Itoa(10+(i*29)%49)}
		if i%5 != 1 && i%7 != 4 {
			r.children = slices.Repeat([]string{r.name + " Helper"}, 2+(i*11)%14)
		}
		switch i {
		case 6:
			r.cpu, r.power = "59.0", "–"
		case 11:
			r.cpu, r.gpu, r.user = "71.3", "24.4", "_window_service"
		case 3, 9:
			r.cpu, r.power = "0.0", "0"
		}
		rows = append(rows, r)
	}
	return rows
}

// TestScreensTable shows a table of processes as the design has it: light and dark, with a row open and one selected, the pointer opening the row by its chevron as a user does.
func TestScreensTable(t *testing.T) {
	tones := []kit.Tone{kit.ToneBlue, kit.ToneGreen, kit.ToneOrange, kit.TonePink, kit.ToneViolet, kit.ToneCyan, kit.ToneRed, kit.ToneSlate}
	var scope *core.Scope
	var open *core.Signal[string]
	selected := ""
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		open = core.NewSignal(cx, "")
		sort := core.NewSignal(cx, table.Sort{Key: "mem", Descending: true})
		zero := func(value func(screenRow) string) func(screenRow) table.Emphasis {
			return func(r screenRow) table.Emphasis {
				switch v := value(r); {
				case v == "0.0" || v == "0" || v == "–":
					return table.Muted
				case len(v) == 4 && v > "50" && v[2] == '.':
					return table.Highlight
				}
				return table.Normal
			}
		}
		number := func(key, title string, width core.Points, value func(screenRow) string) table.Column[screenRow] {
			return table.Column[screenRow]{Key: key, Title: title, Width: width, Align: table.AlignEnd, DescendingFirst: true, Text: value, Emphasis: zero(value)}
		}
		secondary := func(screenRow) table.Emphasis { return table.Secondary }
		legend := func(name, value string) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node {
				p := kit.PaletteOf(cx)
				return core.HStack(core.Style{Gap: 6}, kit.Text(name, kit.FontSmall, kit.Regular, p.TextSecondary), kit.Text(value, kit.FontSmall, kit.Semibold, p.Text))
			})
		}
		return core.View{StyleFunc: func() core.Style {
			return core.Style{FlexGrow: 1, Background: kit.PaletteOf(cx).SurfaceCard}
		}, Children: []core.Node{table.Table[screenRow]{
			TestID: "screen", Label: func() string { return "进程" }, Key: screenRow.key, Sort: sort.Get, OnSort: sort.Set,
			OnSelect: func(key string) { selected = key },
			Rows: func() []screenRow {
				var out []screenRow
				for _, r := range screenRows() {
					out = append(out, r)
					if r.key() == open.Get() {
						for i, name := range r.children {
							out = append(out, screenRow{name: name, child: true, pid: 90000 + i, cpu: "0.4", gpu: "0.0", mem: "120 MB", power: "2 mW", threads: "12", time: "0:04:11", user: r.user})
						}
					}
				}
				return out
			},
			Tree: func(r screenRow) table.TreeRow {
				if r.child {
					return table.TreeRow{Level: 1}
				}
				return table.TreeRow{Expandable: len(r.children) > 0, Expanded: open.Get() == r.key(), Count: len(r.children)}
			},
			OnToggle: func(key string, expand bool) {
				if !expand {
					key = ""
				}
				open.Set(key)
			},
			Columns: func() []table.Column[screenRow] {
				return []table.Column[screenRow]{
					{Key: "name", Title: "名称", Flexible: true, MinWidth: 180, Text: func(r screenRow) string { return r.name },
						Render: func(_ *core.Scope, c table.Cell[screenRow]) core.Node {
							return core.HStack(core.Style{Gap: 8, MinWidth: core.Pt(0), FlexShrink: core.Shrink(1)},
								core.View{Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), CornerRadius: 3.5, FlexShrink: core.NoShrink},
									StyleFunc: func() core.Style {
										return core.Style{Gradients: []core.Gradient{tones[c.Row().pid%len(tones)].Gradient()}}
									}},
								c.Text)
						}},
					number("cpu", "% CPU", 80, func(r screenRow) string { return r.cpu }),
					number("gpu", "% GPU", 80, func(r screenRow) string { return r.gpu }),
					number("mem", "内存", 90, func(r screenRow) string { return r.mem }),
					number("power", "功率", 80, func(r screenRow) string { return r.power }),
					number("threads", "线程", 80, func(r screenRow) string { return r.threads }),
					number("time", "CPU 时间", 92, func(r screenRow) string { return r.time }),
					{Key: "pid", Title: "PID", Width: 66, Align: table.AlignEnd, Text: screenRow.key, Emphasis: secondary},
					{Key: "user", Title: "用户", Width: 92, Text: func(r screenRow) string { return r.user }, Emphasis: secondary},
				}
			},
			Footer: &table.Footer{Text: func() string { return "显示 96 个进程" }, Note: func() string { return "其他用户的 12 个进程为估算值" }, Trailing: []core.Node{legend("CPU", "59%"), legend("内存", "30.4 GB")}},
		}}}
	}, nsgotest.Size(1019, 746), macDesktop)
	rows := screenRows()
	first := "id:" + table.RowTestID("screen", rows[0].key())
	a.WaitFor(first, 10*time.Second)
	a.Post(func() { scope.SetAppearance(core.AppearanceLight) })
	a.Settle()
	a.Screenshot("table-light")

	// The points are in the grid, which is all in view: a step on the content under its hit layer would scroll to it.
	at := func(x core.Points, row int) core.Point {
		return core.Point{X: x, Y: table.HeaderHeight + table.RowHeight*core.Points(row) + table.RowHeight/2}
	}
	a.PressAt("id:screen", at(15, 2))
	a.WaitFor("id:"+table.RowTestID("screen", "90000"), 10*time.Second)
	if selected != "" {
		t.Errorf("the chevron selected %q", selected)
	}
	// The chevron gave the table the keyboard.
	a.Key("down")
	a.WaitUntil(10*time.Second, func() bool { return selected == rows[0].key() })
	a.PressAt("id:screen", at(200, 4))
	a.WaitUntil(10*time.Second, func() bool { return selected == "90001" })
	a.Key("left")
	a.WaitUntil(10*time.Second, func() bool { return selected == rows[2].key() })
	a.HoverAt("id:screen", at(200, 7))
	a.Settle()
	a.Screenshot("table-selected")
	a.Post(func() { scope.SetAppearance(core.AppearanceDark) })
	a.Settle()
	a.Screenshot("table-dark")
	a.Key("left")
	a.WaitForGone("id:"+table.RowTestID("screen", "90000"), 10*time.Second)
}

// TestMain gives the main thread to the window of nsgo test -target.
func TestMain(m *testing.M) { nsgotest.Main(m) }
