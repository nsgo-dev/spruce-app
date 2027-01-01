package settings

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/rules"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
)

// Field is how one control reads and writes its part of the settings.
type Field[T any] struct {
	Get func(settings.AppSettings) T
	Put func(settings.AppSettings, T) settings.AppSettings
}

// The fields of the page's controls.
var (
	FieldLanguage = Field[string]{
		Get: func(s settings.AppSettings) string { return s.General.Language },
		Put: func(s settings.AppSettings, v string) settings.AppSettings { s.General.Language = v; return s },
	}
	FieldAppearance = Field[string]{
		Get: func(s settings.AppSettings) string { return s.General.Appearance },
		Put: func(s settings.AppSettings, v string) settings.AppSettings { s.General.Appearance = v; return s },
	}
	FieldLaunchAtLogin = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.General.LaunchAtLogin },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.General.LaunchAtLogin = v; return s },
	}
	FieldKeepInTray = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.General.KeepInTray },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.General.KeepInTray = v; return s },
	}
	// FieldKeepInNotificationArea is on only while it has an effect: it needs the icon, which turning it on shows.
	FieldKeepInNotificationArea = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.KeepsRunning("windows") },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings {
			s.General.KeepInNotificationArea = v
			s.Tray.App.Enabled = s.Tray.App.Enabled || v
			return s
		},
	}
	FieldBackgroundEnabled = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.Background.Enabled },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.Background.Enabled = v; return s },
	}
	FieldLowDiskAlert = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.General.LowDiskAlert },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.General.LowDiskAlert = v; return s },
	}
	FieldLowDiskGB = Field[int]{
		Get: func(s settings.AppSettings) int { return s.General.LowDiskGB },
		Put: func(s settings.AppSettings, v int) settings.AppSettings { s.General.LowDiskGB = v; return s },
	}
	FieldWeeklySummary = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.Automation.WeeklySummary },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.Automation.WeeklySummary = v; return s },
	}
	FieldHealthEnabled = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.Health.Enabled },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.Health.Enabled = v; return s },
	}
	FieldCPUThreshold = Field[int]{
		Get: func(s settings.AppSettings) int { return s.Health.CPUThreshold },
		Put: func(s settings.AppSettings, v int) settings.AppSettings { s.Health.CPUThreshold = v; return s },
	}
	FieldSustainMinutes = Field[int]{
		Get: func(s settings.AppSettings) int { return s.Health.SustainMinutes },
		Put: func(s settings.AppSettings, v int) settings.AppSettings { s.Health.SustainMinutes = v; return s },
	}
	FieldTrayApp = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.Tray.App.Enabled },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.Tray.App.Enabled = v; return s },
	}
	FieldTrayAppStyle = Field[string]{
		Get: func(s settings.AppSettings) string { return s.Tray.App.Style },
		Put: func(s settings.AppSettings, v string) settings.AppSettings { s.Tray.App.Style = v; return s },
	}
	FieldTrayCPU = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.Tray.CPU.Enabled },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.Tray.CPU.Enabled = v; return s },
	}
	FieldTrayCPUStyle = Field[string]{
		Get: func(s settings.AppSettings) string { return s.Tray.CPU.Style },
		Put: func(s settings.AppSettings, v string) settings.AppSettings { s.Tray.CPU.Style = v; return s },
	}
	FieldTrayMemory = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.Tray.Memory.Enabled },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.Tray.Memory.Enabled = v; return s },
	}
	FieldTrayMemoryStyle = Field[string]{
		Get: func(s settings.AppSettings) string { return s.Tray.Memory.Style },
		Put: func(s settings.AppSettings, v string) settings.AppSettings { s.Tray.Memory.Style = v; return s },
	}
	FieldTrayNetwork = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.Tray.Network.Enabled },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.Tray.Network.Enabled = v; return s },
	}
	FieldTrayNetworkStyle = Field[string]{
		Get: func(s settings.AppSettings) string { return s.Tray.Network.Style },
		Put: func(s settings.AppSettings, v string) settings.AppSettings { s.Tray.Network.Style = v; return s },
	}
	FieldTrayGPU = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.Tray.GPU.Enabled },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.Tray.GPU.Enabled = v; return s },
	}
	FieldTrayGPUStyle = Field[string]{
		Get: func(s settings.AppSettings) string { return s.Tray.GPU.Style },
		Put: func(s settings.AppSettings, v string) settings.AppSettings { s.Tray.GPU.Style = v; return s },
	}

	FieldTrayBattery = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.Tray.Battery.Enabled },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.Tray.Battery.Enabled = v; return s },
	}
	FieldTrayBatteryStyle = Field[string]{
		Get: func(s settings.AppSettings) string { return s.Tray.Battery.Style },
		Put: func(s settings.AppSettings, v string) settings.AppSettings { s.Tray.Battery.Style = v; return s },
	}

	FieldTrayTemperature = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.Tray.Temperature.Enabled },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.Tray.Temperature.Enabled = v; return s },
	}
	FieldTrayTemperatureStyle = Field[string]{
		Get: func(s settings.AppSettings) string { return s.Tray.Temperature.Style },
		Put: func(s settings.AppSettings, v string) settings.AppSettings { s.Tray.Temperature.Style = v; return s },
	}

	FieldTrayDisk = Field[bool]{
		Get: func(s settings.AppSettings) bool { return s.Tray.Disk.Enabled },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { s.Tray.Disk.Enabled = v; return s },
	}
	FieldTrayDiskStyle = Field[string]{
		Get: func(s settings.AppSettings) string { return s.Tray.Disk.Style },
		Put: func(s settings.AppSettings, v string) settings.AppSettings { s.Tray.Disk.Style = v; return s },
	}
	FieldExclusions = Field[[]string]{
		Get: func(s settings.AppSettings) []string { return s.Cleanup.Exclusions },
		Put: func(s settings.AppSettings, v []string) settings.AppSettings { s.Cleanup.Exclusions = v; return s },
	}
	FieldDevProjectRoots = Field[[]string]{
		Get: func(s settings.AppSettings) []string { return s.Cleanup.DevProjectRoots },
		Put: func(s settings.AppSettings, v []string) settings.AppSettings { s.Cleanup.DevProjectRoots = v; return s },
	}
	FieldDevArtifactMinAgeDays = Field[int]{
		Get: func(s settings.AppSettings) int { return s.Cleanup.DevArtifactMinAgeDays },
		Put: func(s settings.AppSettings, v int) settings.AppSettings {
			s.Cleanup.DevArtifactMinAgeDays = v
			return s
		},
	}
	FieldInstallerRoots = Field[[]string]{
		Get: func(s settings.AppSettings) []string { return s.Cleanup.InstallerRoots },
		Put: func(s settings.AppSettings, v []string) settings.AppSettings { s.Cleanup.InstallerRoots = v; return s },
	}
	FieldLargeFileMinMB = Field[int]{
		Get: func(s settings.AppSettings) int { return s.Cleanup.LargeFileMinMB },
		Put: func(s settings.AppSettings, v int) settings.AppSettings { s.Cleanup.LargeFileMinMB = v; return s },
	}
	FieldRetentionDays = Field[int]{
		Get: func(s settings.AppSettings) int { return s.History.RetentionDays },
		Put: func(s settings.AppSettings, v int) settings.AppSettings { s.History.RetentionDays = v; return s },
	}
)

// RuleField is the on/off field of the automatic rule id.
func RuleField(id rules.ID) Field[bool] {
	at := func(a *settings.AutomationSettings) *bool {
		switch id {
		case rules.AppCaches:
			return &a.AppCaches
		case rules.Installers:
			return &a.Installers
		case rules.BuildOutput:
			return &a.BuildOutput
		}
		return &a.IncompleteDownloads
	}
	return Field[bool]{
		Get: func(s settings.AppSettings) bool { return *at(&s.Automation) },
		Put: func(s settings.AppSettings, v bool) settings.AppSettings { *at(&s.Automation) = v; return s },
	}
}

// RuleDescription is what an automatic rule does, as 设置 → 自动清理 says under its label.
func RuleDescription(m locales.Messages, f format.Format, id rules.ID) string {
	switch id {
	case rules.AppCaches:
		return m.RuleAppCachesDescription(f.Trash())
	case rules.Installers:
		return m.RuleInstallersDescription(f.Trash())
	case rules.BuildOutput:
		return m.RuleBuildOutputDescription(f.Trash())
	case rules.IncompleteDownloads:
		return m.RuleIncompleteDownloadsDescription(f.Trash())
	}
	return ""
}

// RuleStatusText is the line under an automatic rule's title, and the size in it: when it is on, its last run (which does not depend on a check result) or that it has not run yet; when it is off, what it would take from the current result, or that a check will tell while there is no result (hasResult false) or the controller does not report the rule (st nil).
func RuleStatusText(m locales.Messages, f format.Format, on bool, st *app.RuleStatus, hasResult bool, now time.Time) (line, size string) {
	switch {
	case on && st != nil && !st.LastRun.IsZero():
		size = format.Bytes(st.LastTrashed)
		return m.RuleLastRun(f.Relative(st.LastRun, now), size, f.Trash()), size
	case on:
		return m.RuleNotRunYet(), ""
	case st == nil || !hasResult:
		return m.RuleAwaitsCheck(), ""
	case st.Matching == 0:
		return m.RuleNothing(), ""
	}
	size = format.Bytes(st.MatchingBytes)
	return m.RuleMatching(st.Matching, size), size
}

// LastRuleRuns is the ID of the last run of each automatic rule in runs, by the rule's.
func LastRuleRuns(runs []history.Run) map[string]string {
	last := map[string]history.Run{}
	for _, r := range runs {
		if r.Kind == history.KindAuto && r.Rule != "" && r.StartedAt.After(last[r.Rule].StartedAt) {
			last[r.Rule] = r
		}
	}
	ids := make(map[string]string, len(last))
	for rule, r := range last {
		ids[rule] = r.ID
	}
	return ids
}

// RuleStatusOf returns the status of rule id in st, nil when the controller does not report the rule. It does not depend on st.Result: the last run of a rule is known without a check result.
func RuleStatusOf(st app.OverviewState, id rules.ID) *app.RuleStatus {
	for i := range st.Rules {
		if st.Rules[i].ID == string(id) {
			return &st.Rules[i]
		}
	}
	return nil
}

// maxWhole is the largest whole number a field takes, JavaScript's Number.MAX_SAFE_INTEGER as the React page had it.
const maxWhole = 1<<53 - 1

// ParseWhole returns the whole number text spells (digits only, surrounding spaces ignored) and whether it is one.
func ParseWhole(text string) (int, bool) {
	t := strings.TrimSpace(text)
	if t == "" {
		return 0, false
	}
	for _, c := range t {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(t, 10, 64)
	if err != nil || n > maxWhole {
		return 0, false
	}
	return int(n), true
}

// InRange reports whether n is within r.
func InRange(n int, r app.SettingRange) bool { return n >= r.Min && n <= r.Max }

// RetentionDrops counts the runs that keeping days days of history deletes as of now, as history.Store.Prune does.
func RetentionDrops(runs []history.Run, days int, now time.Time) int {
	cutoff := history.RetentionCutoff(now, days)
	n := 0
	for _, r := range runs {
		if r.StartedAt.Before(cutoff) {
			n++
		}
	}
	return n
}

// RetentionText is what the question before lowering 保留天数 to days says it deletes: drops runs, or, with drops < 0, the runs that could not be counted.
func RetentionText(m locales.Messages, f format.Format, days, drops int) string {
	if drops < 0 {
		return m.RetentionMessageUncounted(days, f.Trash())
	}
	return m.RetentionMessage(days, drops, f.Trash())
}

// AdjustedSwitch is the note under a switch that Go stored as on instead of what was sent.
func AdjustedSwitch(m locales.Messages, on bool) string {
	if on {
		return m.AdjustedOn()
	}
	return m.AdjustedOff()
}

// RangeText is what a number field shows when its text is not a whole number within r.
func RangeText(m locales.Messages, r app.SettingRange) string { return m.RangeError(r.Min, r.Max) }

// SameList reports whether a and b hold the same paths in the same order.
func SameList(a, b []string) bool { return slices.Equal(a, b) }

// ContainsFold reports whether list holds path, regardless of case, as the settings package compares paths.
func ContainsFold(list []string, path string) bool {
	return slices.ContainsFunc(list, func(p string) bool { return strings.EqualFold(p, path) })
}

// Without returns a new list holding list's paths except path.
func Without(list []string, path string) []string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		if p != path {
			out = append(out, p)
		}
	}
	return out
}

// With returns a new list holding list's paths and then path.
func With(list []string, path string) []string {
	return append(slices.Clone(list), path)
}

// Version is the 关于 section's version line: the version, or that this is a development build.
func Version(m locales.Messages, v string) string {
	if v == "" {
		return m.AboutDevelopmentVersion()
	}
	return m.AboutVersion(v)
}

// UpdateStatusText is the line under the version: what the updater is doing (checking says a check is under way), the version it found, else when it last checked.
func UpdateStatusText(m locales.Messages, f format.Format, st updater.State, checking bool, now time.Time) string {
	switch {
	case st.Phase == updater.PhaseDownloading && st.Total > 0:
		return m.UpdateDownloadingPercent(int(st.Fraction() * 100))
	case st.Phase == updater.PhaseDownloading:
		return m.UpdateDownloading()
	case st.Phase == updater.PhaseInstalling:
		return m.UpdateInstalling()
	case checking:
		return m.Checking()
	case st.Phase == updater.PhaseReady:
		return m.UpdateReady()
	case st.Available.Version != "":
		return m.UpdateFound(st.Available.Version)
	case st.LastCheck.IsZero():
		return m.UpdateNeverChecked()
	}
	return m.UpdateLastChecked(f.Relative(st.LastCheck, now))
}

// SystemName is how a problem report names goos.
func SystemName(goos string) string {
	switch goos {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	}
	return goos
}

// PermissionText is how the 权限 section names a Full Disk Access state.
func PermissionText(m locales.Messages, st maintenance.PermissionState) string {
	switch st {
	case maintenance.PermissionGranted:
		return m.PermissionGranted()
	case maintenance.PermissionDenied:
		return m.PermissionDenied()
	case maintenance.PermissionNotRequired:
		return m.PermissionNotRequired()
	}
	return m.PermissionUnknown()
}

// License is one third-party library or font Spruce ships, for 关于 → 开源许可.
type License struct {
	Name string
	// License is its SPDX licence identifier.
	License string
	// Font marks a bundled font, which the list names as one.
	Font bool
}

// Licenses are the third-party modules linked into the app on macOS or Windows (go list -deps of the app for each target) and the bundled fonts, kept by hand with the dependencies, each with the licences of the code the app links from it: every one is permissive. NSGo is Apache-2.0, and the packages the app links carry Tailwind's palette (MIT), Ebitengine's Kage compiler as MyGo forked it (Apache-2.0 and MIT) and CLDR tables (Unicode-3.0), as its NOTICE says; plist's first licence is BSD-2-Clause with the FreeBSD "views and conclusions" clause, BSD-2-Clause-Views. AI Logo is MIT, and the brand marks in it have the licences that its notices list. The full texts ship in THIRD_PARTY_NOTICES.txt, which nsgo build generates into each package.
var Licenses = []License{
	{Name: "NSGo", License: "Apache-2.0 AND MIT AND Unicode-3.0"},
	{Name: "purego", License: "Apache-2.0"},
	{Name: "gopsutil", License: "BSD-3-Clause"},
	{Name: "go-sysconf", License: "BSD-3-Clause"},
	{Name: "battery", License: "MIT"},
	{Name: "plist", License: "BSD-2-Clause-Views AND BSD-3-Clause"},
	{Name: "wmi", License: "MIT"},
	{Name: "go-ole", License: "MIT"},
	{Name: "go-yaml", License: "MIT AND Apache-2.0"},
	{Name: "Go x/sys", License: "BSD-3-Clause"},
	{Name: "Go x/text", License: "BSD-3-Clause"},
	{Name: "Go x/image", License: "BSD-3-Clause"},
	{Name: "AI Logo", License: "MIT AND CC0-1.0 AND CC-BY-3.0 AND CC-BY-4.0 AND Apache-2.0 AND BSD-3-Clause"},
	{Name: "Inter", License: "OFL-1.1", Font: true},
}
