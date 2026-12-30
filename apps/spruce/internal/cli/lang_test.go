package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/undo"
	"spruce/apps/spruce/internal/ui/format"
)

// TestLanguage: the settings come before LC_ALL, LC_MESSAGES and LANG, those before the system's language; a language Spruce has no text in is English.
func TestLanguage(t *testing.T) {
	for _, c := range []struct {
		setting string
		env     map[string]string
		want    string
	}{
		{"en", map[string]string{"LC_ALL": "zh_CN.UTF-8"}, "en"},
		{"zh-Hans", map[string]string{"LC_ALL": "en_US.UTF-8", "LANG": "C"}, "zh-Hans"},
		{"", map[string]string{"LC_ALL": "en_US.UTF-8", "LC_MESSAGES": "zh_CN.UTF-8", "LANG": "zh_CN.UTF-8"}, "en"},
		{"", map[string]string{"LC_MESSAGES": "zh_CN.UTF-8", "LANG": "en_US.UTF-8"}, "zh-Hans"},
		{"", map[string]string{"LANG": "zh_CN.UTF-8"}, "zh-Hans"},
		{"", map[string]string{"LANG": "zh_CN@pinyin"}, "zh-Hans"},
		{"", map[string]string{"LANG": "C"}, "en"},
		{"", map[string]string{"LANG": "C.UTF-8"}, "en"},
		{"", map[string]string{"LANG": "POSIX"}, "en"},
		{"", map[string]string{"LANG": "ja_JP.UTF-8"}, "ja"},
		{"", map[string]string{"LANG": "ko_KR.UTF-8"}, "ko"},
		{"", map[string]string{"LANG": "zh_TW.UTF-8"}, "zh-Hant"},
		{"", map[string]string{"LANG": "zh_HK.UTF-8"}, "zh-Hant"},
		{"", map[string]string{"LANG": "fr_FR.UTF-8"}, "en"},
		{"", nil, systemLanguage()},
	} {
		if got := Language(c.setting, func(name string) string { return c.env[name] }); got != c.want {
			t.Errorf("Language(%q, %v) = %q, want %q", c.setting, c.env, got, c.want)
		}
	}
}

// inEnglish is the harness with the English command line and a scan titled in English.
func inEnglish() *harness {
	h := newHarness()
	h.d.Language = "en"
	titles := map[string]string{"system-junk:app-caches": "App caches", "system-junk:incomplete-downloads": "Unfinished downloads", "system-junk:trash": "Trash", "dev-junk:tool-pnpm": "pnpm store", "dev-junk:artifact-node_modules": "node_modules", "installers:disk-images": "Disk images"}
	for i := range h.eng.scan.Categories {
		c := &h.eng.scan.Categories[i]
		c.Title = msg.Raw(titles[c.ID])
		for j := range c.Items {
			if !c.Items[j].Hold.IsZero() {
				c.Items[j].Hold = msg.Raw("The project has uncommitted changes")
			}
		}
	}
	return h
}

// expect checks that each of wants is in got, and that got holds no Chinese when english is set.
func expect(t *testing.T, got string, english bool, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %q:\n%s", want, got)
		}
	}
	if english && strings.ContainsFunc(got, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		t.Errorf("holds Chinese:\n%s", got)
	}
}

// TestEnglish runs every command in English.
func TestEnglish(t *testing.T) {
	trash := format.In("en").Trash()
	const run = "20261115T090000Z-0001"

	t.Run("scan", func(t *testing.T) {
		h := inEnglish()
		h.eng.scan.Sources[2] = cleanup.SourceState{ID: "installers", Status: cleanup.SourceFailed, Error: msg.New("app.folderDenied", nil)}
		h.eng.scan.Denied = 1
		code, out, errOut := h.run(t, "scan")
		if code != ExitPartial {
			t.Errorf("code %d", code)
		}
		expect(t, out, true, "Category", "Size", "Items", "App caches", size(2_350*mb)+" in total, 7 items")
		expect(t, errOut, true, "Couldn't finish checking Installers: No permission to read this folder", "No permission to read 1 location; the results may be incomplete. When run in a terminal, the permission belongs to the terminal app")
		h.d.GOOS, h.eng.scan.Denied = "windows", 2
		if _, _, errOut := h.run(t, "scan"); !strings.Contains(errOut, "No permission to read 2 locations; the results may be incomplete\n") {
			t.Errorf("Windows stderr %q", errOut)
		}
	})

	t.Run("recommendations", func(t *testing.T) {
		_, out, _ := inEnglish().run(t, "recommendations")
		expect(t, out, true, "can be freed safely", "recommendations\n", "Recommendation", "Action", "Reason", "Delete permanently", "Run pnpm store prune", "Move to the "+trash)
	})

	t.Run("plan", func(t *testing.T) {
		code, out, errOut := inEnglish().run(t, "clean", "--category", "dev-junk:artifact-node_modules", "--category", "installers:disk-images")
		if code != ExitOK {
			t.Errorf("code %d", code)
		}
		expect(t, out, true, "Will clean 2 items, "+size(700*mb)+" in total, of which "+size(200*mb)+" moves to the "+trash, "Delete permanently, can't be undone · 1 item · "+size(500*mb), "Move to the "+trash+" · 1 item", "1 item won't be cleaned:", tilde("code/api/node_modules")+": The project has uncommitted changes")
		expect(t, errOut, true, "Nothing was cleaned: add --yes to clean")
	})

	t.Run("clean", func(t *testing.T) {
		h := inEnglish()
		h.eng.cleanRun = app.CleanRun{RunID: run, Undo: &history.UndoInfo{Items: 1, Bytes: 150 * mb}, Result: cleanup.CleanResult{Freed: 500 * mb, Trashed: 150 * mb, Removed: 3, Interrupted: true, Partial: true,
			Failed: []cleanup.Failure{{Path: path("Library/Caches/com.new"), Reason: msg.New("app.moveDenied", nil)}}}}
		code, out, _ := h.run(t, "clean", "--yes")
		if code != ExitPartial {
			t.Errorf("code %d", code)
		}
		expect(t, out, true, "Cleaned 3 items, freed "+size(500*mb)+", moved "+size(150*mb)+" to the "+trash+", 1 item couldn't be processed", tilde("Library/Caches/com.new")+": No permission to move this item", "Cleaning stopped partway; the remaining items weren't changed", "Recorded in the history: "+run, "run spruce restore "+run+" to put items back (1 item)")
		// The record keeps the text of Simplified Chinese beside the message.
		if got := h.eng.opts[0].Detail; got.Key != "app.commandLine" {
			t.Errorf("recorded as %+v", got)
		}
	})

	t.Run("projects", func(t *testing.T) {
		_, out, _ := inEnglish().run(t, "projects")
		expect(t, out, true, "Project", "Last active", "Build output", "Uncommitted changes", "Clean")
		h := inEnglish()
		h.eng.scan, h.eng.set.Cleanup.DevProjectRoots = cleanup.NewResult(nil, now), nil
		_, out, _ = h.run(t, "projects")
		expect(t, out, true, "No project folders are set; you can add them in Spruce under Settings → Cleanup")
	})

	t.Run("history", func(t *testing.T) {
		h := inEnglish()
		_, out, _ := h.run(t, "history")
		expect(t, out, true, "No records yet")
		h.eng.runs, h.eng.restorable = runs(), map[string]bool{run: true}
		_, out, _ = h.run(t, "history")
		expect(t, out, true, "Record", "Put back", "Suggested cleanup", "Freed "+size(800*mb)+", moved "+size(350*mb)+" to the "+trash+", 5 items", "Yes", "12 items, 1 item couldn't be processed", "0 maintenance tasks", "Put back 3 items ("+size(30*mb)+")")
	})

	t.Run("restore", func(t *testing.T) {
		h := inEnglish()
		h.eng.runs, h.eng.restorable, h.eng.entries = runs(), map[string]bool{run: true}, map[string]undo.Entry{run: entry()}
		_, out, errOut := h.run(t, "restore", run)
		expect(t, out, true, "Will put back 2 items, "+size(350*mb)+" in total")
		expect(t, errOut, true, "Nothing was put back: add --yes to put the items back")
		h.eng.restoreOut = app.RestoreOutcome{Restored: 2, Bytes: 350 * mb}
		_, out, _ = h.run(t, "restore", run, "--yes")
		expect(t, out, true, "Put back 2 items ("+size(350*mb)+")")
		h.eng.restoreOut = app.RestoreOutcome{Restored: 1, Failed: 1, NotRecorded: true, Reasons: []msg.Msg{msg.New("app.restoreStopped", nil)}}
		_, out, errOut = h.run(t, "restore", run, "--yes")
		expect(t, out, true, "Put back 1 item, 1 item couldn't be put back", "Putting items back stopped partway; the remaining items are still in the "+trash)
		expect(t, errOut, true, "This action wasn't recorded in the history")
		h.eng.restorable = nil
		_, _, errOut = h.run(t, "restore", run)
		expect(t, errOut, true, "The items in this record can no longer be put back")
		h.d.CanRestore = false
		_, _, errOut = h.run(t, "restore", run)
		expect(t, errOut, true, "Items can't be put back on this computer; you can restore them yourself in the "+trash)
	})

	t.Run("errors", func(t *testing.T) {
		for args, want := range map[string]string{
			"frobnicate":                             `spruce: Unknown command "frobnicate"`,
			"help frobnicate":                        `There is no command "frobnicate"`,
			"scan --source photos":                   `Unknown source "photos"; it can be system-junk, dev-junk, installers`,
			"clean --yes --dry-run":                  "--yes and --dry-run can't be used together",
			"clean --older-than 3m":                  `Unrecognized age "3m"; write it as 12h, 30d or 2w`,
			"clean nonsense":                         `Unknown recommendation "nonsense"; run spruce recommendations to see the current ones`,
			"clean --category x:y --source dev-junk": "x:y",
			"clean --force":                          "Unknown option -force",
			"clean --category":                       "Option -category needs a value",
			"history --limit 501":                    "--limit must be between 1 and 500",
			"restore":                                "Missing record ID; run spruce history to see the IDs",
			"restore nope":                           "No record nope was found",
			"version x":                              `Unexpected argument "x"`,
		} {
			code, _, errOut := inEnglish().run(t, strings.Fields(args)...)
			if code == ExitOK {
				t.Errorf("%q: code %d", args, code)
			}
			expect(t, errOut, true, want)
		}
		h := inEnglish()
		h.eng.cleanErr = cleanup.ErrBusy
		_, _, errOut := h.run(t, "clean", "--yes")
		expect(t, errOut, true, "Spruce is cleaning; try again later")
		var out, stderr bytes.Buffer
		RefuseRoot("en", []string{"clean", "--yes"}, &out, &stderr)
		expect(t, stderr.String(), true, "Don't run spruce with sudo: it cleans only the current user's files")
	})

	t.Run("settings problem", func(t *testing.T) {
		for kind, want := range map[settings.LoadProblemKind]string{
			settings.LoadCorrupt:    "The settings file is damaged. The default settings are used instead, and the excluded folders aren't in effect. The original was saved as /data/copy",
			settings.LoadUnreadable: "Couldn't read the settings file. The default settings are used instead, and the excluded folders aren't in effect.",
		} {
			h := inEnglish()
			h.eng.broken = settings.LoadProblem{Kind: kind, Copy: "/data/copy"}
			_, _, errOut := h.run(t, "history")
			expect(t, errOut, true, want)
		}
	})

	t.Run("help", func(t *testing.T) {
		h := inEnglish()
		for name, command := range commands {
			_, out, _ := h.run(t, "help", name)
			expect(t, out, true, "Usage: spruce "+command)
		}
		_, out, _ := h.run(t, "help")
		expect(t, out, true, "Usage: spruce <command>", "deletes only with --yes", "Apart from clean --yes and restore --yes, no command deletes or changes your files")
		_, out, _ = h.run(t, "help", "clean")
		expect(t, out, true, "It cleans only with --yes; otherwise it is a dry run.", "Such items are never cleaned, however they are named.", "Items moved to the "+trash+" can be put back with spruce restore.")
		h.d.CanRestore = false
		if _, out, _ := h.run(t, "help", "clean"); strings.Contains(out, "spruce restore") {
			t.Errorf("clean's help offers restore where it is not available:\n%s", out)
		}
	})
}

// TestJSONIsTheSameInEnglish: --json does not follow the user's language: scripts read it, its version stays 1 and its texts are in Simplified Chinese. TestJSONIsUnchanged holds the same for whole scans.
func TestJSONIsTheSameInEnglish(t *testing.T) {
	const run = "20261115T090000Z-0001"
	for _, args := range []string{
		"scan --json", "recommendations --json", "clean --json", "clean tool-pnpm --json", "clean --yes --json", "projects --json", "history --json", "restore " + run + " --json", "restore " + run + " --yes --json", "version --json",
		// Errors, the command line's and a controller's.
		"frobnicate --json", "scan --source photos --json", "clean --older-than 3m --json", "clean --force --json", "clean nonsense --json", "history --limit 0 --json", "restore --json", "restore nope --json",
	} {
		for _, failed := range []bool{false, true} {
			outputs := map[string]string{}
			for _, lang := range []string{jsonLang, "en"} {
				h := newHarness()
				h.d.Language = lang
				h.eng.scan = goldenScan()
				h.eng.scan.Sources[2] = cleanup.SourceState{ID: "installers", Status: cleanup.SourceFailed, Error: msg.New("app.folderDenied", nil)}
				h.eng.runs, h.eng.restorable, h.eng.entries = goldenRuns(), map[string]bool{run: true}, map[string]undo.Entry{run: entry()}
				h.eng.cleanRun = app.CleanRun{RunID: run, Result: cleanup.CleanResult{Trashed: 150 * mb, Removed: 3, StartedAt: now, Duration: time.Second,
					Failed:     []cleanup.Failure{{Path: path("x"), Reason: msg.New("app.moveDenied", nil)}},
					Categories: []cleanup.CategoryOutcome{{CategoryID: "a", Title: msg.New("app.sourceSystemJunk", nil), Removed: 1}}}}
				h.eng.restoreOut = app.RestoreOutcome{Restored: 1, Failed: 1, Reasons: []msg.Msg{msg.New("app.moreNotRestored", msg.Args{"count": 1})}}
				if failed {
					h.eng.scanErr, h.eng.cleanErr, h.eng.restoreErr = cleanup.NewUserError(msg.New("app.scanFailed", nil), nil), cleanup.ErrBusy, errors.Join(cleanup.NewUserError(msg.New("app.restoreExpired", nil), nil))
				}
				_, outputs[lang], _ = h.run(t, strings.Fields(args)...)
				decode(t, outputs[lang])
			}
			if outputs["en"] != outputs[jsonLang] {
				t.Errorf("%q, failed %v: in English it writes\n%s\nand in Chinese\n%s", args, failed, outputs["en"], outputs[jsonLang])
			}
		}
	}
}
