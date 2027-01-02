package askai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"spruce/apps/spruce/internal/engine/execx"
)

// runner answers each command with do and keeps it.
type runner struct {
	ran []execx.Command
	do  func(ctx context.Context, c execx.Command) (execx.Output, error)
}

func (r *runner) Run(ctx context.Context, c execx.Command) (execx.Output, error) {
	r.ran = append(r.ran, c)
	return r.do(ctx, c)
}

// printing answers every command with out.
func printing(out string) *runner {
	return &runner{do: func(context.Context, execx.Command) (execx.Output, error) {
		return execx.Output{Stdout: []byte(out)}, nil
	}}
}

const answer = `{"owner":"Docker Desktop","what":"Holds\n  images.","consequence":"Volumes are lost.","verdict":"lost"}`

// outputs are what each tool prints around answer.
var outputs = map[string]string{
	"claude": `{"is_error":false,"structured_output":` + answer + `}`,
	"codex":  answer + "\n",
	"agy":    `{"event":"init","conversation_id":"b4e2e40f"}` + "\n" + `{"event":"result","result":{"status":"SUCCESS","structured_output":` + answer + `}}` + "\n",
}

// service is a Service whose home has the programs called names installed, and nothing else to find.
func service(t *testing.T, r execx.Runner, log *slog.Logger, names ...string) *Service {
	t.Helper()
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if err := os.WriteFile(filepath.Join(bin, name), nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	s := New(r, home, log)
	s.getenv = func(string) string { return "" }
	s.only = bin
	return s
}

func question(s *Service) Question {
	return Question{Path: filepath.Join(s.home, "Library", "Docker.raw"), Size: "62 GB", Modified: time.Date(2026, 12, 30, 12, 0, 0, 0, time.Local), Language: "en"}
}

// TestNpmOnWindows: npm puts a batch file in its folder, which takes no quotes, so claude is run from the package itself.
func TestNpmOnWindows(t *testing.T) {
	s := service(t, nil, nil)
	s.goos = "windows"
	program := filepath.Join(s.only, tools[0].npm)
	if err := errors.Join(os.MkdirAll(filepath.Dir(program), 0o700), os.WriteFile(program, nil, 0o700),
		os.WriteFile(filepath.Join(s.only, "claude.cmd"), nil, 0o700), os.WriteFile(filepath.Join(s.only, "codex.cmd"), nil, 0o700)); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"claude": program, "codex": filepath.Join(s.only, "codex.cmd"), "agy": ""} {
		if _, got, _ := s.find(id); got != want {
			t.Errorf("%s is %q, want %q", id, got, want)
		}
	}
}

func TestToolsAreThoseInstalled(t *testing.T) {
	s := service(t, nil, nil, "agy", "claude")
	if got := s.Tools(); !slices.Equal(got, []Tool{{"claude", "Claude"}, {"agy", "Antigravity"}}) {
		t.Errorf("Tools = %v", got)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(s.only, "agy"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := s.Tools(); len(got) != 1 {
			t.Errorf("with a file that is no program: %v", got)
		}
	}
	if _, err := s.Ask(t.Context(), "codex", question(s)); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("asking a tool that is not installed: %v", err)
	}
}

// TestDirs: programs are found outside the short PATH of an app started from the Finder, and never under a relative folder.
func TestDirs(t *testing.T) {
	s := service(t, nil, nil)
	s.only = ""
	first := t.TempDir()
	s.getenv = func(name string) string {
		if name == "PATH" {
			return strings.Join([]string{first, "bin", "", first}, string(os.PathListSeparator))
		}
		return ""
	}
	dirs := s.dirs()
	if dirs[0] != first || !slices.Contains(dirs, filepath.Join(s.home, ".local", "bin")) {
		t.Errorf("dirs = %q", dirs)
	}
	seen := map[string]bool{}
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) || seen[dir] {
			t.Errorf("%q is relative or there twice", dir)
		}
		seen[dir] = true
	}
}

// TestAsk: each tool is asked with the home folder hidden, from an empty folder that says nothing about the user and is gone with the answer, and its answer comes out of what it prints.
func TestAsk(t *testing.T) {
	for id, out := range outputs {
		t.Run(id, func(t *testing.T) {
			var s *Service
			r := &runner{do: func(_ context.Context, c execx.Command) (execx.Output, error) {
				if files, err := os.ReadDir(c.Dir); err != nil || len(files) > 0 {
					t.Errorf("the folder the tool runs in holds %v, %v", files, err)
				}
				if got, err := os.ReadFile(filepath.Join(filepath.Dir(c.Dir), schemaFile)); err != nil || string(got) != schema {
					t.Errorf("the schema: %s, %v", got, err)
				}
				return execx.Output{Stdout: []byte(out)}, nil
			}}
			s = service(t, r, nil, id)
			got, err := s.Ask(t.Context(), id, question(s))
			if want := (Answer{Owner: "Docker Desktop", What: "Holds images.", Consequence: "Volumes are lost.", Verdict: VerdictLost}); err != nil || got != want {
				t.Fatalf("Ask = %+v, %v", got, err)
			}
			cmd := r.ran[0]
			if !cmd.Tree || cmd.Timeout != timeout || strings.HasPrefix(cmd.Dir, s.home) {
				t.Errorf("command %+v", cmd)
			}
			if _, err := os.Stat(filepath.Dir(cmd.Dir)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the folder of the question is left: %v", err)
			}
			if path := cmd.Env[len(cmd.Env)-1]; !strings.HasPrefix(path, "PATH="+s.only+string(os.PathListSeparator)) {
				t.Errorf("the tool's own folder is not first in %s", path)
			}
			if args := strings.Join(cmd.Args, " "); strings.Contains(args, "Docker.raw") {
				t.Errorf("the process list shows the path: %s", args)
			}
			sent := string(cmd.Stdin)
			if strings.Contains(sent, filepath.Dir(question(s).Path)) {
				t.Errorf("the home folder is sent: %s", sent)
			}
			for _, want := range []string{"Docker.raw", "62 GB", "2026-12-30", `"~`} {
				if !strings.Contains(strings.ReplaceAll(sent, `\"`, `"`), want) {
					t.Errorf("%q is not sent: %s", want, sent)
				}
			}
		})
	}
}

// TestPromptMentionsNothing: a path cannot name a file the tool then reads into the question, and still says the same.
func TestPromptMentionsNothing(t *testing.T) {
	s := service(t, nil, nil)
	q := question(s)
	q.Path = filepath.Join(s.home, "x @~", "$skill")
	prompt, err := s.prompt(q)
	if err != nil || strings.ContainsAny(prompt, "@$") {
		t.Fatalf("prompt = %s, %v", prompt, err)
	}
	var item struct{ Path string }
	if err := json.Unmarshal([]byte(prompt[strings.Index(prompt, "{"):]), &item); err != nil || item.Path != s.Hide(q.Path) {
		t.Errorf("the path is sent as %q, %v", item.Path, err)
	}
}

// TestToolsHaveNoMeans pins the options that keep a tool from running a command, reading a file, loading what the user set it up with and keeping the question.
func TestToolsHaveNoMeans(t *testing.T) {
	want := map[string][][]string{
		"claude": {{"--tools", ""}, {"--safe-mode"}, {"--strict-mcp-config"}, {"--no-session-persistence"}},
		"codex": {{"--sandbox", "read-only"}, {"-c", "approval_policy=never"}, {"-c", "features.shell_tool=false"}, {"-c", "features.unified_exec=false"}, {"-c", "agents.enabled=false"}, {"--ephemeral"}, {"--ignore-user-config"},
			{"-c", "project_doc_max_bytes=0"}, {"-c", "include_environment_context=false"}, {"-c", "skills.include_instructions=false"}},
		"agy": {{"--gemini_dir=" + filepath.Join("dir", "agy")}, {"--settings", agySettings}, {"--sandbox"}, {"--no-server"}},
	}
	for _, tool := range tools {
		args := tool.command("prompt", "dir").Args
		for _, run := range want[tool.ID] {
			found := false
			for i := range args {
				found = found || i+len(run) <= len(args) && slices.Equal(args[i:i+len(run)], run)
			}
			if !found {
				t.Errorf("%s runs without %q: %q", tool.ID, run, args)
			}
		}
	}
	if env := tools[0].command("prompt", "dir").Env; !slices.Contains(env, "CLAUDE_CODE_DISABLE_ATTACHMENTS=1") {
		t.Errorf("claude reads mentioned files: %q", env)
	}
	for _, rule := range []string{"command(*)", "read_file(*)", "write_file(*)", "read_url(*)", "mcp(*)"} {
		if !strings.Contains(agySettings, rule) {
			t.Errorf("agy is not denied %s", rule)
		}
	}
}

// failing answers each command with the next of stderr, and with answer once there are no more.
func failing(stderr ...string) *runner {
	n := 0
	return &runner{do: func(_ context.Context, c execx.Command) (execx.Output, error) {
		if n++; n <= len(stderr) {
			return execx.Output{ExitCode: 1, Stderr: []byte(stderr[n-1])}, &execx.ExitError{Command: c.String(), ExitCode: 1, Stderr: stderr[n-1]}
		}
		return execx.Output{Stdout: []byte(answer)}, nil
	}}
}

// TestCodexSignIn: a sign-in kept in the keychain is found, and only looked for there once its file has none.
func TestCodexSignIn(t *testing.T) {
	const signIn = "Error: Not logged in. Run `codex login`"
	keyring := func(c execx.Command) bool { return slices.Contains(c.Args, "cli_auth_credentials_store=keyring") }
	r := failing(signIn)
	s := service(t, r, nil, "codex")
	if _, err := s.Ask(t.Context(), "codex", question(s)); err != nil || len(r.ran) != 2 || keyring(r.ran[0]) || !keyring(r.ran[1]) {
		t.Errorf("a sign-in in the keychain: %v, ran %v", err, r.ran)
	}
	r = failing(signIn, signIn)
	s.runner = r
	if _, err := s.Ask(t.Context(), "codex", question(s)); !errors.Is(err, ErrNoAnswer) || len(r.ran) != 2 {
		t.Errorf("no sign-in: %v, ran %d", err, len(r.ran))
	}
}

func TestAskOutdated(t *testing.T) {
	for id, says := range map[string]string{"claude": "error: unknown option '--safe-mode'", "codex": "error: unexpected argument '--ephemeral' found", "agy": "flags provided but not defined: -no-server"} {
		s := service(t, failing(says), nil, id)
		if _, err := s.Ask(t.Context(), id, question(s)); !errors.Is(err, ErrOutdated) {
			t.Errorf("%s: %v", id, err)
		}
	}
	s := service(t, failing("Error loading config.toml: invalid type: boolean `false`, expected struct AgentRoleToml"), nil, "codex")
	if _, err := s.Ask(t.Context(), "codex", question(s)); !errors.Is(err, ErrOutdated) {
		t.Errorf("codex without agents.enabled: %v", err)
	}
}

// TestAskTakesAWholeAnswer: what a tool left running that holds its output open does not cost the answer, nor does claude's verbose setting.
func TestAskTakesAWholeAnswer(t *testing.T) {
	r := &runner{do: func(context.Context, execx.Command) (execx.Output, error) {
		return execx.Output{Stdout: []byte(`[{"type":"system"},` + outputs["claude"] + `]`)}, fmt.Errorf("claude: %w", exec.ErrWaitDelay)
	}}
	s := service(t, r, nil, "claude")
	if got, err := s.Ask(t.Context(), "claude", question(s)); err != nil || got.Owner != "Docker Desktop" {
		t.Errorf("Ask = %+v, %v", got, err)
	}
}

func TestAskRefusesOtherAnswers(t *testing.T) {
	for _, out := range []string{"", "Please sign in", `{"is_error":true,"structured_output":` + answer + `}`, `{"structured_output":null}`,
		`{"structured_output":{"owner":"","what":" ","consequence":"","verdict":"lost"}}`, `{"structured_output":{"owner":"","what":"x","consequence":"","verdict":"safe"}}`} {
		s := service(t, printing(out), nil, "claude")
		if got, err := s.Ask(t.Context(), "claude", question(s)); !errors.Is(err, ErrNoAnswer) {
			t.Errorf("%q: %+v, %v", out, got, err)
		}
	}
	turned := Answer{What: "a\u202eb\u200bc\u200dd", Verdict: VerdictUnknown}
	if !turned.clean() || turned.What != "abc\u200dd" {
		t.Errorf("text that turns around is %q", turned.What)
	}
	long := Answer{What: strings.Repeat("长", maxText+1), Verdict: VerdictUnknown}
	if !long.clean() || long.What != strings.Repeat("长", maxText)+"…" {
		t.Errorf("a long answer is %d characters", len([]rune(long.What)))
	}
}

// TestAskFails: a tool that fails, takes too long or is stopped says so, and the log names neither the path nor what the tool printed.
func TestAskFails(t *testing.T) {
	var log strings.Builder
	r := &runner{do: func(_ context.Context, c execx.Command) (execx.Output, error) {
		return execx.Output{ExitCode: 1, Stderr: []byte("Docker.raw")}, &execx.ExitError{Command: c.String(), ExitCode: 1, Stderr: "Docker.raw"}
	}}
	s := service(t, r, slog.New(slog.NewTextHandler(&log, nil)), "agy")
	if _, err := s.Ask(t.Context(), "agy", question(s)); !errors.Is(err, ErrNoAnswer) {
		t.Errorf("a failure: %v", err)
	}
	if log.Len() == 0 || strings.Contains(log.String(), "Docker.raw") {
		t.Errorf("log: %s", log.String())
	}

	s = service(t, nil, nil, "claude")
	synctest.Test(t, func(t *testing.T) {
		s.runner = &runner{do: func(ctx context.Context, c execx.Command) (execx.Output, error) {
			ctx, cancel := context.WithTimeout(ctx, c.Timeout)
			defer cancel()
			<-ctx.Done()
			return execx.Output{ExitCode: -1}, ctx.Err()
		}}
		if _, err := s.Ask(t.Context(), "claude", question(s)); !errors.Is(err, ErrTimeout) {
			t.Errorf("a tool that never ends: %v", err)
		}
		ctx, stop := context.WithCancel(t.Context())
		time.AfterFunc(time.Second, stop)
		if _, err := s.Ask(ctx, "claude", question(s)); !errors.Is(err, context.Canceled) {
			t.Errorf("a stopped question: %v", err)
		}
	})
}

func TestHide(t *testing.T) {
	home := filepath.Join(t.TempDir(), "me")
	s := New(nil, home, nil)
	sep := string(filepath.Separator)
	for path, want := range map[string]string{
		home:                                     "~",
		filepath.Join(home, "a", "b"):            "~" + sep + "a" + sep + "b",
		home + "too":                             home + "too",
		filepath.Join(filepath.Dir(home), "..b"): filepath.Join(filepath.Dir(home), "..b"),
		filepath.Join(home, "..b"):               "~" + sep + "..b",
	} {
		if got := s.Hide(path); got != want {
			t.Errorf("Hide(%q) = %q, want %q", path, got, want)
		}
	}
}
