package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func newStore(t *testing.T) (*Store, string, string) {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(t.TempDir(), "nested", "settings.json")
	s, err := Open(path, home, func() AppSettings { return Defaults(home) })
	if err != nil {
		t.Fatal(err)
	}
	return s, path, home
}

func TestDefaults(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "Projects"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := Defaults(home)
	wantTray := TraySettings{
		App:         TrayItemSettings{Enabled: runtime.GOOS != "darwin", Style: TrayAppIcon},
		CPU:         TrayItemSettings{Enabled: true, Style: TrayStyleChart},
		Memory:      TrayItemSettings{Enabled: true, Style: TrayStyleChart},
		Network:     TrayItemSettings{Enabled: false, Style: TrayStyleIconText},
		Temperature: TrayItemSettings{Enabled: false, Style: TrayStyleIconText},
		GPU:         TrayItemSettings{Enabled: false, Style: TrayStyleChart},
		Battery:     TrayItemSettings{Enabled: false, Style: TrayStyleIconText},
		Disk:        TrayItemSettings{Enabled: false, Style: TrayStyleIconText},
	}
	if d.Health != (HealthSettings{CPUThreshold: 40, SustainMinutes: 10, Enabled: true}) ||
		d.Tray != wantTray ||
		d.Cleanup.DevArtifactMinAgeDays != 30 || d.Cleanup.LargeFileMinMB != 500 ||
		d.History.RetentionDays != 180 || !d.General.ConfirmBeforeClean || d.General.LaunchAtLogin {
		t.Errorf("defaults %+v", d)
	}
	// Only the developer folders that exist.
	if len(d.Cleanup.DevProjectRoots) != 1 || d.Cleanup.DevProjectRoots[0] != filepath.Join(home, "Projects") {
		t.Errorf("dev roots %v", d.Cleanup.DevProjectRoots)
	}
	if len(d.Cleanup.InstallerRoots) != 2 || d.Cleanup.Exclusions == nil {
		t.Errorf("cleanup %+v", d.Cleanup)
	}
}

func TestNormalizeClampsAndCleans(t *testing.T) {
	home := filepath.FromSlash("/home/me")
	abs := filepath.FromSlash("/data/x")
	if runtime.GOOS == "windows" {
		home, abs = `C:\Users\me`, `D:\data\x`
	}
	s := Normalize(AppSettings{
		Health: HealthSettings{CPUThreshold: 1, SustainMinutes: 1000},
		Cleanup: CleanupSettings{
			Exclusions:      []string{"~/Keep", abs + string(filepath.Separator) + "..", "relative/dir", "node_modules", "*.photoslibrary", "", "NODE_MODULES"},
			DevProjectRoots: []string{abs, abs, "relative"},
			LargeFileMinMB:  -5,
		},
		History: HistorySettings{RetentionDays: 99999},
	}, home)
	if s.Version != SchemaVersion || s.Health.CPUThreshold != MinCPUThreshold || s.Health.SustainMinutes != MaxSustainMinutes ||
		s.Cleanup.LargeFileMinMB != MinLargeFileMB || s.History.RetentionDays != MaxRetentionDays {
		t.Errorf("clamped %+v", s)
	}
	wantEx := []string{filepath.Join(home, "Keep"), filepath.Dir(abs), "node_modules", "*.photoslibrary"}
	if len(s.Cleanup.Exclusions) != len(wantEx) {
		t.Fatalf("exclusions %q, want %q", s.Cleanup.Exclusions, wantEx)
	}
	for i := range wantEx {
		if s.Cleanup.Exclusions[i] != wantEx[i] {
			t.Errorf("exclusions %q, want %q", s.Cleanup.Exclusions, wantEx)
		}
	}
	if len(s.Cleanup.DevProjectRoots) != 1 || s.Cleanup.InstallerRoots == nil {
		t.Errorf("roots %+v", s.Cleanup)
	}
}

func TestStoreDefaultsThenPersists(t *testing.T) {
	s, path, home := newStore(t)
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("Open touched the disk: %v", err)
	}
	if got := s.Get(); got.Health.CPUThreshold != 40 {
		t.Fatalf("Get = %+v", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("Get wrote the file: %v", err)
	}
	got, err := s.Update(func(a *AppSettings) {
		a.Health.CPUThreshold = 75
		a.Cleanup.Exclusions = []string{"~/Movies"}
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Health.CPUThreshold != 75 || got.Cleanup.Exclusions[0] != filepath.Join(home, "Movies") {
		t.Errorf("Update returned %+v", got)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != fileMode {
			t.Errorf("mode %v", info.Mode().Perm())
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("leftover files %v", entries)
	}

	// A new Store reads it back.
	s2, err := Open(path, home, func() AppSettings { return Defaults(home) })
	if err != nil {
		t.Fatal(err)
	}
	if g := s2.Get(); g.Health.CPUThreshold != 75 || len(g.Cleanup.Exclusions) != 1 {
		t.Errorf("reloaded %+v", g)
	}
	r, err := s2.Reset()
	if err != nil || r.Health.CPUThreshold != 40 || len(r.Cleanup.Exclusions) != 0 {
		t.Errorf("Reset = %+v, %v", r, err)
	}
}

// Resetting the settings leaves the history as it is: a longer 保留天数 stays, since the default would delete the older records at once; a shorter one goes back to the default, which deletes nothing.
func TestResetKeepsALongerRetention(t *testing.T) {
	s, _, _ := newStore(t)
	for days, want := range map[int]int{365: 365, 30: 180} {
		if _, err := s.Update(func(a *AppSettings) { a.History.RetentionDays = days; a.Health.CPUThreshold = 75 }); err != nil {
			t.Fatal(err)
		}
		r, err := s.Reset()
		if err != nil || r.History.RetentionDays != want || r.Health.CPUThreshold != 40 {
			t.Errorf("Reset from %d days = %+v, %v", days, r.History, err)
		}
	}
}

func TestStoreReadsPartialAndCorruptFiles(t *testing.T) {
	s, path, home := newStore(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	// A file from an older or newer version: missing fields keep their defaults, unknown ones are ignored, out-of-range ones are clamped.
	if err := os.WriteFile(path, []byte(`{"version":9,"health":{"cpuThreshold":5000},"future":{"x":1}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	g := s.Get()
	if g.Health.CPUThreshold != MaxCPUThreshold || g.Health.SustainMinutes != 10 || !g.Health.Enabled || g.History.RetentionDays != 180 || g.Version != SchemaVersion {
		t.Errorf("partial file read as %+v", g)
	}

	if err := os.WriteFile(path, []byte(`{not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	s2, _ := Open(path, home, func() AppSettings { return Defaults(home) })
	if g := s2.Get(); g.Health.CPUThreshold != 40 {
		t.Errorf("corrupt file read as %+v", g)
	}
	if _, err := s2.Update(func(a *AppSettings) { a.History.RetentionDays = 30 }); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var back AppSettings
	if err := json.Unmarshal(data, &back); err != nil || back.History.RetentionDays != 30 {
		t.Errorf("rewritten file %s: %v", data, err)
	}
}

func TestSubscribe(t *testing.T) {
	s, _, _ := newStore(t)
	ch, stop := s.Subscribe()
	first := <-ch
	if first.Health.CPUThreshold != 40 {
		t.Fatalf("first %+v", first)
	}
	for _, v := range []int{50, 60} {
		if _, err := s.Update(func(a *AppSettings) { a.Health.CPUThreshold = v }); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case got := <-ch:
		if got.Health.CPUThreshold != 60 {
			t.Errorf("latest %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no change delivered")
	}
	// An unchanged value notifies nobody.
	if _, err := s.Update(func(*AppSettings) {}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-ch:
		t.Errorf("unexpected %+v", got)
	default:
	}
	stop()
	stop()
	if _, ok := <-ch; ok {
		t.Error("channel open after unsubscribe")
	}
}

// Language and KeepInNotificationArea joined version 2 files later: a file without them reads as before, with the system's language and, on Windows, a window whose close ends Spruce, whatever its keepInTray says.
func TestLanguageAndNotificationAreaDefaults(t *testing.T) {
	if g := Defaults(t.TempDir()).General; g.Language != LanguageSystem || g.KeepInNotificationArea {
		t.Errorf("defaults %+v", g)
	}
	s, path, _ := newStore(t)
	raw := `{"version":2,"cleanup":{"exclusions":["node_modules"]},"general":{"appearance":"dark","launchAtLogin":true,"confirmBeforeClean":true,"keepInTray":true,"lowDiskAlert":true,"lowDiskGB":50}}`
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got := s.Get()
	want := GeneralSettings{Appearance: AppearanceDark, LaunchAtLogin: true, ConfirmBeforeClean: true, KeepInTray: true, LowDiskAlert: true, LowDiskGB: 50}
	if got.Version != 2 || got.General != want || len(got.Cleanup.Exclusions) != 1 {
		t.Errorf("read %+v, want general %+v", got, want)
	}
	if got.KeepsRunning("windows") || !got.KeepsRunning("darwin") {
		t.Error("a stored keepInTray counts on macOS only")
	}
}

func TestLanguageAndNotificationAreaPersist(t *testing.T) {
	s, path, home := newStore(t)
	if _, err := s.Update(func(a *AppSettings) { a.General.Language = "ja"; a.General.KeepInNotificationArea = true }); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		General map[string]any `json:"general"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if file.General["language"] != "ja" || file.General["keepInNotificationArea"] != true {
		t.Errorf("wrote %v", file.General)
	}
	again, err := Open(path, home, func() AppSettings { return Defaults(home) })
	if err != nil {
		t.Fatal(err)
	}
	if g := again.Get().General; g.Language != LanguageJapanese || !g.KeepInNotificationArea {
		t.Errorf("reloaded %+v", g)
	}
}

func TestNormalizeLanguage(t *testing.T) {
	for in, want := range map[string]string{"": "", "en": "en", "zh-Hans": "zh-Hans", "zh-Hant": "zh-Hant", "ja": "ja", "ko": "ko",
		"fr": "", "zh": "", "zh-CN": "", "EN": "", "system": ""} {
		if got := Normalize(AppSettings{General: GeneralSettings{Language: in}}, "").General.Language; got != want {
			t.Errorf("Language %q → %q, want %q", in, got, want)
		}
	}
}

func TestTrayIconAndKeepsRunning(t *testing.T) {
	on := TrayItemSettings{Enabled: true}
	for _, c := range []struct {
		name string
		s    AppSettings
		// The answers of HasTrayIcon and KeepsRunning on each system.
		darwinIcon, darwinRuns, windowsIcon, windowsRuns bool
	}{
		{name: "nothing on"},
		{name: "Spruce icon", s: AppSettings{Tray: TraySettings{App: on}}, darwinIcon: true, windowsIcon: true},
		{name: "CPU only", s: AppSettings{Tray: TraySettings{CPU: on}}, darwinIcon: true},
		{name: "memory only", s: AppSettings{Tray: TraySettings{Memory: on}}, darwinIcon: true},
		{name: "network only", s: AppSettings{Tray: TraySettings{Network: on}}, darwinIcon: true},
		{name: "disk only", s: AppSettings{Tray: TraySettings{Disk: on}}, darwinIcon: true},
		{name: "keepInTray without an icon", s: AppSettings{General: GeneralSettings{KeepInTray: true}}, darwinRuns: true},
		{name: "keepInTray with the icon", s: AppSettings{General: GeneralSettings{KeepInTray: true}, Tray: TraySettings{App: on}},
			darwinIcon: true, darwinRuns: true, windowsIcon: true},
		{name: "keepInNotificationArea without an icon", s: AppSettings{General: GeneralSettings{KeepInNotificationArea: true}}},
		{name: "keepInNotificationArea with an indicator only", s: AppSettings{General: GeneralSettings{KeepInNotificationArea: true}, Tray: TraySettings{CPU: on}},
			darwinIcon: true},
		{name: "keepInNotificationArea with the icon", s: AppSettings{General: GeneralSettings{KeepInNotificationArea: true}, Tray: TraySettings{App: on}},
			darwinIcon: true, windowsIcon: true, windowsRuns: true},
	} {
		if got := c.s.HasTrayIcon("darwin"); got != c.darwinIcon {
			t.Errorf("%s: HasTrayIcon(darwin) = %v", c.name, got)
		}
		if got := c.s.KeepsRunning("darwin"); got != c.darwinRuns {
			t.Errorf("%s: KeepsRunning(darwin) = %v", c.name, got)
		}
		if got := c.s.HasTrayIcon("windows"); got != c.windowsIcon {
			t.Errorf("%s: HasTrayIcon(windows) = %v", c.name, got)
		}
		if got := c.s.KeepsRunning("windows"); got != c.windowsRuns {
			t.Errorf("%s: KeepsRunning(windows) = %v", c.name, got)
		}
		if c.s.HasTrayIcon("linux") || c.s.KeepsRunning("linux") {
			t.Errorf("%s: linux has no icon and does not stay", c.name)
		}
	}
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCorruptFileIsKept(t *testing.T) {
	s, path, home := newStore(t)
	const broken = `{"cleanup":{"exclusions":["/keep"]}`
	writeFile(t, path, broken)
	p := s.Problem()
	if p.Kind != LoadCorrupt || !strings.HasPrefix(filepath.Base(p.Copy), "settings.json.corrupt-") || filepath.Dir(p.Copy) != filepath.Dir(path) {
		t.Fatalf("problem %+v", p)
	}
	if b, err := os.ReadFile(p.Copy); err != nil || string(b) != broken {
		t.Errorf("copy %q, %v", b, err)
	}
	if info, err := os.Stat(p.Copy); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("copy %v, %v", info, err)
	}
	// The user's retention is unknown: a shorter one would delete runs of the history.
	if got := s.Get().History.RetentionDays; got != MaxRetentionDays {
		t.Errorf("retention %d days", got)
	}
	// Another start before anything is stored, the command line's for one, makes no second copy.
	again, err := Open(path, home, func() AppSettings { return Defaults(home) })
	if err != nil {
		t.Fatal(err)
	}
	if q := again.Problem(); q != p {
		t.Errorf("second start %+v, want %+v", q, p)
	}
	// Storing the same settings replaces the corrupt file.
	if _, err := s.Set(s.Get()); err != nil {
		t.Fatal(err)
	}
	if q := s.Problem(); q != (LoadProblem{}) {
		t.Errorf("problem after a save %+v", q)
	}
	if fixed, _ := Open(path, home, func() AppSettings { return Defaults(home) }); fixed.Problem() != (LoadProblem{}) {
		t.Error("the file is still corrupt after a save")
	}
}

func TestUnreadableFileIsNotReplaced(t *testing.T) {
	s, path, home := newStore(t)
	// A folder in the file's place fails to read on every system, for every user.
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if p := s.Problem(); p != (LoadProblem{Kind: LoadUnreadable}) {
		t.Fatalf("problem %+v", p)
	}
	next := s.Get()
	next.Health.CPUThreshold = 75
	writes := map[string]func() error{
		"Set":    func() error { _, err := s.Set(next); return err },
		"Update": func() error { _, err := s.Update(func(a *AppSettings) { a.Health.CPUThreshold = 75 }); return err },
		"Reset":  func() error { _, err := s.Reset(); return err },
	}
	for name, write := range writes {
		if err := write(); !errors.Is(err, ErrUnreadable) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Once it can be read, a save made from the defaults must not take the place of what it holds.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(home, "keep")
	exclusions, err := json.Marshal([]string{keep})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, `{"version":2,"cleanup":{"exclusions":`+string(exclusions)+`}}`)
	ch, stop := s.Subscribe()
	defer stop()
	<-ch
	got, err := s.Set(next)
	if !errors.Is(err, ErrReloaded) || len(got.Cleanup.Exclusions) != 1 || s.Problem() != (LoadProblem{}) {
		t.Fatalf("Set = %+v, %v", got.Cleanup, err)
	}
	if v := <-ch; len(v.Cleanup.Exclusions) != 1 {
		t.Errorf("subscribers heard %+v", v.Cleanup)
	}
	got.Health.CPUThreshold = 75
	if got, err = s.Set(got); err != nil || len(got.Cleanup.Exclusions) != 1 || got.Health.CPUThreshold != 75 {
		t.Errorf("Set after reading again = %+v, %v", got, err)
	}
}

// A file that could not be copied, or that is gone, at the time of a save has nothing to give back: the save must not say it had.
func TestSetAfterAnUnreadableFileTurnsOutUnusable(t *testing.T) {
	s, path, _ := newStore(t)
	unreadable := func() {
		t.Helper()
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
		s.loaded = false
		if p := s.Problem(); p.Kind != LoadUnreadable {
			t.Fatalf("problem %+v", p)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	unreadable()
	writeFile(t, path, "{")
	next := s.Get()
	next.Health.CPUThreshold = 75
	if _, err := s.Set(next); !errors.Is(err, ErrCorrupt) || s.Problem().Kind != LoadCorrupt || s.Problem().Copy == "" {
		t.Errorf("Set over a corrupt file: %v, problem %+v", err, s.Problem())
	}
	if _, err := s.Set(next); err != nil || s.Problem() != (LoadProblem{}) {
		t.Errorf("the next Set: %v, problem %+v", err, s.Problem())
	}

	unreadable()
	if got, err := s.Set(next); err != nil || got.Health.CPUThreshold != 75 {
		t.Errorf("Set with no file left = %d, %v", got.Health.CPUThreshold, err)
	}
}

func TestIndicatorOrder(t *testing.T) {
	home := t.TempDir()
	s := Defaults(home)
	s.Tray.Order = "gpu cpu unknown gpu"
	s.Tray.Size = "big"
	s.Tray.Spacing = "compact"
	got := Normalize(s, home).Tray
	if got.Order != "gpu cpu memory network disk temperature battery" || got.Size != "" || got.Spacing != "compact" {
		t.Fatal(got)
	}
}
