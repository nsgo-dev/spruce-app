package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"spruce/apps/spruce/internal/engine/settings"
)

func unzip(t *testing.T, b []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Close()
		files[f.Name] = string(text)
	}
	return files
}

func crashText(text string) DiagnosticsCrash {
	return DiagnosticsCrash{Open: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(text)), nil }}
}

func TestDiagnosticsBundle(t *testing.T) {
	logs := t.TempDir()
	for name, text := range map[string]string{
		"spruce.log":   "msg=scan path=/Users/mia/Library/Caches\n",
		"spruce.log.1": "older\n",
		"history.json": "not for export",
	} {
		if err := os.WriteFile(filepath.Join(logs, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A log that is there but is no file to read.
	if err := os.Mkdir(filepath.Join(logs, "spruce.log.2"), 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := DiagnosticsBundle(DiagnosticsSource{
		Info:     DiagnosticsInfo{Version: "1.2.3", Created: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), OS: "macOS", Arch: "arm64", FullDiskAccess: "denied"},
		Settings: settings.Defaults("/Users/mia"),
		LogsDir:  logs,
		Home:     "/Users/mia",
		Crashes: []DiagnosticsCrash{
			crashText("panic: open /Users/mia/x"),
			{Open: func() (io.ReadCloser, error) { return nil, errors.New("gone") }},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	files := unzip(t, b)
	names := make([]string, 0, len(files))
	for name, text := range files {
		names = append(names, name)
		if strings.Contains(text, "mia") {
			t.Errorf("%s names the user: %s", name, text)
		}
	}
	slices.Sort(names)
	if want := []string{"crashes/crash-1.txt", "info.json", "logs/spruce.log", "logs/spruce.log.1", "settings.json"}; !slices.Equal(names, want) {
		t.Errorf("files %q, want %q", names, want)
	}
	if got := files["logs/spruce.log"]; got != "msg=scan path=~/Library/Caches\n" {
		t.Errorf("log %q", got)
	}
	if got := files["crashes/crash-1.txt"]; got != "panic: open ~/x" {
		t.Errorf("crash %q", got)
	}
	var info DiagnosticsInfo
	if err := json.Unmarshal([]byte(files["info.json"]), &info); err != nil {
		t.Fatal(err)
	}
	if info.Version != "1.2.3" || info.FullDiskAccess != "denied" || !slices.Equal(info.Unreadable, []string{"spruce.log.2", "crashes/crash-2.txt"}) {
		t.Errorf("info %+v", info)
	}
	var stored settings.AppSettings
	if err := json.Unmarshal([]byte(files["settings.json"]), &stored); err != nil {
		t.Fatalf("settings.json: %v", err)
	}
}

func TestDiagnosticsWithoutLogs(t *testing.T) {
	b, err := DiagnosticsBundle(DiagnosticsSource{LogsDir: filepath.Join(t.TempDir(), "none"), Home: "/Users/mia"})
	if err != nil {
		t.Fatal(err)
	}
	files := unzip(t, b)
	if len(files) != 2 || strings.Contains(files["info.json"], "unreadable") {
		t.Errorf("files %v", files)
	}
}

func TestHomeHider(t *testing.T) {
	const mac, win = "/Users/mia", `C:\Users\Mia Bell`
	for _, c := range []struct{ home, text, want string }{
		{mac, "/Users/mia", "~"},
		{mac, "/Users/mia/a /Users/mia/b", "~/a ~/b"},
		{mac, "/Users/mia /Users/mia", "~ ~"},
		{mac, "/users/MIA/a", "~/a"},
		{mac, `{"p":"\/Users\/mia\/a"}`, `{"p":"~\/a"}`},
		{mac, "file:///Users/mia/a", "file:~/a"},
		{mac, "/Users/mia: denied", "~: denied"},
		// Someone else's folder that starts the same.
		{mac, "/Users/miaow/a /Users/mia-2 /Users/mia_b", "/Users/miaow/a /Users/mia-2 /Users/mia_b"},
		{mac, "/Users/miaé", "/Users/miaé"},
		{mac, "/Users/other/mia", "/Users/other/mia"},
		{win, `C:\Users\Mia Bell\AppData`, `~\AppData`},
		{win, `{"p":"C:\\Users\\Mia Bell\\AppData"}`, `{"p":"~\\AppData"}`},
		{win, `c:/users/mia bell/AppData`, `~/AppData`},
		{win, `C:\Users\MIABEL~1\AppData\Local\Temp`, `~\AppData\Local\Temp`},
		{win, `C:\Users\Mia Bellamy`, `C:\Users\Mia Bellamy`},
		{win, `D:\Users\Mia Bell`, `D:\Users\Mia Bell`},
		{`C:\Users\R&D`, `{"p":"C:\\Users\\R\u0026D\\a"}`, `{"p":"~\\a"}`},
		{`C:\Users\美亚`, `C:\Users\美亚\桌面`, `~\桌面`},
		{`\\nas\home\mia`, `\\nas\home\mia\a`, `~\a`},
		{"/Users/a.b", "/Users/axb/c", "/Users/axb/c"},
		{"", "/Users/mia", "/Users/mia"},
		{"/", "/Users/mia", "/Users/mia"},
	} {
		if got := string(homeHider(c.home)([]byte(c.text))); got != c.want {
			t.Errorf("home %s: %s became %s, want %s", c.home, c.text, got, c.want)
		}
	}
}
