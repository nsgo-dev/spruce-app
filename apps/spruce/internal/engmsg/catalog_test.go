package engmsg

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"spruce/apps/spruce/internal/engine/msg"
)

// sentence is one message and what it says: in Simplified Chinese as the versions with one language wrote it, and in English.
type sentence struct {
	m      msg.Msg
	zh, en string
}

// checkSentences holds area's messages to all: every one of the catalog is among them, and says what it should.
func checkSentences(t *testing.T, area string, all []sentence) {
	t.Helper()
	left := map[string]bool{}
	for key := range writers {
		if strings.HasPrefix(key, area+".") {
			left[key] = true
		}
	}
	for _, s := range all {
		delete(left, s.m.Key)
		if _, ok := writers[s.m.Key]; !ok {
			t.Errorf("%s is in no catalog", s.m.Key)
			continue
		}
		if got := Stored(s.m); got != s.zh {
			t.Errorf("%v in Simplified Chinese:\n got %s\nwant %s", s.m, got, s.zh)
		}
		got := Render("en", s.m)
		if got != s.en {
			t.Errorf("%v in English:\n got %s\nwant %s", s.m, got, s.en)
		}
		if strings.ContainsFunc(got, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			t.Errorf("%v in English has Chinese in it: %s", s.m, got)
		}
	}
	for key := range left {
		t.Errorf("no sentence tests %s", key)
	}
}

// TestTheEngineNamesMessagesOfTheCatalogs: the keys in the engine's source files, those of the other platform included, are messages, and the advice and maintenance catalogs have no message nobody names.
func TestTheEngineNamesMessagesOfTheCatalogs(t *testing.T) {
	keys := regexp.MustCompile(`"((?:advice|maintenance)\.[a-z][a-zA-Z0-9]*)"`)
	unused := maps.Clone(writers)
	// wire.go asks for it, outside the engine.
	delete(unused, "maintenance.adminPrompt")
	files, err := filepath.Glob(filepath.Join("..", "engine", "*", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("%d files, %v", len(files), err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range keys.FindAllStringSubmatch(string(src), -1) {
			delete(unused, m[1])
			if _, ok := writers[m[1]]; !ok {
				t.Errorf("%s names %s, which no catalog has", f, m[1])
			}
		}
	}
	for key := range unused {
		if strings.HasPrefix(key, "advice.") || strings.HasPrefix(key, "maintenance.") {
			t.Errorf("nothing in the engine names %s", key)
		}
	}
}
