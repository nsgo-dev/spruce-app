package overview

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/devjunk"
	"spruce/apps/spruce/internal/engine/execx/execxtest"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engmsg"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden file of the confirmations")

// toolFiles are files under the home folder that give every tool cache something to offer, by platform.
var toolFiles = map[string][]string{
	"darwin": {
		"Library/Developer/Xcode/DerivedData/App/x", "Library/Developer/Xcode/Archives/2026/x",
		"Library/Developer/Xcode/iOS DeviceSupport/16.0 (a)/x", "Library/Developer/Xcode/iOS DeviceSupport/17.0 (b)/x",
		"Library/Developer/CoreSimulator/Devices/AAAA/x", "Library/Developer/CoreSimulator/Caches/dyld/x",
		"Library/Caches/com.apple.dt.Xcode/x", "Library/Caches/Homebrew/x", ".npm/_cacache/x", "Library/Caches/Yarn/v6/x", "pnpm-store/x",
		"Library/Caches/pnpm/x", ".bun/install/cache/x", "Library/Caches/node-gyp/x", "Library/Caches/ms-playwright/x", "Library/Caches/Cypress/x",
		"Library/Caches/electron/x", "Library/Caches/electron-builder/x", "Library/Caches/typescript/x", "Library/Caches/deno/x",
		"Library/Caches/go-build/x", "go/pkg/mod/x", "Library/Caches/gopls/x", ".cargo/registry/cache/x", "Library/Caches/rust-analyzer/x",
		"Library/Caches/pip/x", ".cache/uv/x", "Library/Caches/pypoetry/cache/x", ".gradle/caches/x",
		".gradle/wrapper/dists/gradle-7.6-bin/x", ".gradle/wrapper/dists/gradle-8.9-bin/x", ".m2/repository/x",
		"Library/Caches/CocoaPods/x", "Library/Caches/org.swift.swiftpm/x", "Library/Caches/JetBrains/GoLand2023.3/x", "Library/Caches/JetBrains/GoLand2024.2/x",
		"Library/Application Support/Code/Cache/x", "Library/Caches/bazel/x", "Library/Caches/com.github.xcodes/x", "Library/Caches/mise/x",
		"Xcode/usr/bin/simctl",
	},
	"windows": {"AppData/Local/NuGet/v3-cache/x", ".nuget/packages/x"},
}

// toolScan scans a temporary home that holds every tool cache of goos, with the tools' commands found or not, as a merged scan holds it: every category checked, 1 GB an item.
func toolScan(t *testing.T, goos string, commands bool) []cleanup.Category {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range toolFiles[goos] {
		p := filepath.Join(home, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, 5000), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runner := execxtest.New()
	runner.On("/usr/bin/xcode-select", "-p").Return(filepath.Join(home, "Xcode")+"\n", 0)
	runner.On("/usr/bin/xcrun", "simctl", "list", "devices", "-j").Return(`{"devices":{"iOS":[{"udid":"AAAA","name":"iPhone","isAvailable":false}]}}`, 0)
	runner.On("/opt/homebrew/bin/go", "env", "GOCACHE", "GOMODCACHE").Return(filepath.Join(home, "Library/Caches/go-build")+"\n"+filepath.Join(home, "go/pkg/mod")+"\n", 0)
	runner.On("/opt/homebrew/bin/pnpm", "store", "path").Return(filepath.Join(home, "pnpm-store")+"\n", 0)
	runner.On("/opt/homebrew/bin/brew", "--cache").Return(filepath.Join(home, "Library/Caches/Homebrew")+"\n", 0)
	res, err := devjunk.New(devjunk.Options{Home: home, Runner: runner, GOOS: goos, Getenv: func(string) string { return "" },
		LookPath: func(name string) (string, error) {
			if commands && path.Dir(name) == "/opt/homebrew/bin" {
				return name, nil
			}
			return "", os.ErrNotExist
		},
		Settings:      func() settings.CleanupSettings { return settings.CleanupSettings{} },
		VSCodeRunning: func(context.Context) bool { return false },
	}).Scan(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range res.Categories {
		c := &res.Categories[i]
		c.ID, c.Source, c.Selected = "dev-junk:"+c.ID, "dev-junk", true
		for j := range c.Items {
			c.Items[j].Size = 1_000_000_000
		}
	}
	return res.Categories
}

// confirmText is what acting on the whole card r of cats asks in lang, as the card builds it.
func confirmText(lang string, r advice.Recommendation, cats []cleanup.Category) string {
	var c Confirm
	switch r.Action {
	case advice.ActionDelete:
		c = DeleteConfirm(lang, r, r.Count, r.Bytes)
	case advice.ActionCommand:
		for _, cat := range cats {
			if slices.Contains(r.Categories, cat.ID) && cat.Command != "" {
				c = CommandConfirm(lang, cat.Command, engmsg.Render(lang, cat.Effect), r.Bytes)
				break
			}
		}
	case advice.ActionTrash:
		c = RecycleConfirm(lang, r, r.Count, r.Bytes)
	default:
		// A mixed card asks with the plan, but a selection of only what it deletes asks as a deletion.
		c = DeleteConfirm(lang, r, 1, 1_000_000_000)
	}
	return c.Title + " | " + c.Message + c.Command + c.After + " | " + c.ConfirmLabel
}

// TestEveryConfirmation holds the consequence and the confirmation of every card, tool caches as the scanner words them included, to testdata/confirmations.txt, and in every other language to its own file beside it.
func TestEveryConfirmation(t *testing.T) {
	skipOnWindows(t)
	cat := func(id string, kind cleanup.CategoryKind, del cleanup.DeletionMode, size int64) cleanup.Category {
		p := "/u/" + strings.ReplaceAll(id, ":", "/")
		src, _, _ := strings.Cut(id, ":")
		return cleanup.Category{ID: id, Title: msg.Raw(id), Source: src, Kind: kind, Deletion: del, Selected: true,
			Items: []cleanup.Item{{ID: cleanup.ItemID(p), Path: p, Size: size, ModTime: now.Add(-60 * 24 * time.Hour)}}}
	}
	const gb, mb = 1_000_000_000, 1_000_000
	permanent, trash := cleanup.DeletePermanent, cleanup.DeleteTrash
	type group struct {
		name    string
		windows bool
		cats    []cleanup.Category
	}
	groups := []group{
		{"cards", false, []cleanup.Category{
			cat("system-junk:app-caches", cleanup.KindCache, permanent, gb), cat("system-junk:browser-caches", cleanup.KindCache, permanent, gb),
			cat("system-junk:logs", cleanup.KindLog, permanent, gb), cat("system-junk:incomplete-downloads", cleanup.KindCache, trash, gb),
			cat("installers:disk-images", cleanup.KindInstaller, trash, gb), cat("dev-junk:artifact-node-modules", cleanup.KindProjectArtifact, permanent, gb),
		}},
		{"cards", true, []cleanup.Category{
			cat("system-junk:temp-files", cleanup.KindCache, permanent, gb), cat("system-junk:error-reports", cleanup.KindLog, permanent, gb),
			cat("system-junk:incomplete-downloads", cleanup.KindCache, trash, gb), cat("installers:disk-images", cleanup.KindInstaller, trash, gb),
		}},
		{"projects partly in protected folders", false, []cleanup.Category{cat("dev-junk:artifact-node-modules", cleanup.KindProjectArtifact, permanent, gb), cat("dev-junk:artifact-node-modules-trash", cleanup.KindProjectArtifact, trash, gb)}},
		{"small caches", false, []cleanup.Category{cat("system-junk:app-caches", cleanup.KindCache, permanent, mb)}},
		{"small logs", false, []cleanup.Category{cat("system-junk:logs", cleanup.KindLog, permanent, mb)}},
		{"small caches and logs", false, []cleanup.Category{cat("system-junk:app-caches", cleanup.KindCache, permanent, mb), cat("system-junk:logs", cleanup.KindLog, permanent, mb)}},
		{"small downloads", false, []cleanup.Category{cat("system-junk:incomplete-downloads", cleanup.KindCache, trash, mb)}},
		{"small caches and downloads", false, []cleanup.Category{cat("system-junk:app-caches", cleanup.KindCache, permanent, mb), cat("system-junk:incomplete-downloads", cleanup.KindCache, trash, mb)}},
		{"small of every kind", false, []cleanup.Category{cat("system-junk:app-caches", cleanup.KindCache, permanent, mb), cat("system-junk:logs", cleanup.KindLog, permanent, mb), cat("system-junk:incomplete-downloads", cleanup.KindCache, trash, mb)}},
		{"tools with their commands", false, toolScan(t, "darwin", true)},
		{"tools without commands", false, toolScan(t, "darwin", false)},
		{"tools", true, toolScan(t, "windows", false)},
	}
	for lang, file := range map[string]string{zh: "confirmations.txt", "en": "confirmations.en.txt", "zh-Hant": "confirmations.zh-Hant.txt", "ja": "confirmations.ja.txt", "ko": "confirmations.ko.txt"} {
		t.Run(lang, func(t *testing.T) {
			var b strings.Builder
			seen := map[string]bool{}
			for _, g := range groups {
				res := cleanup.NewResult(g.cats, now)
				recs := advice.Derive(res, advice.Inputs{Now: now, Home: "/u", Windows: g.windows})
				slices.SortFunc(recs, func(a, b advice.Recommendation) int { return cmp.Compare(a.ID, b.ID) })
				platform := map[bool]string{false: "macOS", true: "Windows"}[g.windows]
				fmt.Fprintf(&b, "# %s, %s\n", g.name, platform)
				for _, r := range recs {
					seen[r.ID] = true
					fmt.Fprintf(&b, "%s | %s | %s\n    %s\n", r.ID, r.Action, engmsg.Render(lang, r.Consequence), confirmText(lang, r, res.Categories))
				}
			}
			for _, id := range devjunk.ToolIDs() {
				if !seen["tool-"+id] {
					t.Errorf("no card of the tool cache %s: give toolFiles a file of it", id)
				}
			}
			checkGolden(t, filepath.Join("testdata", file), b.String())
		})
	}
}

// checkGolden compares got with the golden file by line, or writes the file with -update.
func checkGolden(t *testing.T, file, got string) {
	t.Helper()
	if *updateGolden {
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		lines, old := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for i := range max(len(lines), len(old)) {
			var g, w string
			if i < len(lines) {
				g = lines[i]
			}
			if i < len(old) {
				w = old[i]
			}
			if g != w {
				t.Errorf("line %d\n got %s\nwant %s", i+1, g, w)
			}
		}
	}
}
