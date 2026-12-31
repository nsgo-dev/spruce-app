package settings

import (
	"cmp"
	"math"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// rowPadding is a row's inset inside its group: rows, folders and the add row line up on it.
var rowPadding = core.Symmetric(12, 18)

// row is one setting in a group: the label and its description on the left, the control on the right, and the lines saying a save failed (Error, in the warning color, announced at once) or was adjusted (Note, announced politely).
type row struct {
	// Icon, before the label, is for the rows of a compact list, one line each.
	Icon               core.Node
	Label, Description text
	// Below are lines under the description, such as a rule's status.
	Below       []core.Node
	Error, Note func() string
	Control     []core.Node
	// Disabled, when set, dims the row while it reports true: its control is off then, as a threshold is while its alert is.
	Disabled func() bool
	// Wide lets the control go under the text, and take more than one line there, where both do not fit beside each other: a choice of several options is as wide as its language makes it.
	Wide   bool
	TestID string
}

// wideRowText is the least a Wide row's text keeps beside its control: a label of a word or two. textWidth is the most a line of a row's description takes, so it stays easy to read in a wide window.
const (
	wideRowText core.Points = 96
	textWidth   core.Points = 600
)

// Render implements core.Node.
func (r row) Render(cx *core.Scope) core.Node {
	p := kit.PaletteOf(cx)
	words := rowText(cx, p, r.Label, r.Description, r.Below, r.Error, r.Note, r.TestID)
	control := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, FlexShrink: core.NoShrink}
	if r.Wide {
		words.Style.FlexBasis = core.Pt(wideRowText)
		control.FlexShrink, control.MinWidth, control.MaxWidth = core.Shrink(1), core.Pt(0), core.Pct(100)
	}
	return core.View{TestID: r.TestID,
		StyleFunc: func() core.Style {
			st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 24, MinHeight: core.Pt(56), Padding: rowPadding, Transition: rowFade}
			if r.Wide {
				st.Wrap, st.RowGap, st.JustifyContent, st.AlignContent = core.Wrap, 8, core.JustifyEnd, core.AlignCenter
			}
			if r.Icon != nil {
				st.Gap, st.MinHeight, st.Padding = 10, core.Pt(44), core.Symmetric(4, 18)
			}
			if r.Disabled != nil && r.Disabled() {
				st.Opacity = core.Alpha(0.45)
			}
			return st
		},
		Children: []core.Node{r.Icon, words, core.View{Style: control, Children: r.Control}}}
}

// rowFade is how a row dims as its control turns off and back.
var rowFade = core.Transition{Duration: 150 * time.Millisecond, Easing: core.Ease, Properties: core.TransitionOpacity}

// rowText is a row's label over its description and the lines below it, then its error and note lines; it takes the room the control leaves.
func rowText(cx *core.Scope, p kit.Palette, label, description text, below []core.Node, err, note func() string, testID string) core.View {
	lines := []core.Node{kit.TextFunc(label.in(cx), kit.FontSubheading, kit.Medium, p.Text)}
	if description != nil {
		lines = append(lines, core.Text{ContentFunc: description.in(cx), Style: lineStyle(p.TextMuted)})
	}
	lines = append(lines, below...)
	lines = append(lines, kit.ErrorLine{Text: err, TestID: testID + "-error"}, noteLine{Text: note, TestID: testID + "-note"})
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 3}, Children: lines}
}

// lineStyle is a description or note line under a row's label.
func lineStyle(c core.Color) core.Style {
	return core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, LineHeightMultiple: 1.4, MaxWidth: core.Pt(textWidth), Color: c}
}

// noteLine is a row's line in the secondary color that is there only while Text returns something, announced politely as it appears (.setting-note, role=status).
type noteLine struct {
	Text   func() string
	TestID string
}

// Render implements core.Node.
func (n noteLine) Render(cx *core.Scope) core.Node {
	p := kit.PaletteOf(cx)
	return core.Show{When: func() bool { return n.Text != nil && n.Text() != "" }, Then: func(*core.Scope) core.Node {
		return core.Text{ContentFunc: n.Text, LiveRegion: core.LiveRegionPolite, TestID: n.TestID, Style: lineStyle(p.TextSecondary)}
	}}
}

func equalInt(a, b int) bool       { return a == b }
func equalBool(a, b bool) bool     { return a == b }
func equalString(a, b string) bool { return a == b }

// option is one choice of a choiceSetting.
type option struct {
	Value string
	Label text
	// Sample shows what the option looks like, in the list of a choice with a Field.
	Sample func(cx *core.Scope) core.Node
	TestID string
}

// choiceSetting is a choice saved as soon as the user picks an option: side by side, or, with ListWidth, from the list a field that wide opens.
type choiceSetting struct {
	Icon core.Node
	// Enable, when set, is the switch at the end of the row that turns on what the choice is about, named SwitchLabel; the choice and BeforeSwitch are there only while it is on, and with KeepChoices stay, disabled, while it is off.
	Enable       Field[bool]
	SwitchLabel  text
	BeforeSwitch core.Node
	KeepChoices  bool

	Field              Field[string]
	Label, Description text
	// Below are lines under the description.
	Below     []core.Node
	Options   []option
	ListWidth core.Points
	// Disabled, when set, turns the choice off and dims its row while it reports true.
	Disabled func() bool
	TestID   string
}

// Render implements core.Node.
func (c choiceSetting) Render(cx *core.Scope) core.Node {
	s := newSetting(cx, store.Use(cx).Settings, c.Field, 0, equalString, locales.AdjustedTo)
	disabled := func() bool { return c.Disabled != nil && c.Disabled() }
	r := row{Icon: c.Icon, Label: c.Label, Description: c.Description, Below: c.Below, Error: s.errorText, Note: s.noteText, Disabled: c.Disabled, Wide: true, TestID: c.TestID}
	if c.Enable.Get != nil {
		enabled := newSetting(cx, store.Use(cx).Settings, c.Enable, 0, equalBool, func(cx *core.Scope, v bool) string { return AdjustedSwitch(locales.For(cx), v) })
		disabled = func() bool { return !enabled.value() }
		r.Error = func() string {
			if err := enabled.errorText(); err != "" {
				return err
			}
			return s.errorText()
		}
		r.Control = []core.Node{inLanguage(func(cx *core.Scope) core.Node {
			return kit.Switch{Label: c.SwitchLabel(cx), TestID: c.TestID + "-switch", Checked: enabled.value, OnChange: enabled.change}
		})}
	}
	control := core.View{StyleFunc: func() core.Style {
		st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}
		if c.Enable.Get != nil && !c.KeepChoices && disabled() {
			st.Display = core.DisplayNone
		}
		return st
	}, Children: []core.Node{inLanguage(func(cx *core.Scope) core.Node {
		options := make([]kit.Option[string], len(c.Options))
		for i, o := range c.Options {
			options[i] = kit.Option[string]{Value: o.Value, Label: o.Label(cx), TestID: o.TestID}
			if o.Sample != nil {
				options[i].Sample = o.Sample(cx)
			}
		}
		if c.ListWidth > 0 {
			return kit.Select[string]{Label: c.Label(cx), Options: options, Value: s.value, OnChange: s.change, Disabled: disabled, Width: c.ListWidth, ListSamples: true, Plain: true, TestID: c.TestID + "-list"}
		}
		return kit.Segmented[string]{Label: c.Label(cx), Options: options, Value: s.value, OnChange: s.change, Disabled: disabled}
	}), c.BeforeSwitch}}
	r.Control = append([]core.Node{control}, r.Control...)
	return r
}

// switchSetting is an on/off setting, saved as soon as it is flipped.
type switchSetting struct {
	Field              Field[bool]
	Label, Description text
	// Below are lines under the description.
	Below []core.Node
	// OnTurnOn runs as the user turns the switch on, in the same action: asking for a permission the setting needs belongs there.
	OnTurnOn func()
	// Fix, when set, is shown left of the switch, given the error the last save failed with (nil after a save that did not): a way out of an error it knows, such as 打开登录项.
	Fix    func(failure func() error) core.Node
	TestID string
}

// Render implements core.Node.
func (c switchSetting) Render(cx *core.Scope) core.Node { return c.row(cx) }

func (c switchSetting) row(cx *core.Scope) row {
	s := newSetting(cx, store.Use(cx).Settings, c.Field, 0, equalBool, func(cx *core.Scope, v bool) string { return AdjustedSwitch(locales.For(cx), v) })
	change := func(v bool) {
		s.change(v)
		if v && c.OnTurnOn != nil {
			c.OnTurnOn()
		}
	}
	var control []core.Node
	if c.Fix != nil {
		control = append(control, c.Fix(s.failure.Get))
	}
	control = append(control, inLanguage(func(cx *core.Scope) core.Node {
		return kit.Switch{Label: c.Label(cx), TestID: c.TestID + "-switch", Checked: s.value, OnChange: change}
	}))
	return row{Label: c.Label, Description: c.Description, Below: c.Below, Error: s.errorText, Note: s.noteText, TestID: c.TestID,
		Control: control}
}

// alertAt is a switch for an alert with, left of it, the number the alert watches for, which is off while the alert is.
type alertAt struct {
	Alert switchSetting
	At    numberSetting
}

// Render implements core.Node.
func (c alertAt) Render(cx *core.Scope) core.Node {
	r, at := c.Alert.row(cx), c.At.row(cx)
	failed, noted := r.Error, r.Note
	r.Error = func() string { return cmp.Or(failed(), at.Error()) }
	r.Note = func() string { return cmp.Or(noted(), at.Note()) }
	field := core.View{StyleFunc: func() core.Style {
		st := core.Style{Transition: rowFade}
		if c.At.Disabled != nil && c.At.Disabled() {
			st.Opacity = core.Alpha(0.45)
		}
		return st
	}, Children: at.Control}
	r.Control = append([]core.Node{field}, r.Control...)
	return r
}

// statusLine is a grey line under a row's description that follows text.
func statusLine(text func() string, testID string) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		return core.Text{ContentFunc: text, TestID: testID, Style: lineStyle(kit.PaletteOf(cx).TextMuted)}
	})
}

// noteWhile is a grey line under a row's description, there only while when reports true.
func noteWhile(note text, when func() bool, testID string) core.Node {
	return core.Show{When: when, Then: func(cx *core.Scope) core.Node { return statusLine(note.in(cx), testID) }}
}

// sliderSetting is a number on a slider over its allowed range, saved once the user stops moving it.
type sliderSetting struct {
	Field              Field[int]
	Label, Description text
	Range              app.SettingRange
	Step               int
	// Format is the value as shown and read out, e.g. "40%" or "10 min".
	Format func(cx *core.Scope, v int) string
	// Disabled, when set, turns the slider off and dims its row while it reports true.
	Disabled func() bool
	TestID   string
}

// Render implements core.Node.
func (c sliderSetting) Render(cx *core.Scope) core.Node {
	s := newSetting(cx, store.Use(cx).Settings, c.Field, saveDebounce, equalInt, func(cx *core.Scope, v int) string { return locales.AdjustedTo(cx, c.Format(cx, v)) })
	return row{Label: c.Label, Description: c.Description, Error: s.errorText, Note: s.noteText, Disabled: c.Disabled, TestID: c.TestID,
		Control: []core.Node{inLanguage(func(cx *core.Scope) core.Node {
			return kit.Slider{Label: c.Label(cx), TestID: c.TestID + "-slider", Disabled: c.Disabled,
				Min: float64(c.Range.Min), Max: float64(c.Range.Max), Step: float64(c.Step),
				Value:     func() float64 { return float64(s.value()) },
				OnChange:  func(v float64) { s.change(int(math.Round(v))) },
				ValueText: func(v float64) string { return c.Format(cx, int(math.Round(v))) }}
		})}}
}

// unit is what a numberSetting counts: Name follows its field with n in it, e.g. "days" or "MB", and Amount writes a number of them, e.g. "30 days".
type unit struct {
	Name, Amount func(cx *core.Scope, n int) string
}

// days counts days.
var days = unit{Name: locales.DaysUnit, Amount: locales.DaysValue}

// sizeUnit counts in name, a unit of size such as "GB", which is written the same in every language.
func sizeUnit(name string) unit {
	return unit{Name: func(*core.Scope, int) string { return name }, Amount: func(_ *core.Scope, n int) string { return strconv.Itoa(n) + " " + name }}
}

// numberSetting is a whole number typed into a field. Text that is not a whole number in range shows the allowed range and is not saved, and drops the save a number typed before it was waiting for; a valid number is saved once the user stops typing, or when the field loses the focus.
type numberSetting struct {
	Field              Field[int]
	Label, Description text
	Range              app.SettingRange
	// Unit is what the number counts, which follows the field.
	Unit unit
	// Confirm, when set, holds a valid number until Return or the field losing the focus, never saving it as the user types, and then decides what becomes of it: save stores it, revert shows the stored value again. A number that is the stored one is not handed to it.
	Confirm func(n int, save, revert func())
	// SaveOnLeave, with Confirm, reports whether a valid number still typed in the field as it goes (the user clicked another tab or page, which does not take the focus) may be saved without asking; one it refuses is dropped.
	SaveOnLeave func(n int) bool
	// Disabled, when set, turns the field off and dims its row while it reports true.
	Disabled func() bool
	// Ref, when set, is the field's, for a dialog Confirm opens to give the focus back to.
	Ref    *core.Ref
	TestID string
}

// Render implements core.Node.
func (c numberSetting) Render(cx *core.Scope) core.Node { return c.row(cx) }

func (c numberSetting) row(cx *core.Scope) row {
	debounce := saveDebounce
	if c.Confirm != nil {
		debounce = 0
	}
	s := newSetting(cx, store.Use(cx).Settings, c.Field, debounce, equalInt, func(cx *core.Scope, v int) string { return locales.AdjustedTo(cx, c.Unit.Amount(cx, v)) })
	// text is what is being edited; nil shows the setting's value.
	text := core.NewSignal[*string](cx, nil)
	invalid := func() bool {
		t := text.Get()
		if t == nil {
			return false
		}
		n, ok := ParseWhole(*t)
		return !ok || !InRange(n, c.Range)
	}
	// submit hands the number typed to Confirm.
	submit := func() {
		t := text.GetUntracked()
		if t == nil || core.Untracked(cx, invalid) {
			return
		}
		n, _ := ParseWhole(*t)
		if n == core.Untracked(cx, s.value) {
			text.Set(nil)
			return
		}
		c.Confirm(n, func() {
			s.change(n)
			text.Set(nil)
		}, func() { text.Set(nil) })
	}
	field := kit.Field{TestID: c.TestID + "-field", Invalid: invalid, Disabled: c.Disabled, Ref: c.Ref,
		Value: func() string {
			if t := text.Get(); t != nil {
				return *t
			}
			return strconv.Itoa(s.value())
		},
		OnChange: func(raw string) {
			text.Set(&raw)
			if n, ok := ParseWhole(raw); ok && InRange(n, c.Range) {
				s.change(n)
			} else {
				s.drop()
			}
		},
		OnBlur: func() {
			if core.Untracked(cx, invalid) {
				return
			}
			s.flush()
			text.Set(nil)
		}}
	if c.Confirm != nil {
		field.OnChange = func(raw string) { text.Set(&raw) }
		field.OnBlur = submit
		field.OnSubmit = func(string) { submit() }
		cx.Cleanup(func() {
			t := text.GetUntracked()
			if t == nil || c.SaveOnLeave == nil {
				return
			}
			if n, ok := ParseWhole(*t); ok && InRange(n, c.Range) && c.SaveOnLeave(n) {
				s.commit(n)
			}
		})
	}
	return row{Label: c.Label, Description: c.Description, Disabled: c.Disabled, TestID: c.TestID,
		Error: func() string {
			if invalid() {
				return RangeText(locales.For(cx), c.Range)
			}
			return s.errorText()
		},
		Note: func() string {
			if invalid() {
				return ""
			}
			return s.noteText()
		},
		Control: []core.Node{inLanguage(func(cx *core.Scope) core.Node {
			f := field
			f.Label = c.Label(cx)
			f.Suffix = func() string {
				n, _ := ParseWhole(field.Value())
				return c.Unit.Name(cx, n)
			}
			return f
		})}}
}

// folderProblem is why the last folders did not go onto a list, and Left how many a full list had no place for.
type folderProblem struct {
	Kind folderProblemKind
	Left int
}

type folderProblemKind uint8

const (
	folderFine folderProblemKind = iota
	folderListed
	folderListFull
	folderPickerFailed
	folderOnly
)

// text is the sentence of p, "" when there is none.
func (p folderProblem) text(m locales.Messages) string {
	switch p.Kind {
	case folderListed:
		return m.FolderListed()
	case folderListFull:
		return m.FolderListFull(p.Left)
	case folderPickerFailed:
		return m.FolderPickerFailed()
	case folderOnly:
		return m.FolderOnly()
	}
	return ""
}

// folderListSetting is a list of folders as rows of its group: its label and description, a row per folder with a remove button, and 添加文件夹…, which opens the system's folder picker; folders dragged in from the file manager are added too. Each change is saved at once.
type folderListSetting struct {
	Field              Field[[]string]
	Label, Description text
	// MaxPaths is how many entries the list keeps.
	MaxPaths int
	TestID   string
}

// Render implements core.Node.
func (c folderListSetting) Render(cx *core.Scope) core.Node {
	s := newSetting(cx, store.Use(cx).Settings, c.Field, 0, SameList, func(cx *core.Scope, _ []string) string { return locales.FolderAdjusted(cx) })
	problem := core.NewSignal(cx, folderProblem{})
	choosing := core.NewSignal(cx, false)
	full := func() bool { return len(s.value()) >= c.MaxPaths }
	// add puts paths at the end of the list, leaving out those it holds and, saying so, those a full list has no place for, and saves it once.
	add := func(paths []string) {
		list := core.Untracked(cx, s.value)
		before, left := len(list), 0
		for _, p := range paths {
			switch {
			case ContainsFold(list, p):
				problem.Set(folderProblem{Kind: folderListed})
			case len(list) >= c.MaxPaths:
				left++
			default:
				list = With(list, p)
			}
		}
		if left > 0 {
			problem.Set(folderProblem{Kind: folderListFull, Left: left})
		}
		if len(list) > before {
			s.change(list)
		}
	}
	choose := func() {
		problem.Set(folderProblem{})
		choosing.Set(true)
		cx.PickDirectories(core.PickDirectoriesOptions{}, func(dirs []core.Directory, err error) {
			choosing.Set(false)
			switch {
			case err != nil:
				problem.Set(folderProblem{Kind: folderPickerFailed})
			case len(dirs) == 0 || dirs[0].Path == "":
				// Cancelled.
			default:
				add([]string{dirs[0].Path})
			}
		})
	}
	pal := kit.PaletteOf(cx)
	header := core.View{TestID: c.TestID, Style: core.Style{Padding: rowPadding, MinHeight: core.Pt(56), JustifyContent: core.JustifyCenter},
		Children: []core.Node{rowText(cx, pal, c.Label, c.Description, nil,
			func() string {
				if p := problem.Get().text(locales.For(cx)); p != "" {
					return p
				}
				return s.errorText()
			},
			func() string {
				if full() {
					return locales.FolderMaximum(cx, c.MaxPaths)
				}
				return s.noteText()
			}, c.TestID)}}
	list := core.View{Role: core.RoleGroup, LabelFunc: c.Label.in(cx), TestID: c.TestID + "-list",
		Children: []core.Node{
			core.Show{When: func() bool { return len(s.value()) == 0 }, Then: func(cx *core.Scope) core.Node {
				return core.Group{line(pal), core.View{Style: core.Style{Padding: rowPadding},
					Children: []core.Node{kit.TextFunc(text(locales.FolderNone).in(cx), kit.FontBody, kit.Regular, pal.TextMuted)}}}
			}},
			core.Each(s.value, func(p string) string { return p }, func(_ *core.Scope, path func() string, _ func() int) core.Node {
				p := path()
				return folderRow(pal, p, func() {
					problem.Set(folderProblem{})
					s.change(Without(core.Untracked(cx, s.value), p))
				})
			}),
		}}
	addButton := addRow{TestID: c.TestID + "-add", OnPress: choose,
		Text: func() string {
			if choosing.Get() {
				return locales.FolderChoosing(cx)
			}
			return locales.FolderAdd(cx)
		},
		Disabled: func() bool { return full() || choosing.Get() }}
	block := store.Use(cx).Block
	return kit.FileDrop{Can: func() bool { return !full() && !choosing.Get() && !block.Blocked() },
		OnDrop: func(uris []string) {
			problem.Set(folderProblem{})
			dirs, others := kit.DroppedFolders(uris)
			if others > 0 {
				problem.Set(folderProblem{Kind: folderOnly})
			}
			add(dirs)
		}, Radius: kit.RadiusCardIcon}.On(cx, core.View{TestID: c.TestID + "-drop", Children: []core.Node{header, list, addButton}})
}

// folderRow is one folder of a list: a folder glyph, the folder's name over its whole path (cut at the end), and the button that removes it.
func folderRow(p kit.Palette, path string, remove func()) core.Node {
	name := format.BaseName(path)
	if name == "" {
		name = path
	}
	oneLine := func(s string, size core.Points, weight core.FontWeight, c core.Color) core.Text {
		t := kit.Text(s, size, weight, c)
		t.Style.NumberOfLines, t.Style.TextOverflow = 1, core.EllipsizeTail
		return t
	}
	return core.Group{line(p), core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinHeight: core.Pt(52), Padding: core.Edges{Top: 8, Right: 12, Bottom: 8, Left: 18},
			Hover: &core.Style{Background: p.SurfaceRowHover}},
		Children: []core.Node{
			kit.Glyph{Name: "folder", Size: 18, Color: p.TextSecondary},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
				oneLine(name, kit.FontBody, kit.Medium, p.Text),
				oneLine(path, kit.FontSmall, kit.Regular, p.TextMuted),
			}},
			inLanguage(func(cx *core.Scope) core.Node {
				return kit.IconButton{Glyph: "close", Label: locales.FolderRemove(cx, path), OnPress: remove}
			}),
		}}}
}

// addRow is the last row of a folder list: a plus and 添加文件夹…, which opens the system's folder picker.
type addRow struct {
	Text     func() string
	Disabled func() bool
	OnPress  func()
	TestID   string
}

// Render implements core.Node.
func (b addRow) Render(cx *core.Scope) core.Node {
	p := kit.PaletteOf(cx)
	disabled := func() bool { return b.Disabled != nil && b.Disabled() }
	return core.Group{line(p), core.View{Role: core.RoleButton, TestID: b.TestID, Disabled: disabled, LabelFunc: b.Text,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinHeight: core.Pt(46), Padding: rowPadding,
			Color: p.Accent, FontFamily: kit.FontSans(), FontSize: kit.FontBody,
			FontWeight: kit.Medium, Cursor: core.CursorPointer,
			Hover:        &core.Style{Background: p.SurfaceRowHover, Color: p.AccentBright},
			Disabled:     &core.Style{Opacity: core.Alpha(0.45), Cursor: core.CursorDefault, Color: p.Accent},
			FocusVisible: kit.FocusRingOf(p, 2, -2)},
		OnPress: func(core.PressEvent) {
			if b.OnPress != nil && !disabled() {
				b.OnPress()
			}
		},
		Children: []core.Node{kit.Glyph{Name: "plus", Size: 18, Color: core.CurrentColor}, core.Text{ContentFunc: b.Text}}}}
}
