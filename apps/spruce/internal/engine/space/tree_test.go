package space

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestRemoveFileShrinksEveryFolderAbove(t *testing.T) {
	root := filepath.Join(tempRoot(t), "root")
	keep := write(t, filepath.Join(root, "a", "keep.bin"), 64*kb)
	gone := write(t, filepath.Join(root, "a", "b", "gone.bin"), 256*kb)
	other := write(t, filepath.Join(root, "c.bin"), 96*kb)
	tree, err := Scan(t.Context(), root, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	a := childByName(t, tree, 0, "a")
	b := childByName(t, tree, a.ID, "b")
	g := childByName(t, tree, b.ID, "gone.bin")

	e, ok := tree.Remove(g.Path)
	if !ok || e.Size != gone || e.ID != g.ID {
		t.Fatalf("Remove = %+v, %v", e, ok)
	}
	if r := tree.Root(); r.Size != keep+other || r.Files != 2 {
		t.Errorf("root %+v, want %d bytes in 2 files", r, keep+other)
	}
	if a2, _ := tree.Entry(a.ID); a2.Size != keep || a2.Files != 1 {
		t.Errorf("a %+v", a2)
	}
	if b2, _ := tree.Entry(b.ID); b2.Size != 0 || b2.Files != 0 {
		t.Errorf("b %+v", b2)
	}
	if bc, _ := tree.Children(b.ID); len(bc) != 0 {
		t.Errorf("b still lists %+v", bc)
	}
	if _, ok := tree.Entry(g.ID); ok {
		t.Error("the removed node keeps its ID")
	}
	if slices.ContainsFunc(tree.LargeFiles(), func(lf LargeFile) bool { return lf.Path == g.Path }) {
		t.Error("the removed file is still a large file")
	}
	if _, ok := tree.Remove(g.Path); ok {
		t.Error("removed twice")
	}
	// The order follows the new sizes: c.bin is now larger than a.
	if rc, _ := tree.Children(0); rc[0].Name != "c.bin" {
		t.Errorf("root children %+v", rc)
	}
}

func TestRemoveFolderDropsItsLargeFiles(t *testing.T) {
	root := filepath.Join(tempRoot(t), "root")
	write(t, filepath.Join(root, "dir", "x", "big.bin"), 256*kb)
	write(t, filepath.Join(root, "dir", "big2.bin"), 192*kb)
	rest := write(t, filepath.Join(root, "rest.bin"), 160*kb)
	tree, err := Scan(t.Context(), root, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	dir := childByName(t, tree, 0, "dir")
	x := childByName(t, tree, dir.ID, "x")
	if _, ok := tree.Remove(dir.Path); !ok {
		t.Fatal("folder not removed")
	}
	if r := tree.Root(); r.Size != rest || r.Files != 1 {
		t.Errorf("root %+v", r)
	}
	if _, ok := tree.Entry(x.ID); ok {
		t.Error("a node under the removed folder keeps its ID")
	}
	if lf := tree.LargeFiles(); len(lf) != 1 || filepath.Base(lf[0].Path) != "rest.bin" {
		t.Errorf("large files %+v", lf)
	}
}

func TestRemoveFoldedLargeFile(t *testing.T) {
	root := filepath.Join(tempRoot(t), "root")
	write(t, filepath.Join(root, "d", "big.bin"), 512*kb)
	folded := write(t, filepath.Join(root, "d", "x", "inner.bin"), 192*kb)
	foldedSibling := write(t, filepath.Join(root, "d", "y", "inner.bin"), 128*kb)
	opts := testOptions()
	opts.MaxChildren = 1
	tree, err := Scan(t.Context(), root, opts)
	if err != nil {
		t.Fatal(err)
	}
	d := childByName(t, tree, 0, "d")
	before := d.Size
	path := filepath.Join(root, "d", "x", "inner.bin")
	found, ok := tree.Find(path)
	if !ok || found.ID != -1 || found.Size != folded {
		t.Fatalf("Find(folded large file) = %+v, %v", found, ok)
	}
	if _, ok := tree.Remove(path); !ok {
		t.Fatal("folded large file not removed")
	}
	d2, _ := tree.Entry(d.ID)
	if d2.Size != before-folded {
		t.Errorf("d %d, want %d", d2.Size, before-folded)
	}
	dc, _ := tree.Children(d.ID)
	g, ok := childOfKind(dc, KindOther)
	// The folded folder x is still there (now empty), so the group still stands for two entries.
	if !ok || g.Size != foldedSibling || g.Count != 2 {
		t.Errorf("其他 %+v, want %d bytes", g, foldedSibling)
	}
}

// TestSmallFilesGroup checks the group of a folder's small files, which is only made when the folder is looked at.
func TestSmallFilesGroup(t *testing.T) {
	root := filepath.Join(tempRoot(t), "root")
	small := write(t, filepath.Join(root, "a.txt"), 100) + write(t, filepath.Join(root, "b.txt"), 3000)
	write(t, filepath.Join(root, "big.bin"), 64*kb)
	tree, err := Scan(t.Context(), root, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.nodes) != 2 {
		t.Errorf("%d nodes before anyone looked, want the root and big.bin", len(tree.nodes))
	}
	first, _ := tree.Children(0)
	g, ok := childOfKind(first, KindFiles)
	if !ok || g.Size != small || g.Files != 2 || g.Count != 2 {
		t.Fatalf("group %+v, want 2 files of %d", g, small)
	}
	if again, _ := tree.Children(0); !slices.Equal(again, first) {
		t.Errorf("listed again: %+v, first %+v", again, first)
	}
	if e, ok := tree.Entry(g.ID); !ok || e != g {
		t.Errorf("Entry(%d) = %+v, %v, want %+v", g.ID, e, ok, g)
	}
}

// TestRemoveLargeFileFromSmallFiles removes a file that is listed as large but too small for a node, from a folder nobody has looked at.
func TestRemoveLargeFileFromSmallFiles(t *testing.T) {
	root := filepath.Join(tempRoot(t), "root")
	listed := write(t, filepath.Join(root, "d", "listed.bin"), 48*kb)
	rest := write(t, filepath.Join(root, "d", "rest.txt"), 100)
	opts := testOptions()
	opts.LargeFileMin = 32 * kb
	tree, err := Scan(t.Context(), root, opts)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "d", "listed.bin")
	if e, ok := tree.Remove(path); !ok || e.Size != listed {
		t.Fatalf("Remove = %+v, %v", e, ok)
	}
	d := childByName(t, tree, 0, "d")
	if d.Size != rest || d.Files != 1 {
		t.Errorf("d %+v, want %d bytes in 1 file", d, rest)
	}
	children, _ := tree.Children(d.ID)
	if g, ok := childOfKind(children, KindFiles); len(children) != 1 || !ok || g.Size != rest || g.Files != 1 || g.Count != 1 {
		t.Errorf("d lists %+v, want 1 small file of %d", children, rest)
	}
}

func TestFindOnlyKnowsTheScan(t *testing.T) {
	root := filepath.Join(tempRoot(t), "root")
	write(t, filepath.Join(root, "a.bin"), 64*kb)
	write(t, filepath.Join(root, "tiny.txt"), 10)
	tree, err := Scan(t.Context(), root, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{root, filepath.Join(root, "tiny.txt"), filepath.Join(root, "missing"), filepath.Dir(root), "relative"} {
		if e, ok := tree.Find(p); ok {
			t.Errorf("Find(%q) = %+v", p, e)
		}
		if _, ok := tree.Remove(p); ok {
			t.Errorf("Remove(%q) succeeded", p)
		}
	}
	if e, ok := tree.Find(filepath.Join(root, "a.bin")); !ok || e.Kind != KindFile {
		t.Errorf("Find(a.bin) = %+v, %v", e, ok)
	}
}
