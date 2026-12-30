package kit_test

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/testlang"
)

// TestSearchFieldKeys: ↑ and ↓ in the field move through the list and Escape clears what was typed; Escape in the empty field is the page's.
func TestSearchFieldKeys(t *testing.T) {
	var query *core.Signal[string]
	var moves []int
	submits, backs := 0, 0
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		query = core.NewSignal(cx, "")
		cx.OnBackPress(func() bool { backs++; return true })
		return kit.SearchField{Label: "搜索", TestID: "search", Value: query.Get, OnChange: query.Set,
			OnSubmit: func() { submits++ }, OnMove: func(d int) { moves = append(moves, d) }}
	})
	a.Key("down")
	if len(moves) != 0 {
		t.Errorf("moves %v before the field has the keyboard", moves)
	}
	a.Type("id:search", "ab")
	a.Key("down")
	a.Key("up")
	if !slices.Equal(moves, []int{1, -1}) {
		t.Errorf("moves %v", moves)
	}
	a.Key("Escape")
	if got := query.GetUntracked(); got != "" || a.Find("id:search").Text != "" {
		t.Errorf("query %q, field %q after Escape", got, a.Find("id:search").Text)
	}
	if backs != 0 {
		t.Error("Escape went to the page while there was a search to clear")
	}
	a.Key("Escape")
	if backs != 1 {
		t.Errorf("Escape in the empty field went to the page %d times", backs)
	}
	a.Submit("id:search")
	if submits != 1 {
		t.Errorf("Return submitted %d times", submits)
	}
}

func TestSearchTexts(t *testing.T) {
	if got := kit.SearchText("  Big ISO "); got != "big iso" {
		t.Errorf("SearchText %q", got)
	}
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		return core.Group{core.Text{Content: kit.ShownText(cx, 12, 300), TestID: "shown"}, kit.NoMatches{TestID: "none"}}
	})
	if got := a.Find("id:shown").Text; got != "显示 12 / 300 项" {
		t.Errorf("ShownText %q", got)
	}
	if got := a.Find("id:none").Text; got != "没有匹配的项目" {
		t.Errorf("NoMatches %q", got)
	}
}

// fileURL is the URL a drop gives for path.
func fileURL(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// TestFileDropLightsUpAndDrops: the view is outlined while files it can take are over it and hands them on when they drop; while it cannot take any, it does neither.
func TestFileDropLightsUpAndDrops(t *testing.T) {
	can := true
	var dropped [][]string
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		return kit.FileDrop{Can: func() bool { return can }, OnDrop: func(uris []string) { dropped = append(dropped, uris) }}.On(cx,
			core.View{TestID: "box", Style: core.Style{Width: core.Pt(100), Height: core.Pt(100)}, Children: []core.Node{core.Text{Content: "inside"}}})
	})
	drag := func(kind nsgotest.EventKind) { a.Report(nsgotest.Event{Kind: kind, ID: a.Find("id:box").ID}) }
	drag(nsgotest.EventFileDragEnter)
	if !a.Exists("id:drop-target") {
		t.Error("the view does not light up under a drag")
	}
	a.Find("text:inside")
	drag(nsgotest.EventFileDragLeave)
	if a.Exists("id:drop-target") {
		t.Error("the view stays lit after the drag left")
	}
	a.DropFiles("id:box", "file:///a", "file:///b")
	if len(dropped) != 1 || !slices.Equal(dropped[0], []string{"file:///a", "file:///b"}) || a.Exists("id:drop-target") {
		t.Errorf("dropped %v, lit %v", dropped, a.Exists("id:drop-target"))
	}

	can = false
	drag(nsgotest.EventFileDragEnter)
	if a.Exists("id:drop-target") {
		t.Error("the view lights up for files it cannot take")
	}
	a.DropFiles("id:box", "file:///c")
	if len(dropped) != 1 {
		t.Errorf("dropped %v while the view takes none", dropped)
	}
}

func TestDroppedFolders(t *testing.T) {
	dir := t.TempDir()
	folder, file := filepath.Join(dir, "资料 夹"), filepath.Join(dir, "a.txt")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	paths, others := kit.DroppedFolders([]string{fileURL(folder) + "/", fileURL(file), fileURL(filepath.Join(dir, "gone")), "https://example.com/x"})
	if !slices.Equal(paths, []string{folder}) || others != 3 {
		t.Errorf("folders %v, others %d", paths, others)
	}
}
