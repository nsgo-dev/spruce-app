package cli

import (
	"bytes"
	"strings"
	"testing"

	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/devjunk"
	"spruce/apps/spruce/internal/engine/msg"
)

// What a scan says by key is a Simplified Chinese string in --json, as it was before there were messages, and what holds no text is left out.
func TestJSONWritesMessagesInChinese(t *testing.T) {
	var out bytes.Buffer
	r := &run{stdout: &out, command: "projects"}
	projects := []devjunk.Project{{ID: "a", Hold: msg.New("cleaners.holdDirty", nil)}, {ID: "b"}}
	r.writeJSON(output{
		Projects: projects,
		Scan: &cleanup.ScanResult{Categories: []cleanup.Category{{ID: "app-caches", Title: cleanup.CategoryText("app-caches", "Title"),
			Items: []cleanup.Item{{ID: "i", Note: msg.New("cleaners.notes", msg.Args{"first": msg.Raw("web"), "second": msg.New("cleaners.changedWithinDays", msg.Args{"days": 30})})}}}}},
	})
	got := out.String()
	for _, want := range []string{`"hold": "项目有未提交的改动"`, `"title": "应用缓存"`, `"note": "web · 最近 30 天内有改动"`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	if strings.Contains(got, "cleaners.") || strings.Count(got, `"hold"`) != 1 {
		t.Errorf("%s", got)
	}
	if projects[0].Hold.Key == "" {
		t.Error("the projects given were changed")
	}
}
