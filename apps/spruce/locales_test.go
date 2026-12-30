package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// catalogKey is the name of a message at the start of its line in a catalog's file.
var catalogKey = regexp.MustCompile(`(?m)^([A-Za-z][A-Za-z0-9_]*):`)

// TestEveryLanguageHasEveryMessage: the files of a locales folder hold the same messages, and every folder the same languages. nsgo check only warns of a missing one, which the app then shows in English in the middle of another language.
func TestEveryLanguageHasEveryMessage(t *testing.T) {
	languages := map[string][]string{}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && path != "." {
			return filepath.SkipDir
		}
		if dir := filepath.Dir(path); filepath.Base(dir) == "locales" && filepath.Ext(path) == ".yaml" {
			languages[dir] = append(languages[dir], filepath.Base(path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(languages) == 0 {
		t.Fatal("no catalogs found")
	}
	keys := func(path string) []string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, m := range catalogKey.FindAllSubmatch(data, -1) {
			names = append(names, string(m[1]))
		}
		slices.Sort(names)
		return names
	}
	want := languages["locales"]
	for dir, files := range languages {
		if !slices.Equal(files, want) {
			t.Errorf("%s has %v, and locales has %v", dir, files, want)
		}
		source := keys(filepath.Join(dir, "en.yaml"))
		for _, file := range files {
			got := keys(filepath.Join(dir, file))
			for _, name := range source {
				if !slices.Contains(got, name) {
					t.Errorf("%s lacks %s", filepath.Join(dir, file), name)
				}
			}
			for _, name := range got {
				if !slices.Contains(source, name) {
					t.Errorf("%s has %s, which en.yaml has not", filepath.Join(dir, file), name)
				}
			}
		}
	}
}
