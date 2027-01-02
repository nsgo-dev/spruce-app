package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/elevate"
	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/schedule"
	"spruce/apps/spruce/internal/host/loginitem"
	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/testlang"
)

// TestMain hands the main thread to the platform under go tool nsgo test -target, with the fonts of the app, which main gives nsgo.Run, so screenshots look as the app does; headless it only runs the tests.
func TestMain(m *testing.M) {
	if runtime.GOOS == "darwin" {
		for _, path := range fonts {
			data, err := os.ReadFile(filepath.Join("resources", path))
			if err == nil {
				err = nsgotest.RegisterFont(data)
			}
			if err != nil {
				panic(err)
			}
		}
	}
	nsgotest.Main(m)
}

// TestCommandLineDetection checks launchKindOf, which main switches on: the elevated child, then the command line, then the app. The command line must never take the elevated child's arguments nor any the app is started with (Finder, Explorer, the login item, NSGo's own flags, the single-instance hand-off passes none).
func TestCommandLineDetection(t *testing.T) {
	const (
		child   = launchChild
		command = launchCommand
		gui     = launchApp
	)
	for _, c := range []struct {
		args []string
		want launchKind
	}{
		{nil, gui},
		{[]string{loginitem.LoginArg}, gui},
		{[]string{"--nsgo-dev"}, gui},
		{[]string{"--nsgo-dev", loginitem.LoginArg}, gui},
		{[]string{"-psn_0_4242"}, gui},
		{[]string{`C:\Users\u\Downloads\Spruce.exe`}, gui},
		{[]string{"--json"}, gui},
		{[]string{elevate.Flag, "--tasks", "dns"}, child},
		{[]string{elevate.Flag, "--tasks", "dns", "--out", "/tmp/x"}, child},
		{[]string{elevate.Flag, "scan"}, child},
		{[]string{"scan"}, command},
		{[]string{"recommendations", "--json"}, command},
		{[]string{"list"}, command},
		{[]string{"clean", "--dry-run"}, command},
		{[]string{"projects"}, command},
		{[]string{"history", "--limit", "5"}, command},
		{[]string{"restore", "20261115T090000Z-0001"}, command},
		{[]string{"help", "clean"}, command},
		{[]string{"version"}, command},
		{[]string{"--help"}, command},
		{[]string{"-h"}, command},
		{[]string{"scan", elevate.Flag}, command},
		// A word that only looks like a command is the command line, which reports it unknown instead of opening the app.
		{[]string{"scna"}, command},
		{[]string{"clean-up", "--yes"}, command},
		{[]string{"scan2"}, command},
		{[]string{"Scan"}, gui},
		{[]string{"2scan"}, gui},
		{[]string{"scan_all"}, gui},
		{[]string{"/Applications/Spruce.app"}, gui},
		{[]string{"Spruce.exe"}, gui},
		{[]string{""}, gui},
	} {
		if got := launchKindOf(c.args); got != c.want {
			t.Errorf("%q starts %d, want %d", c.args, got, c.want)
		}
	}
}

func TestEnsureWorkingDirFallsBackToExecutableDir(t *testing.T) {
	exeDir := t.TempDir()
	var got string
	getwd := func() (string, error) { return "", errors.New("working directory was removed") }
	chdir := func(path string) error {
		got = path
		return nil
	}
	if err := ensureWorkingDirWith(filepath.Join(exeDir, "Spruce.exe"), getwd, chdir); err != nil {
		t.Fatal(err)
	}
	if got != exeDir {
		t.Fatalf("working directory = %q, want %q", got, exeDir)
	}
}

// interruptChildEnv makes TestInterruptChild act as the command line's process for TestInterruptContext.
const interruptChildEnv = "SPRUCE_TEST_INTERRUPT_CHILD"

// TestInterruptContext checks the command line's signals in a child process: the first SIGINT cancels the context without ending the process, a further one ends it.
func TestInterruptContext(t *testing.T) {
	if runtime.GOOS == "windows" || nsgotest.Target() != "" {
		t.Skip("sends POSIX signals to a child test process")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestInterruptChild$", "-test.count=1")
	cmd.Env = append(os.Environ(), interruptChildEnv+"=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	lines := bufio.NewScanner(out)
	expect := func(want string) {
		t.Helper()
		for lines.Scan() {
			if lines.Text() == want {
				return
			}
		}
		t.Fatalf("the child never printed %q", want)
	}
	expect("ready")
	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	expect("cancelled")
	// The default behaviour comes back in a goroutine right after the cancel, so keep interrupting until the child ends.
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			if cmd.ProcessState.ExitCode() != -1 {
				t.Fatalf("the child exited by itself (%v): a further SIGINT was swallowed", err)
			}
			return
		case <-tick.C:
			_ = cmd.Process.Signal(syscall.SIGINT)
		}
	}
}

// TestInterruptChild is the child process of TestInterruptContext and does nothing in a normal run.
func TestInterruptChild(t *testing.T) {
	if os.Getenv(interruptChildEnv) != "1" {
		t.Skip("child process of TestInterruptContext")
	}
	ctx, stop := interruptContext()
	defer stop()
	fmt.Println("ready")
	<-ctx.Done()
	fmt.Println("cancelled")
	time.Sleep(10 * time.Second)
}

// TestEndWaitsOnlyForAnAppThatRan: a second copy, or an errand of the installer's, returns from nsgo.Run without the app function having run, and must not wait for background work that never started.
func TestEndWaitsOnlyForAnAppThatRan(t *testing.T) {
	newSession := func() *session {
		s := &session{log: slog.New(slog.DiscardHandler)}
		s.app(shell.Deps{Activity: schedule.NewActivity(nil), Background: []func(context.Context){func(context.Context) {}}})
		return s
	}
	const grace = 300 * time.Millisecond
	start := time.Now()
	newSession().end(time.Minute, time.Minute)
	// Nothing wired at all, as on Windows.
	(&session{log: slog.New(slog.DiscardHandler)}).end(time.Minute, time.Minute)
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("waited %v for an app that never ran", d)
	}

	ran := newSession()
	ran.ran.Store(true)
	start = time.Now()
	ran.end(time.Minute, grace)
	if d := time.Since(start); d < grace {
		t.Errorf("waited %v for background work still running, want %v", d, grace)
	}
}

// openEnv is an env whose data folder, like os.UserConfigDir's, lies in a temporary folder.
func openEnv(t *testing.T) env {
	t.Helper()
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("USERPROFILE", base)
	t.Setenv("AppData", filepath.Join(base, "AppData"))
	e, err := locate()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(e.dataDir, base) {
		t.Fatalf("data folder %s outside the test's %s", e.dataDir, base)
	}
	e.runner, e.tasks, e.log = execx.OSRunner{}, maintenance.PlatformTasks(), slog.New(slog.DiscardHandler)
	return e
}

// TestNothingIsMadeBeforeTheAppFunctionRuns: finding the folders and building the app function leaves no trace, since an uninstaller's run of Spruce gets no further.
func TestNothingIsMadeBeforeTheAppFunctionRuns(t *testing.T) {
	e := openEnv(t)
	_ = (&session{log: e.log}).open(e)
	if _, err := os.Lstat(e.dataDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the data folder is there: %v", err)
	}
}

// TestOpenShowsAnUnusableDataFolder: the app function that makes the data folder shows the failure in the window instead of the app, and leaves end nothing to wait for.
func TestOpenShowsAnUnusableDataFolder(t *testing.T) {
	e := openEnv(t)
	if err := os.MkdirAll(filepath.Dir(e.dataDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.dataDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	s := &session{log: slog.New(slog.NewTextHandler(&logged, nil))}
	a := testlang.StartApp(t, s.open(e), nsgotest.Size(1280, 820))
	a.WaitFor("id:startup-failure", 10*time.Second)
	a.Find("text:无法使用数据文件夹：" + e.dataDir + "。请检查磁盘空间和文件夹权限。")
	if s.ran.Load() {
		t.Error("the app counts as run")
	}
	if !strings.Contains(logged.String(), "level=ERROR msg=start") {
		t.Errorf("log %q", logged.String())
	}
}

func TestUIFailuresAreLogged(t *testing.T) {
	var logged bytes.Buffer
	s := &session{log: slog.New(slog.NewTextHandler(&logged, nil))}
	s.uiFailed(fmt.Errorf("mount: %w", &core.PanicError{Value: "boom", Stack: []byte("goroutine 1 [running]")}))
	s.uiFailed(errors.New("no window"))
	for _, want := range []string{`panic=boom stack="goroutine 1 [running]"`, `err="no window"`} {
		if !strings.Contains(logged.String(), want) {
			t.Errorf("the log lacks %s: %s", want, logged.String())
		}
	}
}

// TestOnlyWindowsUpdatesWaitForTheCommandLine: only the setup there ends other processes.
func TestOnlyWindowsUpdatesWaitForTheCommandLine(t *testing.T) {
	free := func() (func() error, bool, error) { return func() error { return nil }, true, nil }
	held := func() (func() error, bool, error) { return nil, false, nil }
	if cleanElsewhere("darwin", schedule.NewActivity(held)) != nil {
		t.Error("macOS waits for the command line")
	}
	if !cleanElsewhere("windows", schedule.NewActivity(held))() || cleanElsewhere("windows", schedule.NewActivity(free))() {
		t.Error("the probe does not follow the clean lock")
	}
}

// TestLanguageIn: the command line reads the chosen language from the settings file alone, and a file that is missing or damaged leaves it to the environment, without being touched.
func TestLanguageIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if got := languageIn(path); got != "" {
		t.Errorf("without a file: %q", got)
	}
	for content, want := range map[string]string{
		`{"version":2,"general":{"language":"en"}}`:      "en",
		`{"version":2,"general":{"language":"zh-Hans"}}`: "zh-Hans",
		`{"version":2,"general":{"language":""}}`:        "",
		`{"version":2}`:      "",
		`{"general":{"langu`: "",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := languageIn(path); got != want {
			t.Errorf("%s: %q, want %q", content, got, want)
		}
		if after, err := os.ReadFile(path); err != nil || string(after) != content {
			t.Errorf("%s: the file changed to %q, %v", content, after, err)
		}
	}
}
