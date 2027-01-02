package program

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

const childEnv = "SPRUCE_TEST_EXECUTABLES_CHILD"

// TestExecutablesChild is the program TestExecutables starts: it runs until its input ends.
func TestExecutablesChild(t *testing.T) {
	if os.Getenv(childEnv) == "" {
		t.Skip("only runs as the child of TestExecutables")
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func TestExecutables(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// A copy of this program, since macOS ends copies of its own at once.
	started := filepath.Join(dir, "child")
	if out, err := exec.CommandContext(t.Context(), "/bin/cp", self, started).CombinedOutput(); err != nil {
		t.Fatalf("cp: %v: %s", err, out)
	}
	child := exec.CommandContext(t.Context(), started, "-test.run=^TestExecutablesChild$")
	child.Env = append(os.Environ(), childEnv+"=1")
	input, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	exes, err := Executables(t.Context())
	if err != nil {
		t.Error(err)
	}
	for _, want := range []string{self, started} {
		if !slices.Contains(exes, want) {
			t.Errorf("%q is not among %d programs", want, len(exes))
		}
	}

	_ = input.Close()
	if err := child.Wait(); err != nil {
		t.Errorf("child: %v", err)
	}
	if exes, err = Executables(t.Context()); err != nil || slices.Contains(exes, started) {
		t.Errorf("the ended child is still listed (%v)", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if exes, err := Executables(ctx); !errors.Is(err, context.Canceled) || exes != nil {
		t.Errorf("a cancelled list gives %d programs and %v", len(exes), err)
	}
}
