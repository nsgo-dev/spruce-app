package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/host/logfile"
)

// DiagnosticsInfo is info.json of the export: what the app runs on.
type DiagnosticsInfo struct {
	Version        string    `json:"version"`
	Created        time.Time `json:"created"`
	OS             string    `json:"os"`
	OSVersion      string    `json:"osVersion"`
	Arch           string    `json:"arch"`
	FullDiskAccess string    `json:"fullDiskAccess"`
	Notifications  string    `json:"notifications"`
	// Unreadable names the files of the export that could not be read; DiagnosticsBundle sets it.
	Unreadable []string `json:"unreadable,omitempty"`
}

// DiagnosticsCrash is a crash report to export: Open returns its text, which the export closes. Exporting leaves the report pending.
type DiagnosticsCrash struct {
	Time time.Time
	Open func() (io.ReadCloser, error)
}

// DiagnosticsSource is what an export holds. The history, the undo records, the size snapshots and the overview cache are not in it, as they list the user's files.
type DiagnosticsSource struct {
	Info     DiagnosticsInfo
	Settings settings.AppSettings
	LogsDir  string
	Crashes  []DiagnosticsCrash
	// Home is the user's folder, which the export writes as ~ wherever it appears.
	Home string
}

// DiagnosticsBundle returns the export as a zip file. It writes nothing to disk and sends nothing. A file that cannot be read is named in info.json and the others are still exported.
func DiagnosticsBundle(src DiagnosticsSource) ([]byte, error) {
	hide := homeHider(src.Home)
	info := src.Info
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name string, at time.Time, text []byte) error {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: at})
		if err != nil {
			return err
		}
		_, err = w.Write(hide(text))
		return err
	}
	addJSON := func(name string, v any) error {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		return add(name, info.Created, append(b, '\n'))
	}

	if err := addJSON("settings.json", src.Settings); err != nil {
		return nil, err
	}
	for _, name := range logfile.Names() {
		text, at, err := readLog(filepath.Join(src.LogsDir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			info.Unreadable = append(info.Unreadable, name)
			continue
		}
		if err := add("logs/"+name, at, text); err != nil {
			return nil, err
		}
	}
	for i, c := range src.Crashes {
		name := "crashes/crash-" + strconv.Itoa(i+1) + ".txt"
		text, err := readCrash(c)
		if err != nil {
			info.Unreadable = append(info.Unreadable, name)
			continue
		}
		if err := add(name, c.Time, text); err != nil {
			return nil, err
		}
	}
	if err := addJSON("info.json", info); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func readLog(path string) ([]byte, time.Time, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	if !st.Mode().IsRegular() {
		return nil, time.Time{}, errors.New("not a regular file")
	}
	text, err := os.ReadFile(path)
	return text, st.ModTime(), err
}

func readCrash(c DiagnosticsCrash) ([]byte, error) {
	r, err := c.Open()
	if err != nil {
		return nil, err
	}
	text, err := io.ReadAll(r)
	return text, errors.Join(err, r.Close())
}

// homeHider returns a function that writes the home folder as ~ in a text. It finds the folder with either slash, with the slashes and letters escaped as JSON and quoted log values escape them, in any letter case (both systems ignore it), and by the short name Windows gives a long folder name in TEMP. A longer name that only starts like the user's is left alone.
func homeHider(home string) func([]byte) []byte {
	parts := strings.FieldsFunc(home, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		return func(b []byte) []byte { return b }
	}
	windows := !strings.HasPrefix(home, "/")
	for i, part := range parts {
		forms := []string{regexp.QuoteMeta(part)}
		if b, err := json.Marshal(part); err == nil {
			forms = append(forms, regexp.QuoteMeta(string(b[1:len(b)-1])))
		}
		q := strconv.Quote(part)
		forms = append(forms, regexp.QuoteMeta(q[1:len(q)-1]))
		if windows && i > 0 {
			if short := shortNameStem(part); short != "" {
				forms = append(forms, regexp.QuoteMeta(short)+`~[0-9]`)
			}
		}
		parts[i] = "(?:" + strings.Join(forms, "|") + ")"
	}
	const slash = `[/\\]+`
	expr := `(?i)`
	if !windows || strings.HasPrefix(home, `\\`) {
		expr += slash
	}
	// The character after the name decides whether the name ends there; it goes back into the text.
	re := regexp.MustCompile(expr + strings.Join(parts, slash) + `([^\pL\pN_-]|$)`)
	return func(b []byte) []byte { return re.ReplaceAll(b, []byte("~$1")) }
}

// shortNameStem is the part before the ~ in the 8.3 name Windows makes for a folder name, "" for a name it keeps.
func shortNameStem(name string) string {
	stem := strings.NewReplacer(" ", "", ".", "").Replace(name)
	if stem == name && len(name) <= 8 {
		return ""
	}
	if r := []rune(stem); len(r) > 6 {
		stem = string(r[:6])
	}
	return stem
}

// Diagnostics makes the export of 设置 → 关于.
type Diagnostics struct {
	Version, Home, LogsDir string
	Settings               func() settings.AppSettings
	System                 func(ctx context.Context) sysinfo.SystemInfo
	Log                    *slog.Logger
}

// Bundle returns the export with the pending crash reports and whether the user lets Spruce send notifications, which only the app's scope knows.
func (d *Diagnostics) Bundle(ctx context.Context, crashes []DiagnosticsCrash, notifications string) ([]byte, error) {
	access, _ := Permissions{}.FullDiskAccess()
	sys := d.System(ctx)
	version := d.Version
	if version == "" {
		version = "development"
	}
	b, err := DiagnosticsBundle(DiagnosticsSource{
		Info: DiagnosticsInfo{Version: version, Created: time.Now(), OS: sys.OSName, OSVersion: strings.TrimSpace(sys.OSVersion + " " + sys.OSBuild), Arch: runtime.GOARCH,
			FullDiskAccess: string(access), Notifications: notifications},
		Settings: d.Settings(), LogsDir: d.LogsDir, Crashes: crashes, Home: d.Home,
	})
	if err != nil {
		d.Log.Error("export diagnostics", "err", err)
		return nil, fail(msg.New("app.diagnosticsFailed", nil))
	}
	return b, nil
}
