package settings_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
)

// exporter is a settings.Diagnostics that returns bundle or err and records what it was asked with.
type exporter struct {
	mu            sync.Mutex
	err           error
	notifications []string
	crashes       int
}

func (e *exporter) Bundle(_ context.Context, crashes []app.DiagnosticsCrash, notifications string) ([]byte, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.notifications = append(e.notifications, notifications)
	e.crashes += len(crashes)
	return []byte("zip bytes"), e.err
}

func (e *exporter) calls() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.notifications)
}

// export opens the dialog of 诊断信息 and confirms it.
func (p *page) export() {
	p.t.Helper()
	p.tab("about")
	p.Press("id:export-diagnostics")
	p.WaitFor("id:diagnostics-dialog", wait)
	p.Press("id:diagnostics-dialog >> role:button 导出…")
}

func TestDiagnosticsAreExportedOnceConfirmed(t *testing.T) {
	e := &exporter{}
	p := start(t, options{diagnostics: e})
	path := filepath.Join(t.TempDir(), "report.zip")
	p.SaveFile = func(nsgotest.FileSave) string { return path }

	p.tab("about")
	p.Press("id:export-diagnostics")
	p.WaitFor("id:diagnostics-dialog", wait)
	p.Find("id:diagnostics-dialog >> text:文件只保存到你选择的位置，不会上传")
	if e.calls() != 0 || len(p.Saves) != 0 {
		t.Fatal("the export was made before it was confirmed")
	}
	p.Press("id:diagnostics-dialog >> role:button 导出…")
	p.WaitFor("id:reveal-diagnostics", wait)
	if got := p.Saves[0].Name; got != "Spruce-diagnostics-2026-11-14.zip" {
		t.Errorf("saved as %q", got)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "zip bytes" {
		t.Errorf("the file holds %q, %v", b, err)
	}
	p.Press("id:reveal-diagnostics")
	p.WaitUntil(wait, func() bool { return len(p.files.Revealed()) == 1 })
	if got := p.files.Revealed()[0]; got != path {
		t.Errorf("revealed %q, want %q", got, path)
	}
}

// The export takes the crash reports along: once it is saved the next start does not bring them up again, and until then they stay.
func TestExportedCrashReportsAreRemoved(t *testing.T) {
	e := &exporter{}
	p := start(t, options{diagnostics: e})
	dir := filepath.Join(p.root.LogsDir(), "crashes")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(dir, "report-1.log")
	if err := os.WriteFile(report, []byte(`{"platform":"darwin","version":"1","build":"1","kind":"go"}`+"\npanic: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	saved := ""
	p.SaveFile = func(nsgotest.FileSave) string { return saved }
	p.export()
	p.WaitUntil(wait, func() bool { return len(p.Saves) == 1 })
	p.WaitUntil(wait, func() bool { return p.Enabled("id:export-diagnostics") })
	if _, err := os.Stat(report); err != nil {
		t.Fatalf("a cancelled save removed the report: %v", err)
	}
	saved = filepath.Join(t.TempDir(), "report.zip")
	p.export()
	p.WaitFor("id:reveal-diagnostics", wait)
	if _, err := os.Stat(report); !os.IsNotExist(err) {
		t.Errorf("the report is still pending after its export: %v", err)
	}
	if e.crashes != 2 {
		t.Errorf("%d crash reports exported in two exports, want one each", e.crashes)
	}
}

func TestCancellingTheDiagnosticsSave(t *testing.T) {
	e := &exporter{}
	p := start(t, options{diagnostics: e})
	p.export()
	p.WaitUntil(wait, func() bool { return len(p.Saves) == 1 && p.Enabled("id:export-diagnostics") })
	if p.Exists("id:reveal-diagnostics") || p.text("diagnostics-error") != "" {
		t.Error("cancelling the save says something about it")
	}
}

func TestDiagnosticsFailuresShow(t *testing.T) {
	t.Run("bundle", func(t *testing.T) {
		p := start(t, options{diagnostics: &exporter{err: errors.New("没能准备")}})
		p.export()
		if got := p.WaitFor("id:diagnostics-error", wait).Text; got != "没能保存诊断信息：没能准备" {
			t.Errorf("error %q", got)
		}
		if len(p.Saves) != 0 || !p.Enabled("id:export-diagnostics") {
			t.Error("a failed export went on to the save, or cannot be tried again")
		}
	})
	t.Run("save", func(t *testing.T) {
		p := start(t, options{diagnostics: &exporter{}})
		p.SetPickError(errors.New("disk full"))
		p.export()
		if got := p.WaitFor("id:diagnostics-error", wait).Text; !strings.HasPrefix(got, "没能保存诊断信息：") {
			t.Errorf("error %q", got)
		}
	})
}
