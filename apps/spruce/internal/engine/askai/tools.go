package askai

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"spruce/apps/spruce/internal/engine/execx"
)

// Tool is a command line tool that can answer.
type Tool struct {
	// ID is also the name of its program.
	ID, Name string
}

// tool is how a Tool is asked.
type tool struct {
	Tool
	// script is set when the arguments are plain words, so the tool can also be a batch file of npm's on Windows, where quotes do not pass safely.
	script bool
	// npm is where npm keeps the program a batch file of its own starts, for a tool that is not a script.
	npm string
	// command is the question without the program and its place; dir is the folder of the question, with the schema in it, and extra are the options retry gave.
	command func(prompt, dir string, extra ...string) execx.Command
	// retry, when set, is the options to run again with after a failure that printed stderr before anything was sent, none when there is nothing to try.
	retry func(stderr string) []string
	// answer reads what the tool printed.
	answer func(stdout []byte) (Answer, error)
}

// tools are the tools known, the fastest first, each with the options that take its means away (see the package documentation). TestRealTools checks them against the tools installed.
var tools = []tool{
	{
		Tool: Tool{ID: "claude", Name: "Claude"},
		npm:  filepath.Join("node_modules", "@anthropic-ai", "claude-code", "bin", "claude.exe"),
		command: func(prompt, _ string, _ ...string) execx.Command {
			return execx.Command{Stdin: []byte(prompt), Env: []string{"CLAUDE_CODE_DISABLE_ATTACHMENTS=1"}, Args: []string{"-p", "--safe-mode", "--tools", "", "--strict-mcp-config",
				"--no-session-persistence", "--effort", "low", "--output-format", "json", "--json-schema", schema}}
		},
		answer: func(stdout []byte) (Answer, error) {
			// With the user's verbose setting on it prints every event, the report last.
			var events []json.RawMessage
			if json.Unmarshal(stdout, &events) == nil && len(events) > 0 {
				stdout = events[len(events)-1]
			}
			return structured(stdout)
		},
	},
	{
		Tool:   Tool{ID: "codex", Name: "Codex"},
		script: true,
		command: func(prompt, dir string, extra ...string) execx.Command {
			args := []string{"exec", "--ephemeral", "--ignore-user-config", "--ignore-rules", "--skip-git-repo-check", "--sandbox", "read-only", "--color", "never",
				"--output-schema", filepath.Join(dir, schemaFile)}
			settings := []string{"approval_policy=never", "model_reasoning_effort=low", "web_search=disabled", "project_doc_max_bytes=0", "include_environment_context=false", "skills.include_instructions=false",
				// The features below take sub-agents from older models only.
				"agents.enabled=false"}
			// As settings rather than --disable, which versions without one of these features refuse.
			for _, feature := range []string{"shell_tool", "unified_exec", "view_image", "apps", "plugins", "hooks", "browser_use", "in_app_browser", "computer_use", "image_generation", "multi_agent", "multi_agent_v2",
				"code_mode_host", "goals", "tool_suggest"} {
				settings = append(settings, "features."+feature+"=false")
			}
			for _, set := range append(settings, extra...) {
				args = append(args, "-c", set)
			}
			return execx.Command{Stdin: []byte(prompt), Args: append(args, "-")}
		},
		retry: func(stderr string) []string {
			// Without the user's settings it looks for the sign-in in its file alone. It cannot look in both: saving a sign-in would then move it to the keychain.
			if strings.Contains(stderr, "Not logged in") {
				return []string{"cli_auth_credentials_store=keyring"}
			}
			return nil
		},
		answer: func(stdout []byte) (a Answer, err error) {
			err = json.Unmarshal(stdout, &a)
			return a, err
		},
	},
	{
		Tool: Tool{ID: "agy", Name: "Antigravity"},
		command: func(prompt, dir string, _ ...string) execx.Command {
			line, _ := json.Marshal(map[string]any{"event": "user", "message": map[string]string{"role": "user", "content": prompt}})
			// gemini_dir, which its help leaves out, is where it keeps its settings, hooks, servers, rules and conversations; the sign-in is elsewhere.
			return execx.Command{Stdin: append(line, '\n'), Args: []string{"--gemini_dir=" + filepath.Join(dir, "agy"), "--settings", agySettings, "--sandbox", "--no-server", "--disable-slash-commands", "--effort", "low",
				"--input-format", "stream-json", "--output-format", "stream-json", "--json-schema", filepath.Join(dir, schemaFile), "--print", ""}}
		},
		answer: func(stdout []byte) (Answer, error) {
			// One event per line, the one with the report near the end.
			for line := range bytes.Lines(stdout) {
				var event struct {
					Event  string          `json:"event"`
					Result json.RawMessage `json:"result"`
				}
				if json.Unmarshal(line, &event) == nil && event.Event == "result" {
					return structured(event.Result)
				}
			}
			return Answer{}, errors.New("no result")
		},
	},
}

// agySettings deny agy's tools, whatever rules it comes with.
const agySettings = `{"permissions":{"allow":[],"deny":["command(*)","read_file(*)","write_file(*)","read_url(*)","mcp(*)"]},"toolPermission":"strict","allowNonWorkspaceAccess":false}`

// structured reads the answer out of the report claude and agy print around it.
func structured(report []byte) (Answer, error) {
	var out struct {
		Answer *Answer `json:"structured_output"`
		Failed bool    `json:"is_error"`
	}
	if err := json.Unmarshal(report, &out); err != nil {
		return Answer{}, err
	}
	if out.Answer == nil || out.Failed {
		return Answer{}, errors.New("no structured output")
	}
	return *out.Answer, nil
}

// Tools returns the tools installed, in the order of tools.
func (s *Service) Tools() []Tool {
	var found []Tool
	dirs := s.dirs()
	for _, t := range tools {
		if s.locate(t, dirs) != "" {
			found = append(found, t.Tool)
		}
	}
	return found
}

// find returns the tool called id, where its program is, "" when it is not installed, and the folders it was looked for in.
func (s *Service) find(id string) (t tool, path string, dirs []string) {
	i := slices.IndexFunc(tools, func(t tool) bool { return t.ID == id })
	if i < 0 {
		return tool{}, "", nil
	}
	dirs = s.dirs()
	return tools[i], s.locate(tools[i], dirs), dirs
}

// locate returns where t's program is in dirs, or "".
func (s *Service) locate(t tool, dirs []string) string {
	names := []string{t.ID}
	if s.goos == "windows" {
		names = []string{t.ID + ".exe"}
		if t.script {
			names = append(names, t.ID+".cmd")
		}
		if t.npm != "" {
			names = append(names, t.npm)
		}
	}
	for _, dir := range dirs {
		for _, name := range names {
			path := filepath.Join(dir, name)
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && (s.goos == "windows" || info.Mode()&0o111 != 0) {
				return path
			}
		}
	}
	return ""
}

// dirs are the folders programs are looked for in: those of PATH, then where the tools' installers and the package managers put them, since an app started from the Finder does not have the PATH of the user's shell.
func (s *Service) dirs() []string {
	if s.only != "" {
		return []string{s.only}
	}
	dirs := filepath.SplitList(s.getenv("PATH"))
	in := func(base string, parts ...string) {
		if base != "" {
			dirs = append(dirs, filepath.Join(append([]string{base}, parts...)...))
		}
	}
	in(s.home, ".local", "bin")
	if s.goos == "windows" {
		in(s.getenv("APPDATA"), "npm")
		in(s.getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links")
		in(s.getenv("LOCALAPPDATA"), "Programs", "OpenAI", "Codex", "bin")
		in(s.getenv("LOCALAPPDATA"), "agy", "bin")
		in(s.getenv("ProgramFiles"), "nodejs")
	} else {
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin")
		for _, rel := range []string{".npm-global/bin", ".bun/bin", ".volta/bin", "Library/pnpm/bin", "Library/pnpm", ".local/share/mise/shims", ".asdf/shims",
			".local/share/fnm/aliases/default/bin", ".fnm/aliases/default/bin", "Library/Application Support/fnm/aliases/default/bin"} {
			in(s.home, filepath.FromSlash(rel))
		}
		// Last in name order is not always the newest, but a tool runs with the node beside it.
		versions, _ := filepath.Glob(filepath.Join(s.home, ".nvm", "versions", "node", "*", "bin"))
		slices.Reverse(versions)
		dirs = append(dirs, versions...)
	}
	// A relative folder would be looked for under wherever the app was started.
	dirs = slices.DeleteFunc(dirs, func(dir string) bool { return !filepath.IsAbs(dir) })
	seen := map[string]bool{}
	return slices.DeleteFunc(dirs, func(dir string) bool {
		if seen[dir] {
			return true
		}
		seen[dir] = true
		return false
	})
}
