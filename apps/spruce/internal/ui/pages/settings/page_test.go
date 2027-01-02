package settings_test

import (
	"cmp"
	"context"
	"errors"
	neturl "net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/maintenance"
	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/links"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/settings"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/pages/settings/settingsfake"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
	"spruce/apps/spruce/internal/ui/updates"
)

const (
	wait     = 5 * time.Second
	debounce = 400 * time.Millisecond
	dataDir  = "/Users/me/Library/Application Support/Spruce"
)

type page struct {
	*nsgotest.App
	t      *testing.T
	svc    *settingsfake.Settings
	files  *settingsfake.Files
	fakes  *storefake.Services
	stores *store.Stores
	shown  *core.Signal[bool]
	root   *core.Scope
}

type options struct {
	svc   *settingsfake.Settings
	fakes *storefake.Services
	files *settingsfake.Files
	// goos is the platform the page lays out for; "" is macOS.
	goos string
	// updater is what NSGo's updater knows as the app starts; nil is a development build, which has none.
	updater *core.UpdaterState
	// logs is the folder of the log files; "" has none.
	logs string
	// diagnostics makes the diagnostics export; nil hides its row.
	diagnostics settings.Diagnostics
	// mac runs the page in a macOS environment, where Tab moves the keyboard's focus.
	mac bool
}

// wallClock is the date and time the page reads (core.Scope.WallTime) in these tests.
var wallClock = time.Date(2026, 11, 14, 12, 0, 0, 0, time.Local)

func start(t *testing.T, o options) *page {
	t.Helper()
	if o.svc == nil {
		o.svc = settingsfake.New(dataDir)
	}
	if o.fakes == nil {
		o.fakes = storefake.New(t.TempDir())
	}
	if o.files == nil {
		o.files = &settingsfake.Files{}
	}
	p := &page{t: t, svc: o.svc, files: o.files, fakes: o.fakes}
	opts := []nsgotest.Option{nsgotest.Size(1052, 2600), func(a *nsgotest.App) { a.Clock.SetWallTime(wallClock) }}
	if o.mac {
		opts = append(opts, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	}
	state := core.UpdaterState{Managed: core.UpdaterDevelopment}
	if o.updater != nil {
		// The updater installs packages only on a platform it knows.
		state = *o.updater
		env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}
		if o.goos == "windows" {
			env.OS = core.OSWindows
		}
		opts = append(opts, nsgotest.Environment(env))
	}
	opts = append(opts, nsgotest.UpdaterState(state))
	content := func(cx *core.Scope) core.Node {
		p.stores = storefake.Provide(cx, o.svc.Use(o.fakes.Deps()))
		updates.Provide(cx)
		settings.DepsKey.Provide(cx, settings.Deps{Files: o.files, GOOS: cmp.Or(o.goos, "darwin"), LogsDir: o.logs, Diagnostics: o.diagnostics})
		p.shown, p.root = core.NewSignal(cx, true), cx
		return core.Show{When: p.shown.Get, Then: func(*core.Scope) core.Node { return core.Func(settings.Page) }}
	}
	if o.updater != nil {
		// The updater opens its window only in an app that opens windows; in one that is a single view it asks in an alert.
		p.App = testlang.StartApp(t, func(app *core.Scope) { app.SetMainView(content) }, opts...)
	} else {
		p.App = testlang.Start(t, content, opts...)
	}
	p.WaitFor("id:settings-tab-general", wait)
	return p
}

// tab shows the page's tab (general, tray, auto, cleanup, alerts or about).
func (p *page) tab(name string) {
	p.t.Helper()
	p.Press("id:tab-" + name)
	p.WaitFor("id:settings-tab-"+name, wait)
}

// choose opens the list of the field of row and picks the option with the ID option.
func (p *page) choose(row, option string) {
	p.t.Helper()
	p.Press("id:" + row + "-list")
	p.WaitFor("id:"+option, wait)
	p.Press("id:" + option)
	p.WaitForGone("id:"+option, wait)
}

// updates waits until Update has been called n times and returns the last settings it received.
func (p *page) updates(n int) enginesettings.AppSettings {
	p.t.Helper()
	p.WaitUntil(wait, func() bool { return len(p.svc.Updates()) >= n })
	if got := len(p.svc.Updates()); got != n {
		p.t.Fatalf("Update was called %d times, want %d", got, n)
	}
	last, _ := p.svc.Last()
	return last
}

func (p *page) checked(name string) bool { return p.Find("role:switch " + name).Props.Checked }

// slider is the thumb of the slider named name, which carries its value.
func (p *page) slider(name string) string { return "role:adjustable " + name }

func (p *page) valueText(name string) string { return p.Find(p.slider(name)).Props.Value.Text }

func (p *page) field(id string) string { return p.Find("id:" + id + "-field").Text }

func (p *page) text(id string) string {
	if !p.Exists("id:" + id) {
		return ""
	}
	return p.Find("id:" + id).Text
}

// pick answers the next folder picks with paths, one per pick; "" cancels.
func (p *page) pick(paths ...string) {
	p.PickDirectories = func(r nsgotest.DirectoryPick) []core.Directory {
		if len(paths) == 0 || paths[0] == "" {
			paths = paths[min(1, len(paths)):]
			return nil
		}
		d := core.Directory{Name: paths[0], Path: paths[0]}
		paths = paths[1:]
		return []core.Directory{d}
	}
}

func TestSwitchesSaveTheirOwnFieldAtOnce(t *testing.T) {
	p := start(t, options{})
	p.Press("role:switch 登录时启动 Spruce")
	want := settingsfake.Defaults()
	want.General.LaunchAtLogin = true
	if got := p.updates(1); !equal(got, want) {
		t.Fatalf("update %+v", got)
	}

	p.Press("role:switch 在后台定期检查")
	if got := p.updates(2); !got.General.LaunchAtLogin || got.Background.Enabled || got.General != want.General {
		t.Fatalf("background %+v, general %+v", got.Background, got.General)
	}

	p.Press("role:switch 关闭窗口后继续在菜单栏运行")
	if got := p.updates(3).General; got.KeepInTray || !got.LaunchAtLogin || got.LowDiskAlert {
		t.Fatalf("general %+v", got)
	}

	p.tab("alerts")
	p.Press("role:switch 高 CPU 占用时提醒我")
	if got := p.updates(4).Health; got != (enginesettings.HealthSettings{CPUThreshold: 40, SustainMinutes: 10, Enabled: false}) {
		t.Fatalf("health %+v", got)
	}
	if p.checked("高 CPU 占用时提醒我") {
		t.Error("高 CPU 占用时提醒我 is still on")
	}
}

func TestFollowsChangesFromElsewhereAndShowsWhatGoStored(t *testing.T) {
	svc := settingsfake.New(dataDir)
	p := start(t, options{svc: svc})
	gets := svc.Gets()
	svc.Change(func(s *enginesettings.AppSettings) {
		s.Health.CPUThreshold = 75
		s.General.LaunchAtLogin = true
	})
	p.WaitUntil(wait, func() bool { return p.checked("登录时启动 Spruce") })
	if svc.Gets() != gets+1 {
		t.Errorf("read the settings %d times for one change", svc.Gets()-gets)
	}
	p.tab("alerts")
	if got := p.valueText("提醒阈值"); got != "75%" {
		t.Fatalf("threshold reads %q", got)
	}

	// Go clamps the 25 sent to 20, the minimum: the slider shows what Go stored.
	svc.SetClamp(func(next enginesettings.AppSettings) enginesettings.AppSettings {
		next.Health.CPUThreshold = max(next.Health.CPUThreshold-55, 20)
		return next
	})
	p.AccessibilityAction(p.slider("提醒阈值"), core.ActionIncrement)
	p.Advance(debounce)
	if got := p.updates(1).Health.CPUThreshold; got != 80 {
		t.Fatalf("sent %d", got)
	}
	p.WaitUntil(wait, func() bool { return p.valueText("提醒阈值") == "25%" })
	if got := p.text("cpu-threshold-note"); got != "已调整为 25%" {
		t.Errorf("note %q", got)
	}
}

func TestRefusedSaveShowsTheReasonAndTheStoredValue(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.UpdateErr = errors.New("无法更改「登录时启动」")
	p := start(t, options{svc: svc})
	p.Press("role:switch 登录时启动 Spruce")
	got := p.WaitFor("id:section-background >> id:launch-at-login-error", wait)
	if got.Text != "无法更改「登录时启动」" {
		t.Errorf("error %q", got.Text)
	}
	// The stored settings come back.
	p.WaitUntil(wait, func() bool { return !p.checked("登录时启动 Spruce") })
}

// macOS waiting for the user to allow Spruce in Login Items says where, and 打开登录项 opens it; flipping the switch again takes both away.
func TestLaunchAtLoginWaitingForApproval(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.UpdateErr = app.ErrLoginNeedsApproval
	p := start(t, options{svc: svc})
	if p.Exists("id:open-login-items") {
		t.Fatal("打开登录项 shows before anything failed")
	}
	p.Press("role:switch 登录时启动 Spruce")
	if got := p.WaitFor("id:launch-at-login-error", wait).Text; got != "需要在系统设置 → 通用 → 登录项中允许 Spruce" {
		t.Errorf("error %q", got)
	}
	p.Press("id:open-login-items")
	if len(p.OpenedURLs) != 1 || p.OpenedURLs[0] != "x-apple.systempreferences:com.apple.LoginItems-Settings.extension" {
		t.Errorf("opened %q", p.OpenedURLs)
	}
	p.WaitUntil(wait, func() bool { return !p.checked("登录时启动 Spruce") })
	svc.SetUpdateErr(nil)
	p.Press("role:switch 登录时启动 Spruce")
	p.WaitForGone("id:open-login-items", wait)
	p.WaitForGone("id:launch-at-login-error", wait)
}

// What the user allows in System Settings is not announced: as Spruce comes back to the front the page reads the settings again, and the switch is on with nothing left to fix.
func TestLaunchAtLoginAllowedInSystemSettings(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.UpdateErr = app.ErrLoginNeedsApproval
	p := start(t, options{svc: svc})
	p.Press("role:switch 登录时启动 Spruce")
	p.WaitFor("id:open-login-items", wait)
	p.Press("id:open-login-items")
	p.SetEnvironment(core.Environment{Locale: "zh-Hans", Lifecycle: core.LifecycleInactive})
	svc.SetSystem(func(v *enginesettings.AppSettings) { v.General.LaunchAtLogin = true })
	p.SetEnvironment(core.Environment{Locale: "zh-Hans", Lifecycle: core.LifecycleActive})
	p.WaitUntil(wait, func() bool { return p.checked("登录时启动 Spruce") })
	p.WaitForGone("id:launch-at-login-error", wait)
	p.WaitForGone("id:open-login-items", wait)
	if n := len(svc.Updates()); n != 1 {
		t.Errorf("saved %d times, want only the refused one", n)
	}
}

// A switch Go stored the other way says so in words.
func TestAdjustedSwitchSaysOnOrOff(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.Clamp = func(next enginesettings.AppSettings) enginesettings.AppSettings {
		next.Background.Enabled = true
		return next
	}
	p := start(t, options{svc: svc})
	p.Press("role:switch 在后台定期检查")
	if got := p.WaitFor("id:background-check-note", wait).Text; got != "已调整为开启" {
		t.Errorf("note %q", got)
	}
}

func TestOnlyTheLatestSaveCounts(t *testing.T) {
	svc := settingsfake.New(dataDir)
	off, on := make(chan struct{}), make(chan struct{})
	svc.Wait = func(next enginesettings.AppSettings) {
		if next.Background.Enabled {
			<-on
		} else {
			<-off
		}
	}
	svc.Fail = func(next enginesettings.AppSettings) error {
		if !next.Background.Enabled {
			return errors.New("无法保存设置，详情已记录到日志")
		}
		return nil
	}
	p := start(t, options{svc: svc})
	p.Press("role:switch 在后台定期检查")
	p.Press("role:switch 在后台定期检查")
	// The newer save waits until the older one has answered.
	p.WaitUntil(wait, func() bool { return len(svc.Updates()) == 1 })
	if !p.checked("在后台定期检查") {
		t.Fatal("the switch does not show the latest change")
	}
	// The older save fails: neither its error nor its value shows, and then the newer one goes out.
	close(off)
	p.WaitUntil(wait, func() bool { return len(svc.Updates()) == 2 })
	if p.Exists("id:background-check-error") {
		t.Fatalf("the older save's error shows: %q", p.text("background-check-error"))
	}
	if !p.checked("在后台定期检查") {
		t.Fatal("the older save's value shows")
	}
	close(on)
	p.WaitUntil(wait, func() bool { return svc.Answered() == 2 })
	p.Settle()
	if p.Exists("id:background-check-error") || !p.checked("在后台定期检查") {
		t.Fatalf("after the newer answer: error %v, checked %v", p.Exists("id:background-check-error"), p.checked("在后台定期检查"))
	}
	if last, _ := svc.Last(); !last.Background.Enabled || !svc.Get().Background.Enabled {
		t.Error("the newer save is not what was stored")
	}
}

func TestSlidersSaveOnceTheUserStops(t *testing.T) {
	p := start(t, options{})
	p.tab("alerts")
	v := p.Find(p.slider("提醒阈值")).Props.Value
	if v.Min != 20 || v.Max != 400 || v.Text != "40%" {
		t.Fatalf("threshold %+v", v)
	}
	p.AccessibilityAction(p.slider("提醒阈值"), core.ActionIncrement)
	p.AccessibilityAction(p.slider("提醒阈值"), core.ActionIncrement)
	if got := p.valueText("提醒阈值"); got != "50%" {
		t.Errorf("threshold reads %q", got)
	}
	p.Find("id:cpu-threshold >> text:50%")
	p.Advance(debounce - time.Millisecond)
	p.Settle()
	if n := len(p.svc.Updates()); n != 0 {
		t.Fatalf("saved %d times before the user stopped", n)
	}
	p.Advance(time.Millisecond)
	if got := p.updates(1).Health; got != (enginesettings.HealthSettings{CPUThreshold: 50, SustainMinutes: 10, Enabled: true}) {
		t.Fatalf("health %+v", got)
	}

	s := p.Find(p.slider("持续时间")).Props.Value
	if s.Min != 1 || s.Max != 120 {
		t.Fatalf("sustain %+v", s)
	}
	for range 7 {
		p.AccessibilityAction(p.slider("持续时间"), core.ActionDecrement)
	}
	p.Advance(debounce)
	if got := p.updates(2).Health; got != (enginesettings.HealthSettings{CPUThreshold: 50, SustainMinutes: 3, Enabled: true}) {
		t.Fatalf("health %+v", got)
	}
	if got := p.valueText("持续时间"); got != "3 分钟" {
		t.Errorf("sustain reads %q", got)
	}
}

// A threshold is off while its alert is: 提醒阈值 under 空间不足时提醒我, and the CPU sliders under 高 CPU 占用时提醒我.
func TestThresholdsFollowTheirAlert(t *testing.T) {
	p := start(t, options{})
	p.tab("alerts")
	if p.Enabled("id:low-disk-threshold-field") {
		t.Error("提醒阈值 is on while 空间不足时提醒我 is off")
	}
	p.Press("role:switch 空间不足时提醒我")
	p.WaitUntil(wait, func() bool { return p.Enabled("id:low-disk-threshold-field") })

	for _, name := range []string{"提醒阈值", "持续时间"} {
		if !p.Enabled(p.slider(name)) {
			t.Errorf("%s is off while the alert is on", name)
		}
	}
	p.Press("role:switch 高 CPU 占用时提醒我")
	p.WaitUntil(wait, func() bool { return !p.Enabled(p.slider("提醒阈值")) && !p.Enabled(p.slider("持续时间")) })
}

func TestClampedValueSaysSo(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.Clamp = func(next enginesettings.AppSettings) enginesettings.AppSettings {
		next.Health.CPUThreshold = 400
		return next
	}
	p := start(t, options{svc: svc})
	p.tab("alerts")
	p.AccessibilityAction(p.slider("提醒阈值"), core.ActionIncrement)
	p.Advance(debounce)
	note := p.WaitFor("id:section-health >> id:cpu-threshold-note", wait)
	if note.Text != "已调整为 400%" {
		t.Errorf("note %q", note.Text)
	}
	if got := p.valueText("提醒阈值"); got != "400%" {
		t.Errorf("threshold reads %q", got)
	}
}

func TestNumbersAreValidatedBeforeTheyAreSaved(t *testing.T) {
	p := start(t, options{})
	if got := p.field("retention-days"); got != "180" {
		t.Fatalf("retention shows %q", got)
	}
	p.Clear("id:retention-days-field")
	p.Type("id:retention-days-field", "3天")
	if got := p.text("retention-days-error"); got != "请输入 7 到 3650 之间的整数" {
		t.Errorf("error %q", got)
	}
	if !p.Find("id:retention-days-field").Props.Invalid {
		t.Error("the field is not marked invalid")
	}
	p.Clear("id:retention-days-field")
	p.Type("id:retention-days-field", "30")
	if p.Exists("id:retention-days-error") {
		t.Errorf("error %q stays", p.text("retention-days-error"))
	}
	// 保留天数 waits for Return; with no record older than 30 days it saves without asking.
	p.Advance(debounce)
	p.Settle()
	if n := len(p.svc.Updates()); n != 0 {
		t.Fatalf("保留天数 saved %d times before Return", n)
	}
	p.Submit("id:retention-days-field")
	if p.Exists("id:retention-dialog") {
		t.Error("asks although no record is deleted")
	}
	want := settingsfake.Defaults()
	want.History.RetentionDays = 30
	if got := p.updates(1); !equal(got, want) {
		t.Fatalf("update %+v", got)
	}

	// Leaving the field saves at once.
	p.tab("cleanup")
	p.Clear("id:large-file-min-field")
	p.Type("id:large-file-min-field", "2000")
	p.Focus("id:dev-artifact-min-age-field")
	if got := p.updates(2).Cleanup.LargeFileMinMB; got != 2000 {
		t.Fatalf("large files %d", got)
	}
	if got := p.field("large-file-min"); got != "2000" {
		t.Errorf("large files shows %q", got)
	}

	p.Clear("id:dev-artifact-min-age-field")
	p.Type("id:dev-artifact-min-age-field", "0")
	p.Advance(debounce)
	got := p.updates(3)
	if got.Cleanup.DevArtifactMinAgeDays != 0 || got.Cleanup.LargeFileMinMB != 2000 || got.History.RetentionDays != 30 {
		t.Fatalf("cleanup %+v history %+v", got.Cleanup, got.History)
	}
}

// A number that turns invalid on its way to another (500 → 50 → 5) drops the save it scheduled: 50 is never saved.
func TestASlipOnTheWayIsNotSaved(t *testing.T) {
	p := start(t, options{})
	p.tab("cleanup")
	p.Clear("id:large-file-min-field")
	p.Type("id:large-file-min-field", "50")
	p.Clear("id:large-file-min-field")
	p.Type("id:large-file-min-field", "5")
	p.Advance(debounce)
	p.Settle()
	if n := len(p.svc.Updates()); n != 0 {
		t.Fatalf("saved %d times: %+v", n, p.svc.Updates())
	}
	p.Focus("id:dev-artifact-min-age-field")
	p.Advance(debounce)
	p.Settle()
	if n := len(p.svc.Updates()); n != 0 {
		t.Fatalf("saved %d times on blur", n)
	}
	if got := p.field("large-file-min"); got != "5" {
		t.Errorf("large files shows %q", got)
	}
}

func TestInvalidTextIsNotSavedOnBlur(t *testing.T) {
	p := start(t, options{})
	p.Clear("id:retention-days-field")
	p.Type("id:retention-days-field", "5")
	p.Key("Tab")
	p.Advance(debounce)
	p.Settle()
	if n := len(p.svc.Updates()); n != 0 {
		t.Fatalf("saved %d times", n)
	}
	if got := p.field("retention-days"); got != "5" {
		t.Errorf("retention shows %q", got)
	}
	p.Find("id:retention-days-error")
}

func TestLeavingThePageSendsThePendingSave(t *testing.T) {
	p := start(t, options{})
	p.tab("cleanup")
	p.Clear("id:large-file-min-field")
	p.Type("id:large-file-min-field", "900")
	p.Post(func() { p.shown.Set(false) })
	p.WaitForGone("id:settings-page", wait)
	if got := p.updates(1).Cleanup.LargeFileMinMB; got != 900 {
		t.Fatalf("large files %d", got)
	}
}

// Another tab is another part of the page: a save still waiting goes out as its tab goes.
func TestSwitchingTabsSendsThePendingSave(t *testing.T) {
	p := start(t, options{})
	p.tab("cleanup")
	p.Clear("id:large-file-min-field")
	p.Type("id:large-file-min-field", "900")
	p.tab("about")
	if got := p.updates(1).Cleanup.LargeFileMinMB; got != 900 {
		t.Fatalf("large files %d", got)
	}
}

// More days are saved on Return without a question.
func TestLongerRetentionSavesOnReturn(t *testing.T) {
	p := start(t, options{})
	p.Clear("id:retention-days-field")
	p.Type("id:retention-days-field", "365")
	p.Advance(debounce)
	p.Settle()
	if n := len(p.svc.Updates()); n != 0 {
		t.Fatalf("saved %d times while typing", n)
	}
	p.Submit("id:retention-days-field")
	if got := p.updates(1).History.RetentionDays; got != 365 {
		t.Fatalf("retention %d", got)
	}
	if p.Exists("id:retention-dialog") {
		t.Error("asks before keeping more")
	}
}

// A click on another tab or page does not take the focus, so nothing submits 保留天数: more days still typed are saved as the field goes, since they delete nothing; fewer are dropped rather than deleting records without asking.
func TestRetentionLeftTypedIsSavedOnlyWhenItKeepsMore(t *testing.T) {
	p := start(t, options{})
	p.Clear("id:retention-days-field")
	p.Type("id:retention-days-field", "365")
	p.tab("about")
	if got := p.updates(1).History.RetentionDays; got != 365 {
		t.Fatalf("retention %d", got)
	}

	p.tab("general")
	p.Clear("id:retention-days-field")
	p.Type("id:retention-days-field", "30")
	p.Post(func() { p.shown.Set(false) })
	p.WaitForGone("id:settings-page", wait)
	p.Settle()
	if n := len(p.svc.Updates()); n != 1 {
		t.Fatalf("saved %d times, want 1", n)
	}
}

// Fewer days that would delete records ask first, saying how many; 取消 shows the stored value again, 删除记录 saves.
func TestShorterRetentionAsksFirst(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	day := 24 * time.Hour
	fakes.Runs = []history.Run{
		{ID: "a", Kind: history.KindSmartScan, StartedAt: wallClock.Add(-10 * day)},
		{ID: "b", Kind: history.KindSmartScan, StartedAt: wallClock.Add(-40 * day)},
		{ID: "c", Kind: history.KindMaintenance, StartedAt: wallClock.Add(-100 * day)},
	}
	p := start(t, options{fakes: fakes, mac: true})
	p.tab("general")
	p.Clear("id:retention-days-field")
	p.Type("id:retention-days-field", "30")
	p.Submit("id:retention-days-field")
	p.WaitFor("id:retention-dialog", wait)
	want := "只保留最近 30 天，更早的 2 条操作记录会立即删除，无法恢复。这些记录中移到" + format.In("zh-Hans").Trash() + "的项目也不能再在操作历史里放回原处。"
	if got := p.text("retention-message"); got != want {
		t.Errorf("message %q", got)
	}
	p.Press("id:retention-dialog >> id:confirm-cancel")
	p.WaitForGone("id:retention-dialog", wait)
	if got := p.field("retention-days"); got != "180" {
		t.Errorf("after 取消 the field shows %q", got)
	}
	// The keyboard goes back to the field it came from.
	p.WaitUntil(wait, func() bool { return p.Find("id:retention-days-field").Focused })
	p.Settle()
	if n := len(p.svc.Updates()); n != 0 {
		t.Fatalf("saved %d times after 取消", n)
	}

	// Leaving the field asks as Return does.
	p.Clear("id:retention-days-field")
	p.Type("id:retention-days-field", "30")
	p.Key("Tab")
	p.WaitFor("id:retention-dialog", wait)
	p.Press("id:retention-dialog >> id:confirm-ok")
	if got := p.updates(1).History.RetentionDays; got != 30 {
		t.Fatalf("retention %d", got)
	}
	p.WaitForGone("id:retention-dialog", wait)
	if got := p.field("retention-days"); got != "30" {
		t.Errorf("field shows %q", got)
	}
}

func TestFolderPickerAddsRefusesDuplicatesIgnoresCancelAndRemoves(t *testing.T) {
	p := start(t, options{})
	p.tab("cleanup")
	p.Find("id:exclusions-list >> text:\"/Users/me/Keep\"")
	p.pick("/Users/me/Movies", "/users/ME/keep", "")

	p.Press("id:exclusions-add")
	if got := p.updates(1).Cleanup.Exclusions; !slices.Equal(got, []string{"/Users/me/Keep", "/Users/me/Movies"}) {
		t.Fatalf("exclusions %v", got)
	}
	p.WaitFor("id:exclusions-list >> text:\"/Users/me/Movies\"", wait)

	p.Press("id:exclusions-add")
	if got := p.WaitFor("id:exclusions-error", wait).Text; got != "这个文件夹已经在列表中了" {
		t.Errorf("error %q", got)
	}

	p.Press("id:exclusions-add")
	p.WaitUntil(wait, func() bool { return len(p.DirectoryPicks) == 3 })
	p.Settle()
	if n := len(p.svc.Updates()); n != 1 {
		t.Fatalf("Update was called %d times", n)
	}
	if p.Exists("id:exclusions-error") {
		t.Error("the duplicate's error stays after another pick")
	}

	p.Press("id:exclusions-list >> role:button 移除 /Users/me/Keep")
	if got := p.updates(2).Cleanup.Exclusions; !slices.Equal(got, []string{"/Users/me/Movies"}) {
		t.Fatalf("exclusions %v", got)
	}
	p.WaitForGone("id:exclusions-list >> text:\"/Users/me/Keep\"", wait)
}

func TestFolderListsWriteTheirOwnFieldAndStopAtTheMaximum(t *testing.T) {
	p := start(t, options{})
	p.tab("cleanup")
	p.pick("/Users/me/code", "/Volumes/Data/Installers")
	p.Press("id:dev-project-roots-add")
	got := p.updates(1)
	if !slices.Equal(got.Cleanup.DevProjectRoots, []string{"/Users/me/Projects", "/Users/me/code"}) ||
		!slices.Equal(got.Cleanup.Exclusions, []string{"/Users/me/Keep"}) {
		t.Fatalf("cleanup %+v", got.Cleanup)
	}

	p.Press("id:installer-roots-add")
	if got := p.updates(2).Cleanup.InstallerRoots; len(got) != 3 {
		t.Fatalf("installers %v", got)
	}
	// MaxPaths is 3 in these limits.
	p.WaitUntil(wait, func() bool { return !p.Enabled("id:installer-roots-add") })
	if got := p.text("installer-roots-note"); got != "最多 3 项" {
		t.Errorf("note %q", got)
	}
}

func TestEmptyFolderList(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.Stored.Cleanup.Exclusions = nil
	p := start(t, options{svc: svc})
	p.tab("cleanup")
	p.Find("id:exclusions-list >> text:还没有添加文件夹")
}

func TestClearHistoryAfterConfirming(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Runs = []history.Run{{ID: "1", Kind: history.KindMaintenance}}
	p := start(t, options{fakes: fakes})
	p.tab("general")
	gen := p.stores.History.Generation()
	p.Press("id:clear-history-button")
	p.WaitFor("id:clear-dialog", wait)
	p.Find("id:clear-dialog >> text:清空操作历史？")
	p.Press("id:confirm-ok")
	p.WaitForGone("id:clear-dialog", wait)
	if runs, _ := fakes.Deps().History.List(10); len(runs) != 0 {
		t.Errorf("runs %v", runs)
	}
	if p.stores.History.Generation() == gen {
		t.Error("the history's generation did not change")
	}
}

func TestClearHistoryCancel(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Runs = []history.Run{{ID: "1", Kind: history.KindMaintenance}}
	p := start(t, options{fakes: fakes})
	p.tab("general")
	p.Press("id:clear-history-button")
	p.WaitFor("id:clear-dialog", wait)
	p.Press("id:confirm-cancel")
	p.WaitForGone("id:clear-dialog", wait)
	if runs, _ := fakes.Deps().History.List(10); len(runs) != 1 {
		t.Errorf("runs %v", runs)
	}
}

// Escape while the history is being cleared does nothing; a failure then shows in the dialog, which stays.
func TestEscapeWhileClearingKeepsTheDialog(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Runs = []history.Run{{ID: "1", Kind: history.KindMaintenance}}
	fakes.ClearErr = errors.New("无法清空操作历史，详情已记录到日志")
	release := make(chan struct{})
	fakes.ClearRelease = release
	p := start(t, options{fakes: fakes})
	p.tab("general")
	p.Press("id:clear-history-button")
	p.WaitFor("id:clear-dialog", wait)
	p.Press("id:confirm-ok")
	p.WaitUntil(wait, func() bool { return p.Find("id:confirm-ok").Props.Disabled })
	p.Key("Escape")
	p.Settle()
	if !p.Exists("id:clear-dialog") || !p.stores.Block.Blocked() {
		t.Fatalf("after Escape: dialog %v, shell blocked %v", p.Exists("id:clear-dialog"), p.stores.Block.Blocked())
	}
	close(release)
	if got := p.WaitFor("id:clear-error", wait).Text; got != "无法清空操作历史，详情已记录到日志" {
		t.Errorf("error %q", got)
	}
	p.Find("id:clear-dialog")
	// Idle again, Escape is 取消.
	p.Key("Escape")
	p.WaitForGone("id:clear-dialog", wait)
	if p.stores.Block.Blocked() {
		t.Error("the shell stays blocked")
	}
}

func TestFullDiskAccessGuide(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Permission = maintenance.PermissionDenied
	p := start(t, options{fakes: fakes})
	p.WaitFor("id:section-permissions >> text:未授权", wait)
	p.Find("id:section-permissions >> text:/Safari 和邮件的数据库、读取" + format.In("zh-Hans").Trash() + "和查找部分应用的残留文件/")
	p.Press("id:section-permissions >> id:grant-full-disk-access")
	p.WaitFor("id:section-permissions >> text:已授权", wait)
	p.WaitForGone("id:grant-full-disk-access", wait)
	if _, guides := fakes.Counts(); guides != 1 {
		t.Errorf("guides %d", guides)
	}
}

// Turned on while macOS still refuses the running app: the section says so, and the button restarts the app instead of guiding again.
func TestFullDiskAccessNeedsRestart(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Permission, fakes.Guided, fakes.NeedsRestart = maintenance.PermissionDenied, maintenance.PermissionDenied, true
	p := start(t, options{fakes: fakes, mac: true})
	p.WaitFor("id:section-permissions >> text:未授权", wait)
	p.Press("id:grant-full-disk-access")
	p.WaitFor("id:section-permissions >> text:重新打开后生效", wait)
	p.WaitFor("id:grant-full-disk-access >> text:重新打开 Spruce", wait)
	p.Press("id:grant-full-disk-access")
	if _, guides := fakes.Counts(); guides != 1 || p.Restarts != 1 {
		t.Errorf("%d guides and %d restarts, want 1 each", guides, p.Restarts)
	}
}

// Until the first check answers the section says 正在检查… and offers no guide; it reads the state again each time the page opens, since it changes in System Settings.
func TestFullDiskAccessIsCheckedAsThePageOpens(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Permission = maintenance.PermissionDenied
	release := make(chan struct{})
	fakes.CheckRelease = release
	p := start(t, options{fakes: fakes})
	p.Find("id:section-permissions >> text:正在检查…")
	if p.Exists("id:grant-full-disk-access") {
		t.Error("去授权 offered before the first check answered")
	}
	close(release)
	p.WaitFor("id:section-permissions >> text:未授权", wait)
	p.WaitFor("id:grant-full-disk-access", wait)

	// Granted in System Settings while the app runs: the page shows it as it opens again.
	fakes.SetPermission(maintenance.PermissionGranted)
	p.Post(func() { p.shown.Set(false) })
	p.WaitForGone("id:settings-page", wait)
	p.Post(func() { p.shown.Set(true) })
	p.WaitFor("id:section-permissions >> text:已授权", wait)
	p.WaitForGone("id:grant-full-disk-access", wait)
}

func TestFullDiskAccessGuideFailure(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Permission = maintenance.PermissionDenied
	fakes.GuideErr = errors.New("open")
	p := start(t, options{fakes: fakes})
	p.WaitFor("id:section-permissions >> text:未授权", wait)
	p.Press("id:grant-full-disk-access")
	if got := p.WaitFor("id:full-disk-access-error", wait).Text; got != "无法打开系统设置" {
		t.Errorf("error %q", got)
	}
}

func TestNoPermissionsSectionWhereNotRequired(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Permission = maintenance.PermissionNotRequired
	p := start(t, options{fakes: fakes})
	p.WaitForGone("id:section-permissions", wait)
	p.Find("role:switch 在后台定期检查")
}

func TestAboutShowsTheVersionAndRevealsTheDataFolder(t *testing.T) {
	p := start(t, options{})
	p.Find("role:header 设置")
	p.tab("about")
	p.Find("id:section-about >> text:版本 0.1.0")
	p.Find("id:section-about >> text:\"" + dataDir + "\"")
	p.Press("id:reveal-data-dir")
	p.WaitUntil(wait, func() bool { return len(p.files.Revealed()) == 1 })
	if got := p.files.Revealed(); got[0] != dataDir {
		t.Errorf("revealed %v", got)
	}
}

func TestRevealFailureShows(t *testing.T) {
	files := &settingsfake.Files{RevealErr: errors.New("这个项目已经不存在了")}
	p := start(t, options{files: files})
	p.tab("about")
	p.Press("id:reveal-data-dir")
	if got := p.WaitFor("id:data-dir-error", wait).Text; got != "这个项目已经不存在了" {
		t.Errorf("error %q", got)
	}
}

func TestDevelopmentBuild(t *testing.T) {
	svc := settingsfake.New("")
	svc.AboutInfo.Version = ""
	p := start(t, options{svc: svc})
	p.tab("about")
	p.Find("id:section-about >> text:版本 开发版")
	if p.Enabled("id:reveal-data-dir") {
		t.Error("reveal is enabled without a data folder")
	}
}

// selfManaged is a released build that installs its updates, with the switches as nsgo.yaml's updates.automatic: false leaves them.
var selfManaged = &core.UpdaterState{Managed: core.UpdaterSelf, ReadsManifest: true}

func newerRelease(bool) core.UpdateCheck {
	return core.UpdateCheck{App: "Spruce", Current: "0.1.0", Version: "0.5.0", URL: links.Release("0.5.0"), Download: "https://example.com/spruce-0.5.0.dmg", Size: 1000,
		Releases: []core.UpdateRelease{{Version: "0.5.0", Page: links.Release("0.5.0"), Notes: []core.UpdateNotes{{Text: "- Faster"}}}}}
}

// status is the line under the version.
func (p *page) status(want string) {
	p.t.Helper()
	p.WaitFor("id:updates >> text:"+want, wait)
}

// Without the updater only 检查更新… shows, and opens the newest release's page.
func TestAboutWithoutAnUpdater(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		p := start(t, options{goos: goos})
		p.tab("about")
		for _, gone := range []string{"id:auto-check", "id:auto-download", "id:install-update", "text:还没有检查过"} {
			if p.Exists(gone) {
				t.Errorf("%s: %s shows without an updater", goos, gone)
			}
		}
		p.Press("id:check-updates")
		if !slices.Equal(p.OpenedURLs, []string{links.LatestRelease}) || len(p.UpdateChecks) != 0 {
			t.Errorf("%s: opened %q, checks %v", goos, p.OpenedURLs, p.UpdateChecks)
		}
	}
}

// Both switches are off at first, the downloads' disabled until the checks are on, and both choices last beyond the page and are not settings.json's.
func TestUpdateSwitchesStartOffAndLast(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			p := start(t, options{goos: goos, updater: selfManaged})
			p.tab("about")
			p.status("还没有检查过")
			if p.checked("自动检查更新") || p.checked("自动下载并在退出时安装") || len(p.UpdateChecks) != 0 {
				t.Fatalf("a switch starts on, or a check ran: %v", p.UpdateChecks)
			}
			if p.Enabled("id:auto-download-switch") {
				t.Error("the downloads can be turned on without the checks")
			}
			p.Press("role:switch 自动检查更新")
			p.Press("role:switch 自动下载并在退出时安装")
			p.tab("general")
			p.tab("about")
			if !p.checked("自动检查更新") || !p.checked("自动下载并在退出时安装") {
				t.Error("a choice went with the page")
			}
			if n := len(p.svc.Updates()); n != 0 {
				t.Errorf("saved %d settings", n)
			}

			p.Press("role:switch 自动检查更新")
			if p.checked("自动检查更新") || p.Enabled("id:auto-download-switch") {
				t.Error("turning the checks off leaves the downloads on offer")
			}
		})
	}
}

// A copy that opens the new version's page downloads nothing.
func TestNoDownloadSwitchForACopyThatOpensThePage(t *testing.T) {
	p := start(t, options{updater: &core.UpdaterState{Managed: core.UpdaterPage, ReadsManifest: true}})
	p.tab("about")
	p.Find("id:auto-check")
	if p.Exists("id:auto-download") {
		t.Error("自动下载并在退出时安装 shows")
	}
}

// 检查更新… checks with the automatic checks off, says so while it runs, and then when it last did.
func TestCheckForUpdatesFromAbout(t *testing.T) {
	p := start(t, options{updater: selfManaged})
	p.tab("about")
	p.HoldUpdates = true
	p.Press("id:check-updates")
	p.status("正在检查…")
	if p.Enabled("id:check-updates") {
		t.Error("检查更新… can be pressed while a check runs")
	}
	p.AnswerUpdate(core.UpdateCheck{Shown: true})
	p.status("还没有检查过")
	p.HoldUpdates = false
	p.Update = func(bool) core.UpdateCheck { return core.UpdateCheck{App: "Spruce", Current: "0.1.0"} }
	p.Press("id:check-updates")
	p.status("上次检查：刚刚")
	if !slices.Equal(p.UpdateChecks, []bool{false, false}) || p.checked("自动检查更新") {
		t.Errorf("checks %v", p.UpdateChecks)
	}
	testlang.UpdateWindow(t, p.App).Find("id:updater.button.ok")
}

// An update the user accepts shows its progress, and one that is ready 重新启动并更新, which installs it and restarts; a failure offers the release's page and leaves it ready.
func TestUpdateDownloadInstallAndFailure(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			p := start(t, options{goos: goos, updater: selfManaged})
			p.tab("about")
			p.Update = newerRelease
			finish := make(chan error)
			p.DownloadUpdate = func(_ context.Context, _ core.UpdateCheck, progress func(loaded, total int64)) error {
				progress(420, 1000)
				return <-finish
			}
			failing := true
			p.InstallPackage = func(string) error {
				if failing {
					return errors.New("not writable")
				}
				return nil
			}
			p.Press("id:check-updates")
			p.status("发现新版本 0.5.0")
			if p.Exists("id:install-update") {
				t.Error("重新启动并更新 shows before the update is here")
			}
			// 更新… takes the place of 检查更新… and brings the window back once it was closed.
			testlang.UpdateWindow(t, p.App).Press("id:updater.button.remind")
			if p.Exists("id:check-updates") {
				t.Error("检查更新… shows beside 更新…")
			}
			p.Advance(time.Second)
			p.Press("id:show-update")
			testlang.UpdateWindow(t, p.App).Press("id:updater.button.install")
			p.status("正在下载 42%")
			if !p.Exists("id:update-meter") {
				t.Error("no bar shows how far the download is")
			}
			if p.Enabled("id:check-updates") {
				t.Error("检查更新… can be pressed during a download")
			}
			// NSGo installs what the user accepted at once: its failure shows in NSGo's own window, and the update stays ready.
			finish <- nil
			p.status("更新已就绪")
			if p.Exists("id:update-meter") {
				t.Error("the bar stays once the update is here")
			}
			failed := testlang.UpdateWindow(t, p.App)
			failed.WaitFor("id:updater.button.open", wait)
			failed.Press("id:updater.button.later")

			p.Press("id:install-update")
			if got := p.WaitFor("id:updates-error", wait).Text; got != "更新没有安装成功，请到下载页面手动更新" {
				t.Errorf("error %q", got)
			}
			// The failure stays for a user who was on another tab when it came.
			p.tab("general")
			p.tab("about")
			p.WaitFor("id:updates-error", wait)
			p.Press("id:open-release-page")
			if !slices.Equal(p.OpenedURLs, []string{links.Release("0.5.0")}) || p.Restarts != 0 {
				t.Errorf("opened %q, restarts %d", p.OpenedURLs, p.Restarts)
			}

			// Checking again leaves the failure behind, and finds the update still ready.
			p.Advance(time.Second)
			p.Press("id:check-updates")
			p.WaitForGone("id:updates-error", wait)
			p.WaitForGone("id:open-release-page", wait)
			testlang.UpdateWindow(t, p.App).Press("id:updater.button.remind")
			p.status("更新已就绪")

			failing = false
			p.Press("id:install-update")
			p.WaitUntil(wait, func() bool { return p.Restarts == 1 })
		})
	}
}

func TestUpdateStatusText(t *testing.T) {
	last := wallClock.Add(-3 * time.Hour)
	found := updater.Release{Version: "0.5.0"}
	for _, c := range []struct {
		st       updater.State
		checking bool
		want     string
	}{
		{updater.State{}, false, "还没有检查过"},
		{updater.State{LastCheck: last}, false, "上次检查：3小时前"},
		{updater.State{LastCheck: last, Available: found}, false, "发现新版本 0.5.0"},
		{updater.State{LastCheck: last, Available: found}, true, "正在检查…"},
		{updater.State{Available: found, Phase: updater.PhaseDownloading}, false, "正在下载"},
		{updater.State{Available: found, Phase: updater.PhaseDownloading, Loaded: 999, Total: 1000}, false, "正在下载 99%"},
		{updater.State{Available: found, Phase: updater.PhaseInstalling, Loaded: 1000, Total: 1000}, false, "正在安装"},
		{updater.State{Available: found, Phase: updater.PhaseReady}, false, "更新已就绪"},
	} {
		if got := settings.UpdateStatusText(locales.In("zh-Hans"), format.In("zh-Hans"), c.st, c.checking, wallClock); got != c.want {
			t.Errorf("%+v, checking %v: %q, want %q", c.st, c.checking, got, c.want)
		}
	}
}

// The links open the website, this version's notes and a report that names the version, the system and nothing of the user's; a browser that does not open is said.
func TestAboutLinks(t *testing.T) {
	for goos, system := range map[string]string{"darwin": "macOS", "windows": "Windows"} {
		p := start(t, options{goos: goos, logs: dataDir + "/logs"})
		p.tab("about")
		p.Press("id:link-site")
		p.Press("id:link-release-notes")
		p.Press("id:link-new-issue")
		if len(p.OpenedURLs) != 3 || p.OpenedURLs[0] != links.Site || p.OpenedURLs[1] != links.Release("0.1.0") || !strings.HasPrefix(p.OpenedURLs[2], links.Issues+"/new?") {
			t.Fatalf("%s: opened %q", goos, p.OpenedURLs)
		}
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		for _, opened := range p.OpenedURLs {
			plain, err := neturl.QueryUnescape(opened)
			if err != nil {
				t.Fatal(err)
			}
			for _, private := range []string{dataDir, "/Users/", home} {
				if strings.Contains(plain, private) {
					t.Errorf("%s: %q holds %q", goos, plain, private)
				}
			}
		}
		if plain, _ := neturl.QueryUnescape(p.OpenedURLs[2]); !strings.Contains(plain, "Version: 0.1.0") || !strings.Contains(plain, "OS: "+system) {
			t.Errorf("%s: the report says %q", goos, plain)
		}
		p.OpenURL = func(string) bool { return false }
		p.Press("id:link-site")
		if got := p.WaitFor("id:about-links-error", wait).Text; got != "无法打开浏览器" {
			t.Errorf("%s: error %q", goos, got)
		}
	}
}

func TestLogsRow(t *testing.T) {
	p := start(t, options{})
	p.tab("about")
	if p.Exists("id:logs-dir") {
		t.Error("日志 shows without a folder")
	}
	p = start(t, options{logs: dataDir + "/logs"})
	p.tab("about")
	p.Press("id:reveal-logs-dir")
	p.WaitUntil(wait, func() bool { return slices.Equal(p.files.Revealed(), []string{dataDir + "/logs"}) })
}

// 开源许可 opens the libraries with their licences in every build, over the full texts nsgo build collected.
func TestLicenceTexts(t *testing.T) {
	p := start(t, options{})
	p.tab("about")
	if p.Exists("id:license-list") {
		t.Error("the libraries show before 开源许可 is pressed")
	}
	p.Press("id:show-notices")
	p.WaitFor("id:license-list", wait)
	for _, l := range settings.Licenses {
		p.Find("id:license-list >> text:" + l.Name)
		if len(p.Query("id:license-list >> text:"+l.License)) == 0 {
			t.Errorf("%s has no licence", l.Name)
		}
	}
	core.SetBundledThirdPartyNotices("Third-party notices\n\nNSGo\nApache License\n")
	defer core.SetBundledThirdPartyNotices("")
	p = start(t, options{})
	p.tab("about")
	p.Press("id:show-notices")
	p.WaitFor("id:notices-dialog >> id:notices-text", wait)
	p.Find("id:notices-text >> text:Third-party notices")
	p.Press("id:notices-close")
	p.WaitForGone("id:notices-dialog", wait)
	p.Press("id:show-notices")
	p.WaitFor("id:notices-dialog", wait)
	p.Key("Escape")
	p.WaitForGone("id:notices-dialog", wait)
}

// 恢复默认设置 turns the automatic checks on and the downloads off once the settings are reset, and leaves them when that failed.
func TestResetRestoresAutomaticUpdates(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.ResetErr = errors.New("无法恢复默认设置，详情已记录到日志")
	p := start(t, options{svc: svc, updater: selfManaged})
	p.tab("about")
	p.Press("role:switch 自动检查更新")
	p.Press("role:switch 自动下载并在退出时安装")
	p.Press("role:switch 自动检查更新")
	reset := func() {
		p.tab("general")
		p.Press("id:reset")
		p.WaitFor("id:reset-dialog", wait)
		p.Press("id:confirm-ok")
	}
	reset()
	p.WaitFor("id:reset-error", wait)
	p.Press("id:confirm-cancel")
	p.WaitForGone("id:reset-dialog", wait)
	p.tab("about")
	if p.checked("自动检查更新") || !p.checked("自动下载并在退出时安装") {
		t.Fatal("a failed reset changed a switch")
	}
	svc.ResetErr = nil
	reset()
	p.WaitForGone("id:reset-dialog", wait)
	p.tab("about")
	if !p.checked("自动检查更新") || p.checked("自动下载并在退出时安装") {
		t.Error("the switches are not as a new installation has them after the reset")
	}
}

func TestResetRestoresTheDefaultsAfterConfirming(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.Stored.History.RetentionDays = 30
	svc.Stored.Health.CPUThreshold = 90
	p := start(t, options{svc: svc})
	p.tab("general")
	if got := p.field("retention-days"); got != "30" {
		t.Fatalf("retention shows %q", got)
	}

	p.tab("general")
	p.Press("id:reset")
	p.WaitFor("id:reset-dialog", wait)
	p.Find("id:reset-dialog >> text:恢复默认设置？")
	p.Press("id:confirm-cancel")
	p.WaitForGone("id:reset-dialog", wait)
	if svc.Resets() != 0 {
		t.Fatal("reset without confirming")
	}

	// A draft is not saved on the way.
	p.tab("cleanup")
	p.Clear("id:large-file-min-field")
	p.Type("id:large-file-min-field", "abc")
	p.tab("general")
	p.Press("id:reset")
	p.WaitFor("id:reset-dialog", wait)
	p.Press("id:confirm-ok")
	p.WaitForGone("id:reset-dialog", wait)
	if svc.Resets() != 1 {
		t.Fatalf("resets %d", svc.Resets())
	}
	p.tab("general")
	p.WaitUntil(wait, func() bool { return p.field("retention-days") == "180" })
	p.tab("alerts")
	if got := p.valueText("提醒阈值"); got != "40%" {
		t.Errorf("threshold reads %q", got)
	}
	p.tab("cleanup")
	if got := p.field("large-file-min"); got != "500" {
		t.Errorf("large files shows %q", got)
	}
	if p.Exists("id:large-file-min-error") {
		t.Error("the draft's error stays")
	}
	if n := len(svc.Updates()); n != 0 {
		t.Errorf("Update was called %d times", n)
	}
}

func TestResetFailureStaysInTheDialog(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.ResetErr = errors.New("无法恢复默认设置，详情已记录到日志")
	p := start(t, options{svc: svc})
	p.Press("id:reset")
	p.WaitFor("id:reset-dialog", wait)
	p.Press("id:confirm-ok")
	if got := p.WaitFor("id:reset-error", wait).Text; got != "无法恢复默认设置，详情已记录到日志" {
		t.Errorf("error %q", got)
	}
	p.Find("id:reset-dialog")
}

// Escape while the defaults are being restored does nothing, so a failure still shows in the dialog; idle again, Escape closes it and 恢复默认设置 opens it again.
func TestEscapeWhileResettingKeepsTheDialog(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.ResetErr = errors.New("无法恢复默认设置，详情已记录到日志")
	release := make(chan struct{})
	svc.ResetRelease = release
	p := start(t, options{svc: svc})
	p.Press("id:reset")
	p.WaitFor("id:reset-dialog", wait)
	p.Press("id:confirm-ok")
	p.WaitUntil(wait, func() bool { return svc.Resets() == 1 })
	p.Key("Escape")
	p.Settle()
	if !p.Exists("id:reset-dialog") || !p.stores.Block.Blocked() {
		t.Fatalf("after Escape: dialog %v, shell blocked %v", p.Exists("id:reset-dialog"), p.stores.Block.Blocked())
	}
	close(release)
	if got := p.WaitFor("id:reset-error", wait).Text; got != "无法恢复默认设置，详情已记录到日志" {
		t.Errorf("error %q", got)
	}
	p.Key("Escape")
	p.WaitForGone("id:reset-dialog", wait)
	p.Press("id:reset")
	p.WaitFor("id:reset-dialog", wait)
}

func equal(a, b enginesettings.AppSettings) bool {
	return a.Version == b.Version && a.Health == b.Health && a.History == b.History && a.General == b.General &&
		a.Tray == b.Tray &&
		a.Cleanup.DevArtifactMinAgeDays == b.Cleanup.DevArtifactMinAgeDays && a.Cleanup.LargeFileMinMB == b.Cleanup.LargeFileMinMB &&
		slices.Equal(a.Cleanup.Exclusions, b.Cleanup.Exclusions) && slices.Equal(a.Cleanup.DevProjectRoots, b.Cleanup.DevProjectRoots) &&
		slices.Equal(a.Cleanup.InstallerRoots, b.Cleanup.InstallerRoots)
}

// A link elsewhere that names a setting opens the page on its tab, once: the next visit opens on 通用. One made while the page is open switches its tab.
func TestOpensOnTheTabALinkAskedFor(t *testing.T) {
	var n *nav.Navigator
	p := &page{t: t, svc: settingsfake.New(dataDir), files: &settingsfake.Files{}, fakes: storefake.New(t.TempDir())}
	p.App = testlang.Start(t, func(cx *core.Scope) core.Node {
		p.stores = storefake.Provide(cx, p.svc.Use(p.fakes.Deps()))
		settings.DepsKey.Provide(cx, settings.Deps{Files: p.files})
		n = nav.NewNavigator(cx, nav.Health)
		nav.Key.Provide(cx, n)
		return core.Dynamic(func(*core.Scope) core.Node {
			if n.Current() != nav.Settings {
				return core.Text{Content: "elsewhere"}
			}
			return core.Func(settings.Page)
		})
	}, nsgotest.Size(1052, 2600))
	p.WaitFor("text:elsewhere", wait)

	p.Post(func() { n.GoSettings(nav.SettingsCleanup) })
	p.WaitFor("id:settings-tab-cleanup", wait)
	if !p.Find("id:tab-cleanup").Props.Selected {
		t.Error("清理 is not the selected tab")
	}

	// Mounted without Provide, a visit without a link opens on 通用.
	p.Post(func() { n.Go(nav.Health) })
	p.WaitFor("text:elsewhere", wait)
	p.Post(func() { n.Go(nav.Settings) })
	p.WaitFor("id:settings-tab-general", wait)

	// The CPU alert is on 提醒 and the kept history on 通用.
	p.Post(func() { n.GoSettings(nav.SettingsHealth) })
	p.WaitFor("id:settings-tab-alerts", wait)
	p.Post(func() { n.GoSettings(nav.SettingsHistory) })
	p.WaitFor("id:settings-tab-general >> id:retention-days", wait)

	// A link made while 设置 is open switches the tab in place.
	p.Post(func() { n.GoSettings(nav.SettingsAuto) })
	p.WaitFor("id:settings-tab-auto", wait)
	if !p.Find("id:tab-auto").Props.Selected {
		t.Error("自动清理 is not the selected tab")
	}
}

// With Provide, 设置 opens on the tab it showed last, whether the visit comes from the sidebar or from a link without a tab; a link with a tab still wins.
func TestComesBackOnTheTabItShowed(t *testing.T) {
	var n *nav.Navigator
	p := &page{t: t, svc: settingsfake.New(dataDir), files: &settingsfake.Files{}, fakes: storefake.New(t.TempDir())}
	p.App = testlang.Start(t, func(cx *core.Scope) core.Node {
		p.stores = storefake.Provide(cx, p.svc.Use(p.fakes.Deps()))
		settings.Provide(cx, settings.Deps{Files: p.files})
		n = nav.NewNavigator(cx, nav.Settings)
		nav.Key.Provide(cx, n)
		return core.Dynamic(func(*core.Scope) core.Node {
			if n.Current() != nav.Settings {
				return core.Text{Content: "elsewhere"}
			}
			return core.Func(settings.Page)
		})
	}, nsgotest.Size(1052, 2600))
	p.tab("alerts")
	p.Post(func() { n.Go(nav.History) })
	p.WaitFor("text:elsewhere", wait)
	p.Post(func() { n.Go(nav.Settings) })
	p.WaitFor("id:settings-tab-alerts", wait)

	p.Post(func() { n.Go(nav.History) })
	p.WaitFor("text:elsewhere", wait)
	p.Post(func() { n.GoSettings("") })
	p.WaitFor("id:settings-tab-alerts", wait)

	p.Post(func() { n.GoSettings(nav.SettingsCleanup) })
	p.WaitFor("id:settings-tab-cleanup", wait)
	p.Post(func() { n.Go(nav.History) })
	p.WaitFor("text:elsewhere", wait)
	p.Post(func() { n.Go(nav.Settings) })
	p.WaitFor("id:settings-tab-cleanup", wait)
}

func TestGeneralTabOnMacOS(t *testing.T) {
	p := start(t, options{})
	if p.Exists("id:confirm-before-clean") || p.Exists("text:清理前确认") {
		t.Error("清理前确认 is still there")
	}
	if got := p.Find("id:launch-at-login >> text:登录系统后在菜单栏安静运行，不打开窗口。"); got == nil {
		t.Error("登录时启动 does not say it stays in the menu bar")
	}
	p.Find("id:close-to-tray >> text:Spruce 会在后台定期检查，并在空间不足时提醒你。关闭后，关闭窗口就会退出 Spruce。")
	if !p.checked("关闭窗口后继续在菜单栏运行") || !p.checked("在后台定期检查") {
		t.Error("the new switches do not start at their defaults")
	}
	p.Find("id:section-background >> text:每隔几小时检查一次可以释放的空间。只在接通电源、电脑不忙时进行，只读取，不会删除任何东西。")
	p.Find("id:reset-row >> text:所有设置、文件夹列表和自动清理规则")

	// Without the menu bar, logging in opens the window.
	p.Press("role:switch 关闭窗口后继续在菜单栏运行")
	p.updates(1)
	p.WaitFor("id:launch-at-login >> text:登录系统后自动打开 Spruce。", wait)

	p.Press("id:reset")
	p.WaitFor("id:reset-dialog >> text:所有设置回到初始值，排除的文件夹和查找位置会清空或恢复默认，「登录时启动」和自动清理规则会关闭。操作历史不受影响。", wait)
}

func TestGeneralTabOnWindows(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Permission = maintenance.PermissionDenied
	p := start(t, options{goos: "windows", fakes: fakes})
	if p.checked("关闭窗口后继续在通知区域运行") {
		t.Error("Windows goes on running by default")
	}
	// Full Disk Access is macOS's; Windows has no such permission.
	p.Settle()
	if p.Exists("id:section-permissions") {
		t.Error("Windows shows 完全磁盘访问权限")
	}
	p.Find("id:launch-at-login >> text:登录系统后自动打开 Spruce。")
	p.Find("id:section-background >> text:Spruce 打开时每隔几小时检查一次可以释放的空间。只在接通电源、电脑不忙时进行，只读取，不会删除任何东西。")
	p.tab("alerts")
	p.Find("id:low-disk-alert")
	if p.Exists("id:auto-summary-notify") {
		t.Error("Windows, which has no automatic rules, offers their weekly summary")
	}
}

func TestLowDiskAlertAsksForNotificationsAndSaysWhenDenied(t *testing.T) {
	p := start(t, options{})
	// Opening the page reads the permission without asking.
	p.Settle()
	if p.NotificationPermission != core.NotificationsNotAsked {
		t.Fatalf("permission %v as the page opened", p.NotificationPermission)
	}
	p.tab("alerts")
	p.Press("role:switch 高 CPU 占用时提醒我")
	p.Press("role:switch 每周汇总")
	p.updates(2)
	if got := p.field("low-disk-threshold"); got != "20" || p.checked("空间不足时提醒我") {
		t.Errorf("threshold shows %q, the alert is on: %v", got, p.checked("空间不足时提醒我"))
	}
	p.Find("id:low-disk-alert >> text:系统盘可用空间低于这个值时发一条通知。")
	p.NotificationAnswer = core.NotificationsDenied
	p.Press("role:switch 空间不足时提醒我")
	if got := p.updates(3).General; !got.LowDiskAlert || got.LowDiskGB != 20 {
		t.Fatalf("general %+v", got)
	}
	if got := p.WaitFor("id:notify-denied", wait).Text; got != "通知没有开启，可以在系统设置里允许 Spruce 发送通知" {
		t.Errorf("denied line %q", got)
	}
	if p.NotificationPermission != core.NotificationsDenied {
		t.Errorf("permission %v: turning the alert on did not ask", p.NotificationPermission)
	}
	// The switch stays on; with every alert off the line goes away.
	if !p.checked("空间不足时提醒我") {
		t.Error("the alert turned itself off")
	}
	p.Press("role:switch 空间不足时提醒我")
	p.updates(4)
	p.WaitForGone("id:notify-denied", wait)

	// The threshold takes a number again once the alert is back on.
	p.Press("role:switch 空间不足时提醒我")
	p.updates(5)
	p.Clear("id:low-disk-threshold-field")
	p.Type("id:low-disk-threshold-field", "0")
	if got := p.text("low-disk-alert-error"); got != "请输入 1 到 500 之间的整数" {
		t.Errorf("error %q", got)
	}
	p.Clear("id:low-disk-threshold-field")
	p.Type("id:low-disk-threshold-field", "50")
	p.Advance(debounce)
	if got := p.updates(6).General.LowDiskGB; got != 50 {
		t.Errorf("threshold saved as %d", got)
	}
}

func TestLowDiskAlertGranted(t *testing.T) {
	p := start(t, options{})
	p.tab("alerts")
	p.Press("role:switch 空间不足时提醒我")
	p.updates(1)
	p.WaitUntil(wait, func() bool { return p.NotificationPermission == core.NotificationsGranted })
	p.Settle()
	if p.Exists("id:notify-denied") {
		t.Error("notify-denied with the permission granted")
	}
}

// One line over all the alerts says that the system lets none through, with 打开通知设置, and coming back with the notifications allowed takes it away.
func TestDeniedNotificationsLeadToTheSystemsSettings(t *testing.T) {
	p := start(t, options{})
	p.tab("alerts")
	p.NotificationAnswer = core.NotificationsDenied
	p.Press("role:switch 空间不足时提醒我")
	p.WaitFor("id:notify-denied", wait)
	p.Press("id:notify-denied-settings")
	if !slices.Equal(p.PermissionSettings, []core.Permission{core.PermissionNotifications}) {
		t.Errorf("opened %v", p.PermissionSettings)
	}
	p.SetEnvironment(core.Environment{Locale: "zh-Hans", Lifecycle: core.LifecycleInactive})
	p.NotificationPermission = core.NotificationsGranted
	p.SetEnvironment(core.Environment{Locale: "zh-Hans", Lifecycle: core.LifecycleActive})
	p.WaitForGone("id:notify-denied", wait)
}

func TestHighCPUAlertAsksForNotifications(t *testing.T) {
	p := start(t, options{})
	p.tab("alerts")
	if p.checked("高 CPU 占用时提醒我") {
		p.Press("role:switch 高 CPU 占用时提醒我")
		p.updates(1)
	}
	if p.NotificationPermission != core.NotificationsNotAsked {
		t.Fatal("turning the alert off asked")
	}
	p.Press("role:switch 高 CPU 占用时提醒我")
	p.WaitUntil(wait, func() bool { return p.NotificationPermission == core.NotificationsGranted })
}

func TestAutoTabRulesAndTheirStatus(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	ov := storefake.NewOverview(app.OverviewState{Phase: app.OverviewIdle})
	fakes.Overview = ov
	p := start(t, options{fakes: fakes})
	p.tab("auto")
	// The rules move to the system's Trash, by the name the app gives it on the system the test runs on.
	trash := format.In("zh-Hans").Trash()
	for _, promise := range []string{"只把文件移到" + trash + "，不会运行命令，也不会直接删除", "每次运行都会记在操作历史里，清空" + trash + "之前可以放回原处；放回的项目不会再被自动清理", "只在接通电源、电脑不忙时运行"} {
		p.Find("id:auto-intro >> text:" + promise)
	}
	for _, r := range []struct{ id, title string }{
		{"app-caches", "旧的应用缓存"}, {"installers", "旧安装包"}, {"build-output", "闲置项目的构建产物"}, {"incomplete-downloads", "未完成的下载"},
	} {
		p.Find("id:section-auto-rules >> id:rule-" + r.id)
		if p.checked(r.title) {
			t.Errorf("%s is on by default", r.title)
		}
		if got := p.text("rule-" + r.id + "-status"); got != "检查后会显示符合条件的项目" {
			t.Errorf("%s status %q without a result", r.id, got)
		}
	}
	p.Find("id:rule-installers >> text:每天把「下载」里超过 7 天、对应的应用已经装好的安装包和磁盘映像（.dmg、.pkg）移到" + trash + "。压缩包、系统映像和其他文件夹里的不会处理，正在挂载或无法确认是否挂载的也不会处理。")
	ov.Set(app.OverviewState{Phase: app.OverviewIdle, Result: &app.OverviewResult{},
		Rules: []app.RuleStatus{{ID: "app-caches", Matching: 12, MatchingBytes: 3 << 30}, {ID: "installers", LastRun: wallClock.Add(-3 * time.Hour), LastTrashed: 1 << 30}}})
	p.WaitUntil(wait, func() bool {
		return p.text("rule-app-caches-status") == "现在符合条件的：12 项，"+format.Bytes(3<<30)
	})

	// Turning a rule on is the user's action: it asks for notifications once, for the weekly summary, and says when it runs.
	p.Press("role:switch 旧的应用缓存")
	if got := p.updates(1).Automation; !got.AppCaches || got.Installers || !got.WeeklySummary {
		t.Fatalf("automation %+v", got)
	}
	p.WaitUntil(wait, func() bool {
		return p.text("rule-app-caches-status") == "还没有运行过，下次后台检查时运行"
	})
	p.WaitUntil(wait, func() bool { return p.NotificationPermission == core.NotificationsGranted })

	p.Press("role:switch 旧安装包")
	p.updates(2)
	want := "上次运行：" + format.In("zh-Hans").Relative(wallClock.Add(-3*time.Hour), wallClock) + "，移到" + trash + " " + format.Bytes(1<<30)
	p.WaitUntil(wait, func() bool { return p.text("rule-installers-status") == want })

	// Without a result (at startup, or with no readable cache) a rule that is on still shows its last run, and a rule that is off waits for a check.
	statuses := []app.RuleStatus{{ID: "app-caches", Matching: 12, MatchingBytes: 3 << 30}, {ID: "installers", LastRun: wallClock.Add(-3 * time.Hour), LastTrashed: 1 << 30}, {ID: "build-output", Matching: 2, MatchingBytes: 1 << 30}}
	ov.Set(app.OverviewState{Phase: app.OverviewIdle, Result: &app.OverviewResult{}, Rules: statuses})
	p.WaitUntil(wait, func() bool {
		return p.text("rule-build-output-status") == "现在符合条件的：2 项，"+format.Bytes(1<<30)
	})
	ov.Set(app.OverviewState{Phase: app.OverviewIdle, Rules: statuses})
	p.WaitUntil(wait, func() bool { return p.text("rule-build-output-status") == "检查后会显示符合条件的项目" })
	if got := p.text("rule-installers-status"); got != want {
		t.Errorf("installers status %q without a result, want %q", got, want)
	}
	if got := p.text("rule-app-caches-status"); got != "还没有运行过，下次后台检查时运行" {
		t.Errorf("app-caches status %q without a result", got)
	}
}

// A rule that has run leads to that run in 操作历史, as long as the history holds it.
func TestARulesLastRunOpensInTheHistory(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	ran := wallClock.Add(-3 * time.Hour)
	fakes.Overview = storefake.NewOverview(app.OverviewState{Phase: app.OverviewIdle, Rules: []app.RuleStatus{{ID: "app-caches", LastRun: ran, LastTrashed: 1 << 30}, {ID: "installers", LastRun: ran, LastTrashed: 1 << 20}}})
	fakes.Runs = []history.Run{{ID: "last", Kind: history.KindAuto, Rule: "app-caches", StartedAt: ran}, {ID: "before", Kind: history.KindAuto, Rule: "app-caches", StartedAt: ran.Add(-time.Hour)}}
	svc := settingsfake.New(dataDir)
	svc.Stored.Automation.AppCaches, svc.Stored.Automation.Installers = true, true
	var n *nav.Navigator
	p := &page{t: t, svc: svc, files: &settingsfake.Files{}, fakes: fakes}
	p.App = testlang.Start(t, func(cx *core.Scope) core.Node {
		p.stores = storefake.Provide(cx, svc.Use(fakes.Deps()))
		settings.DepsKey.Provide(cx, settings.Deps{Files: p.files, GOOS: "darwin"})
		n = nav.NewNavigator(cx, nav.Settings)
		nav.Key.Provide(cx, n)
		return core.Func(settings.Page)
	}, nsgotest.Size(1052, 2600), func(a *nsgotest.App) { a.Clock.SetWallTime(wallClock) })
	p.tab("auto")
	p.WaitFor("id:rule-app-caches-run", wait)
	if p.Exists("id:rule-installers-run") {
		t.Error("a run the history no longer holds has a link")
	}
	p.Press("id:rule-app-caches-run")
	if kind, id := n.TakeHistoryFilter(); n.Current() != nav.History || kind != history.KindAuto || id != "last" {
		t.Errorf("went to %v with %q %q", n.Current(), kind, id)
	}
}

func TestWeeklySummarySaysWhenNotificationsAreOff(t *testing.T) {
	svc := settingsfake.New(dataDir)
	svc.Stored.Automation.WeeklySummary, svc.Stored.Health.Enabled = false, false
	p := start(t, options{svc: svc})
	p.tab("alerts")
	p.Find("id:auto-summary-notify >> text:每周一告诉你自动清理了多少。")
	p.NotificationAnswer = core.NotificationsDenied
	p.Press("role:switch 每周汇总")
	if got := p.updates(1).Automation; !got.WeeklySummary {
		t.Fatalf("automation %+v", got)
	}
	p.WaitFor("id:notify-denied", wait)
}

func TestAutoTabOnWindows(t *testing.T) {
	p := start(t, options{goos: "windows"})
	p.tab("auto")
	p.Find("id:auto-unsupported >> text:Windows 版暂不提供自动清理。Windows 在回收站放不下某个项目时会询问是否直接删除，无人值守时无法保证只移到回收站。")
	if p.Exists("id:section-auto-rules") || len(p.Query("id:settings-tab-auto >> role:switch")) != 0 {
		t.Error("Windows shows the rules")
	}
}

func TestTrayTabSwitchesAndStyles(t *testing.T) {
	p := start(t, options{})
	p.tab("tray")

	// Defaults: App, CPU, Memory on; Network, Disk off (their style choices are hidden).
	if !p.checked("显示 Spruce 图标") || !p.checked("显示 CPU 指示器") || !p.checked("显示内存指示器") ||
		p.checked("显示网络指示器") || p.checked("显示磁盘指示器") {
		t.Fatalf("unexpected default tray switches")
	}
	if !p.Enabled("id:tray-app-style-icon-space") || !p.Enabled("id:tray-cpu-list") {
		t.Error("enabled tray item style choice is disabled")
	}
	if p.Exists("id:tray-network-list") || p.Exists("id:tray-disk-list") || p.Exists("id:tray-disk-up") {
		t.Error("disabled tray item still shows style choices")
	}

	// Change Spruce app icon style.
	p.Press("id:tray-app-style-icon-space")
	if got := p.updates(1).Tray.App; !got.Enabled || got.Style != enginesettings.TrayAppIconSpace {
		t.Fatalf("tray app = %+v", got)
	}

	// Change CPU indicator style to the trend with its value.
	p.choose("tray-cpu", "tray-cpu-style-trend")
	if got := p.updates(2).Tray.CPU; !got.Enabled || got.Style != enginesettings.TrayStyleTrend {
		t.Fatalf("tray cpu = %+v", got)
	}

	// Enable Network indicator, then pick text-only style.
	p.Press("role:switch 显示网络指示器")
	if got := p.updates(3).Tray.Network; !got.Enabled {
		t.Fatalf("tray network = %+v", got)
	}
	p.WaitUntil(wait, func() bool { return p.Exists("id:tray-network-list") })
	p.choose("tray-network", "tray-network-style-text")
	if got := p.updates(4).Tray.Network; !got.Enabled || got.Style != enginesettings.TrayStyleText {
		t.Fatalf("tray network style = %+v", got)
	}

	// Disable Spruce app icon: its style choices turn off.
	p.Press("role:switch 显示 Spruce 图标")
	if got := p.updates(5).Tray.App; got.Enabled {
		t.Fatalf("tray app still enabled: %+v", got)
	}
	p.WaitUntil(wait, func() bool { return !p.Enabled("id:tray-app-style-icon-space") })
	p.Press("role:switch 显示 GPU 指示器")
	if !p.updates(6).Tray.GPU.Enabled {
		t.Fatal("GPU disabled")
	}
	p.WaitUntil(wait, func() bool { return p.Exists("id:tray-gpu-list") })
	p.choose("tray-gpu", "tray-gpu-style-trend")
	if got := p.updates(7).Tray.GPU; !got.Enabled || got.Style != enginesettings.TrayStyleTrend {
		t.Fatalf("tray gpu = %+v", got)
	}
	p.Press("role:switch 显示电池指示器")
	if !p.updates(8).Tray.Battery.Enabled {
		t.Fatal("battery disabled")
	}
}

func TestTrayTabOnWindows(t *testing.T) {
	p := start(t, options{goos: "windows"})
	p.tab("tray")
	p.Find("id:tab-tray >> text:通知区域")
	// The indicators and the icon's styles are the menu bar's.
	if got := len(p.Query("id:settings-tab-tray >> role:switch")); got != 1 || p.Exists("id:tray-app-style") {
		t.Errorf("%d switches, want the icon's alone", got)
	}

	p.tab("general")
	p.Find("id:section-background >> text:Spruce 打开时每隔几小时检查一次")
	p.Press("role:switch 关闭窗口后继续在通知区域运行")
	if got := p.updates(1); !got.KeepsRunning("windows") {
		t.Fatalf("turned on, Windows does not go on running: %+v", got.General)
	}
	p.WaitFor("id:launch-at-login >> text:登录系统后在通知区域安静运行，不打开窗口。", wait)
	p.WaitForGone("id:section-background >> text:Spruce 打开时", wait)

	// Without the icon it has no effect, and turning it on again brings the icon back.
	p.tab("tray")
	p.Press("role:switch 显示 Spruce 图标")
	p.updates(2)
	p.WaitFor("id:tray-app-note", wait)
	p.tab("general")
	if p.checked("关闭窗口后继续在通知区域运行") {
		t.Error("it shows as on without the icon")
	}
	p.Press("role:switch 关闭窗口后继续在通知区域运行")
	if got := p.updates(3); !got.KeepsRunning("windows") {
		t.Errorf("turned on again: %+v %+v", got.General, got.Tray.App)
	}
}

func TestDockNoteWithoutAMenuBarIcon(t *testing.T) {
	p := start(t, options{})
	p.tab("tray")
	p.Find("id:tab-tray >> text:菜单栏")
	p.Press("role:switch 显示 Spruce 图标")
	p.Press("role:switch 显示 CPU 指示器")
	p.updates(2)
	if p.Exists("id:tray-app-note") {
		t.Error("the note shows with an indicator left")
	}
	p.Press("role:switch 显示内存指示器")
	p.WaitFor("id:tray-app-note", wait)
}

func TestTabsAndDeveloperGroup(t *testing.T) {
	p := start(t, options{})
	var ids []string
	for _, tab := range p.Query("role:tab") {
		ids = append(ids, tab.Props.TestID)
	}
	if want := []string{"tab-general", "tab-tray", "tab-auto", "tab-cleanup", "tab-alerts", "tab-about"}; !slices.Equal(ids, want) {
		t.Errorf("tabs %v, want %v", ids, want)
	}
	p.tab("cleanup")
	if got := p.Find("id:section-dev-junk").Props.Label; got != "开发者" {
		t.Errorf("group %q", got)
	}
}

// Folders dragged onto a list are added with one save, as the picker's are; what is no folder, already there or over the maximum is left out, and nothing is taken while a dialog holds the window.
func TestDroppedFoldersJoinTheirList(t *testing.T) {
	dir := t.TempDir()
	url := func(name string) string {
		path := filepath.ToSlash(filepath.Join(dir, name))
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		return (&neturl.URL{Scheme: "file", Path: path}).String()
	}
	for _, name := range []string{"a", "b", "c"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	p := start(t, options{})
	p.tab("cleanup")
	const list = "id:exclusions-drop"

	p.DropFiles(list, url("file.txt"))
	if got := p.WaitFor("id:exclusions-error", wait).Text; got != "只能添加文件夹" {
		t.Errorf("a file: %q", got)
	}
	var release func()
	p.Post(func() {
		dialog := p.root.Child()
		p.stores.Block.Hold(dialog)
		release = dialog.Dispose
	})
	p.Settle()
	p.DropFiles(list, url("a"))
	p.Settle()
	if n := len(p.svc.Updates()); n != 0 {
		t.Fatalf("Update was called %d times for a file and a drop under a dialog", n)
	}
	p.Post(release)
	p.Settle()

	p.DropFiles(list, url("a"))
	if got := p.updates(1).Cleanup.Exclusions; !slices.Equal(got, []string{"/Users/me/Keep", filepath.Join(dir, "a")}) {
		t.Fatalf("exclusions %v", got)
	}
	p.WaitForGone("id:exclusions-error", wait)
	p.WaitFor("id:exclusions-list >> role:button \"移除 "+filepath.Join(dir, "a")+"\"", wait)
	p.DropFiles(list, url("a"))
	if got := p.WaitFor("id:exclusions-error", wait).Text; got != "这个文件夹已经在列表中了" {
		t.Errorf("a folder already there: %q", got)
	}

	// MaxPaths is 3 in these limits: b takes the last place, and the full list takes no more.
	p.DropFiles(list, url("b"), url("c"))
	if got := p.updates(2).Cleanup.Exclusions; !slices.Equal(got, []string{"/Users/me/Keep", filepath.Join(dir, "a"), filepath.Join(dir, "b")}) {
		t.Fatalf("exclusions %v", got)
	}
	if got := p.WaitFor("id:exclusions-error", wait).Text; got != "列表已满，有 1 个文件夹没有添加" {
		t.Errorf("a folder left out: %q", got)
	}
	p.WaitUntil(wait, func() bool { return !p.Enabled("id:exclusions-add") })
	p.DropFiles(list, url("c"))
	p.Settle()
	if n := len(p.svc.Updates()); n != 2 {
		t.Errorf("Update was called %d times once the list was full", n)
	}
}

// The language applies as it is chosen, offers every one this build ships under its own name, and an unknown one follows the system.
func TestLanguageIsStored(t *testing.T) {
	p := start(t, options{})
	p.Press("id:language-list")
	p.WaitFor("id:language-system", wait)
	for id, label := range map[string]string{"language-system": "跟随系统", "language-en": "English", "language-zh-Hans": "简体中文",
		"language-zh-Hant": "繁體中文", "language-ja": "日本語", "language-ko": "한국어"} {
		p.Find("id:" + id + " >> text:" + label)
	}
	p.Press("id:language-en")
	p.WaitUntil(wait, func() bool { return p.svc.Get().General.Language == "en" })
	p.choose("language", "language-system")
	p.WaitUntil(wait, func() bool { return p.svc.Get().General.Language == "" })
}

func TestMenuBarLayout(t *testing.T) {
	p := start(t, options{mac: true})
	p.tab("tray")
	if !p.Exists("id:tray-preview") || p.Enabled("id:tray-cpu-up") {
		t.Fatal("invalid first indicator")
	}
	p.Press("id:tray-memory-up")
	if got := p.updates(1).Tray.IndicatorOrder(); got[0] != "memory" || got[1] != "cpu" {
		t.Fatal(got)
	}
	// The arrow pressed goes with its row, and one that is off is passed over: battery, the last, lands right after cpu, before the ones that are off.
	p.Press("role:switch 显示电池指示器")
	p.updates(2)
	p.Focus("id:tray-battery-up")
	p.Key("Space")
	if got := p.updates(3).Tray.IndicatorOrder(); got[0] != "memory" || got[1] != "battery" || got[2] != "cpu" {
		t.Fatal(got)
	}
	if !p.Find("id:tray-battery-up").Focused {
		t.Error("the arrow lost the keyboard's focus as its row moved")
	}
	p.Press("id:tray-battery-down")
	if got := p.updates(4).Tray.IndicatorOrder(); got[1] != "cpu" || got[2] != "battery" {
		t.Fatal(got)
	}
	if p.Enabled("id:tray-battery-down") {
		t.Error("battery can move past the indicators that are off")
	}
	p.Press("id:tray-compact")
	p.updates(5)
	p.Press("id:tray-size-small")
	if got := p.updates(6).Tray; got.Spacing != "compact" || got.Size != "small" || got.IndicatorOrder()[0] != "memory" {
		t.Fatal(got)
	}
}
