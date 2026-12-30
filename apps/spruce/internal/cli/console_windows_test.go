//go:build windows

package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestAttachConsoleKeepsForwardedStreams runs AttachConsole with the streams Spruce.com forwards when its own output is redirected: a pipe, a file and NUL are kept, as the reader of each waits for what is written there.
func TestAttachConsoleKeepsForwardedStreams(t *testing.T) {
	r, pipe, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer pipe.Close()
	file, err := os.Create(filepath.Join(t.TempDir(), "out.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()

	stdout, stderr := os.Stdout, os.Stderr
	defer func() { os.Stdout, os.Stderr = stdout, stderr }()
	for _, c := range []struct {
		name     string
		out, err *os.File
	}{
		{"pipes", pipe, pipe},
		{"a file and a pipe", file, pipe},
		{"NUL", null, null},
	} {
		os.Stdout, os.Stderr = c.out, c.err
		AttachConsole()
		if os.Stdout != c.out || os.Stderr != c.err {
			t.Errorf("%s: AttachConsole replaced a forwarded stream", c.name)
		}
	}
	if s := streamOf(null); !s.redirected || s.console {
		t.Errorf("NUL = %+v, want a redirected stream that is no console", s)
	}
	if s := streamOf(pipe); !s.redirected || s.console {
		t.Errorf("pipe = %+v, want a redirected stream that is no console", s)
	}
}

// TestAttachConsoleHearsInterrupts runs a copy of the test without a console of its own, as Windows starts Spruce.exe, which joins this one's with AttachConsole. The first Ctrl+Break reaches Interrupted and leaves it running to finish its work; one that never finishes is ended by the second.
func TestAttachConsoleHearsInterrupts(t *testing.T) {
	if dir := os.Getenv("SPRUCE_TEST_INTERRUPTED"); dir != "" {
		AttachConsole()
		if err := os.WriteFile(filepath.Join(dir, "ready"), nil, 0o600); err != nil {
			os.Exit(2)
		}
		select {
		case <-Interrupted():
		case <-time.After(20 * time.Second):
			os.Exit(3)
		}
		if err := os.WriteFile(filepath.Join(dir, "heard"), nil, 0o600); err != nil {
			os.Exit(2)
		}
		if os.Getenv("SPRUCE_TEST_HANGS") != "" {
			time.Sleep(20 * time.Second)
			os.Exit(4)
		}
		time.Sleep(200 * time.Millisecond)
		os.Exit(7)
	}
	// Fails when the tests have a console already, which is as good.
	_, _, _ = kernel32.NewProc("AllocConsole").Call()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, hangs string
		events      int
		code        uint32
	}{{"finishes", "", 1, 7}, {"hangs", "1", 2, 0xC000013A}} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			waitFor := func(name string) {
				t.Helper()
				for end := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
					if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
						return
					}
					if time.Now().After(end) {
						t.Fatalf("no %q from the copy", name)
					}
				}
			}
			cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestAttachConsoleHearsInterrupts$")
			cmd.Env = append(os.Environ(), "SPRUCE_TEST_INTERRUPTED="+dir, "SPRUCE_TEST_HANGS="+c.hangs)
			// A group of its own takes Ctrl+Break without the tests, which share the console, getting it too.
			cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			for _, after := range []string{"ready", "heard"}[:c.events] {
				waitFor(after)
				if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(cmd.Process.Pid)); err != nil {
					t.Fatal(err)
				}
			}
			var exit *exec.ExitError
			if err := cmd.Wait(); !errors.As(err, &exit) || uint32(exit.ExitCode()) != c.code {
				t.Errorf("the copy ended with %v, want exit code %#x", err, c.code)
			}
		})
	}
}
