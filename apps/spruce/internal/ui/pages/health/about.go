package health

import (
	"cmp"
	"runtime"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

// AboutPage is 关于本机: the computer's hardware and system. It names nothing that tells this computer from others of its kind, neither its serial number nor its name.
func AboutPage(cx *core.Scope) core.Node {
	s := newState(cx, DepsKey.Use(cx).Sysinfo, sysinfo.WithGPU)
	return translated(func(cx *core.Scope) core.Node { return aboutPage(cx, s) })
}

// copiedFor is how long the copy button says that it copied.
const copiedFor = 2 * time.Second

// aboutFact is a line of 关于本机, "" while its value is unknown.
type aboutFact struct {
	label string
	value func() string
}

func aboutPage(cx *core.Scope, s *State) core.Node {
	p, m, c := kit.PaletteOf(cx), locales.For(cx), newCards(cx, s)
	info := c.info
	gpu := func() sysinfo.GPUStats {
		if v := s.Latest(); v != nil && v.GPU != nil {
			return *v.GPU
		}
		return sysinfo.GPUStats{}
	}
	uptime := func() string {
		if v := s.Latest(); v != nil && booted(info().BootTime) {
			return UptimeText(m, info(), v)
		}
		return ""
	}
	memory := func() string {
		if n := info().TotalMemory; n > 0 {
			return FormatMemory(n)
		}
		return ""
	}
	name := func() string { return cmp.Or(info().ModelName, info().Model) }
	hardware := []aboutFact{
		{m.SystemModel(), name},
		{m.AboutIdentifier(), func() string { return unless(info().Model, name()) }},
		{m.AboutChip(), func() string { return info().CPUModel }},
		{m.AboutCPUCores(), func() string { return CoresText(m, info()) }},
		{"GPU", func() string { return unless(gpu().Model, info().CPUModel) }},
		{m.GpuCores(), func() string { return count(cx, gpu().Cores) }},
		{m.CardMemory(), memory},
		{m.AboutArchitecture(), func() string { return info().Architecture }},
	}
	software := []aboutFact{
		{m.CardSystem(), func() string { return OSText(info()) }},
		{m.SystemBuild(), func() string { return info().OSBuild }},
		{m.AboutKernel(), func() string { return kernelText(info(), runtime.GOOS) }},
		{m.SystemBooted(), func() string { return FormatBootTime(m, c.f, info().BootTime) }},
		{m.SystemUptime(), uptime},
		{m.SystemDisk(), func() string {
			if d := c.diskUsage(); d.Total > 0 {
				return m.VolumeSpace(FormatBytes(float64(d.Free)), FormatBytes(float64(d.Total)))
			}
			return ""
		}},
	}

	copied := core.NewSignal(cx, 0)
	button := kit.Button{Glyph: "copy", TestID: "about-copy", Disabled: func() bool { return s.Info.Get() == nil },
		TextFunc: func() string {
			if copied.Get() > 0 {
				return m.AboutCopied()
			}
			return m.AboutCopy()
		},
		OnPress: func() {
			var lines []string
			for _, f := range append(hardware[:len(hardware):len(hardware)], software...) {
				if v := core.Untracked(cx, f.value); v != "" {
					lines = append(lines, m.AboutLine(f.label, v))
				}
			}
			cx.SetClipboard(strings.Join(lines, "\n"))
			cx.Announce(m.AboutCopied())
			press := copied.GetUntracked() + 1
			copied.Set(press)
			cx.AfterFunc(copiedFor, func() {
				if copied.GetUntracked() == press {
					copied.Set(0)
				}
			})
		}}

	title := kit.TextFunc(func() string { return cmp.Or(name(), nav.About.Title(cx)) }, kit.FontStat, kit.Bold, p.HeroGradientTo)
	title.Style.LetterSpacingEm = kit.LetterSpacingStat
	caption := func(parts ...func() string) core.Node {
		return kit.Tabular(kit.TextFunc(func() string {
			var known []string
			for _, part := range parts {
				if v := part(); v != "" {
					known = append(known, v)
				}
			}
			return strings.Join(known, " · ")
		}, kit.FontBody, kit.Regular, p.TextSecondary))
	}
	hero := kit.Card{Clip: true, TestID: "about-computer", Children: []core.Node{
		core.View{Style: core.Style{Position: core.Relative, Overflow: core.Hidden, Gap: 5, MinHeight: core.Pt(132), JustifyContent: core.JustifyCenter, Padding: core.Symmetric(22, 26)}, Children: []core.Node{
			kit.Landscape(p), title,
			caption(func() string { return info().CPUModel }, memory),
			caption(func() string { return OSText(info()) }, func() string {
				if t := uptime(); t != "" {
					return m.SystemUp(t)
				}
				return ""
			}),
		}},
	}}
	list := func(title string, facts []aboutFact, testID string) core.Node {
		return core.View{TestID: testID, Style: core.Style{MinWidth: core.Pt(0)}, Children: []core.Node{section(p, title, func() []core.Node {
			if s.Info.Get() == nil {
				return []core.Node{kit.Text(m.Reading(), kit.FontBody, kit.Regular, p.TextMuted)}
			}
			lines := make([]core.Node, len(facts))
			for i, f := range facts {
				lines[i] = factLine(p, f.label, f.value)
			}
			return lines
		})}}
	}
	return kit.Page{TestID: "about-page", ScrollKey: nav.About, Header: kit.PageHeader{Route: nav.About, Actions: []core.Node{button}}, Children: []core.Node{
		watchErrorBanner(s), hero,
		tablePair(list(m.AboutHardware(), hardware, "about-hardware"), list(m.AboutSoftware(), software, "about-software")),
		volumes(cx),
	}}
}

// unless is s, or "" where it says the same as other.
func unless(s, other string) string {
	if s == other {
		return ""
	}
	return s
}

// kernelText is the kernel by name and version, "" where the version is unknown.
func kernelText(info sysinfo.SystemInfo, goos string) string {
	if info.KernelVersion == "" {
		return ""
	}
	return map[string]string{"darwin": "Darwin ", "linux": "Linux ", "windows": "NT "}[goos] + info.KernelVersion
}
