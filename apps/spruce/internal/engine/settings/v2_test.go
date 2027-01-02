package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultsV2(t *testing.T) {
	d := Defaults(t.TempDir())
	want := GeneralSettings{Appearance: AppearanceSystem, ConfirmBeforeClean: true, KeepInTray: true, LowDiskGB: 20}
	if d.Version != 2 || d.General != want || d.Background != (BackgroundSettings{Enabled: true}) || d.Automation != (AutomationSettings{WeeklySummary: true}) {
		t.Errorf("defaults %+v", d)
	}
}

// TestVersion1FileMigrates: a file written by version 1 keeps what it says and gets the defaults of every field version 2 added.
func TestVersion1FileMigrates(t *testing.T) {
	s, path, _ := newStore(t)
	v1 := `{"version":1,"health":{"cpuThreshold":80,"sustainMinutes":5,"enabled":false},"cleanup":{"exclusions":[],"devProjectRoots":[],"devArtifactMinAgeDays":10,"installerRoots":[],"largeFileMinMB":100},"history":{"retentionDays":30},"general":{"launchAtLogin":true,"confirmBeforeClean":false}}`
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(v1), 0o600); err != nil {
		t.Fatal(err)
	}
	got := s.Get()
	if got.Version != SchemaVersion || got.Health.CPUThreshold != 80 || got.Cleanup.DevArtifactMinAgeDays != 10 {
		t.Errorf("kept %+v", got)
	}
	want := GeneralSettings{Appearance: AppearanceSystem, LaunchAtLogin: true, ConfirmBeforeClean: false, KeepInTray: true, LowDiskGB: 20}
	if got.General != want || got.Background != (BackgroundSettings{Enabled: true}) || got.Automation != (AutomationSettings{WeeklySummary: true}) {
		t.Errorf("new fields %+v %+v %+v", got.General, got.Background, got.Automation)
	}
}

func TestNormalizeClampsLowDiskGB(t *testing.T) {
	for in, want := range map[int]int{0: MinLowDiskGB, -3: MinLowDiskGB, 20: 20, 501: MaxLowDiskGB, 100000: MaxLowDiskGB} {
		if got := Normalize(AppSettings{General: GeneralSettings{LowDiskGB: in}}, "").General.LowDiskGB; got != want {
			t.Errorf("LowDiskGB %d → %d, want %d", in, got, want)
		}
	}
}

func TestNormalizeAppearance(t *testing.T) {
	for in, want := range map[string]string{
		"":               AppearanceSystem,
		"system":         AppearanceSystem,
		"light":          AppearanceLight,
		"dark":           AppearanceDark,
		"invalid-scheme": AppearanceSystem,
	} {
		if got := Normalize(AppSettings{General: GeneralSettings{Appearance: in}}, "").General.Appearance; got != want {
			t.Errorf("Appearance %q → %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeTrayStyles(t *testing.T) {
	for in, want := range map[string]string{
		"":           TrayAppIcon,
		"icon":       TrayAppIcon,
		"icon-space": TrayAppIconSpace,
		"space":      TrayAppSpace,
		"unknown":    TrayAppIcon,
	} {
		got := Normalize(AppSettings{Tray: TraySettings{App: TrayItemSettings{Style: in}}}, "").Tray.App.Style
		if got != want {
			t.Errorf("App style %q → %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"":          TrayStyleIconText,
		"icon-text": TrayStyleIconText,
		"icon":      TrayStyleIcon,
		"text":      TrayStyleText,
		"chart":     TrayStyleChart,
		"lights":    TrayStyleLights,
		"trend":     TrayStyleTrend,
		"unknown":   TrayStyleIconText,
	} {
		got := Normalize(AppSettings{Tray: TraySettings{
			CPU: TrayItemSettings{Style: in},
			GPU: TrayItemSettings{Style: in}, Battery: TrayItemSettings{Style: in},
			Memory:  TrayItemSettings{Style: in},
			Network: TrayItemSettings{Style: in},
			Disk:    TrayItemSettings{Style: in},
		}}, "").Tray
		if got.GPU.Style != want || got.Battery.Style != want || got.CPU.Style != want || got.Memory.Style != want || got.Network.Style != want || got.Disk.Style != want {
			t.Errorf("Indicator style %q → %+v, want %q", in, got, want)
		}
	}
}

func TestLegacyHealthIndicatorsMigrateToTray(t *testing.T) {
	s, path, _ := newStore(t)
	raw := `{"version":2,"health":{"cpuThreshold":40,"sustainMinutes":10,"enabled":true,"indicators":{"cpu":false,"memory":true,"network":true,"disk":true}}}`
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got := s.Get().Tray
	if got.App.Enabled != Defaults(t.TempDir()).Tray.App.Enabled || got.App.Style != TrayAppIcon ||
		got.CPU.Enabled || !got.Memory.Enabled || !got.Network.Enabled || !got.Disk.Enabled ||
		got.CPU.Style != TrayStyleChart {
		t.Fatalf("migrated tray = %+v", got)
	}
}

// TestEqualSeesEveryNewSwitch: a change to any rule, the summary, scheduled checks, alert or tray setting is a change (the Store writes and notifies).
func TestEqualSeesEveryNewSwitch(t *testing.T) {
	base := Defaults(t.TempDir())
	changes := []func(*AppSettings){
		func(s *AppSettings) { s.Automation.AppCaches = true },
		func(s *AppSettings) { s.Automation.Installers = true },
		func(s *AppSettings) { s.Automation.BuildOutput = true },
		func(s *AppSettings) { s.Automation.IncompleteDownloads = true },
		func(s *AppSettings) { s.Automation.WeeklySummary = false },
		func(s *AppSettings) { s.Background.Enabled = false },
		func(s *AppSettings) { s.General.Appearance = AppearanceDark },
		func(s *AppSettings) { s.General.KeepInTray = false },
		func(s *AppSettings) { s.General.LowDiskAlert = true },
		func(s *AppSettings) { s.General.LowDiskGB = 50 },
		func(s *AppSettings) { s.Tray.App.Enabled = !s.Tray.App.Enabled },
		func(s *AppSettings) { s.Tray.App.Style = TrayAppIconSpace },
		func(s *AppSettings) { s.Tray.CPU.Enabled = false },
		func(s *AppSettings) { s.Tray.CPU.Style = TrayStyleTrend },
		func(s *AppSettings) { s.Tray.Memory.Style = TrayStyleChart },
		func(s *AppSettings) { s.Tray.Network.Enabled = true },
		func(s *AppSettings) { s.Tray.Disk.Style = TrayStyleText },
	}
	for i, change := range changes {
		next := clone(base)
		change(&next)
		if equal(base, next) {
			t.Errorf("change %d not seen", i)
		}
	}
	if !equal(base, clone(base)) {
		t.Error("a clone differs")
	}
}
