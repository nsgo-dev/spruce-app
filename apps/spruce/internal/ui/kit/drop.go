package kit

import (
	"github.com/nsgo-dev/nsgo/core"
)

// FileDrop makes a view take files dragged in from the file manager.
type FileDrop struct {
	// Can reports whether a drop would be taken now; while it does not, the view neither lights up nor takes one.
	Can func() bool
	// OnDrop receives the file: URLs dropped (DroppedFolders).
	OnDrop func(uris []string)
	Radius core.Points
}

// On returns v taking the drops, outlined while files it can take are dragged over it.
func (d FileDrop) On(cx *core.Scope, v core.View) core.View {
	over := core.NewSignal(cx, false)
	can := func() bool { return core.Untracked(cx, d.Can) }
	v.OnFileDragEnter = func() { over.Set(can()) }
	v.OnFileDragLeave = func() { over.Set(false) }
	v.OnFileDrop = func(uris []string) {
		over.Set(false)
		if can() && len(uris) > 0 {
			d.OnDrop(uris)
		}
	}
	v.Children = append(v.Children[:len(v.Children):len(v.Children)], core.Show{When: over.Get, Then: func(cx *core.Scope) core.Node {
		p := PaletteOf(cx)
		return core.View{TestID: "drop-target", PointerEvents: core.PointerEventsNone, AccessibilityElementsHidden: func() bool { return true },
			Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0), CornerRadius: d.Radius,
				BorderWidth: 2, BorderColor: p.Accent, Background: p.RowSelected}}
	}})
	return v
}

// DroppedFolders splits what was dropped into the paths of its folders and the number of items that are not a folder, or are gone.
func DroppedFolders(uris []string) (paths []string, others int) {
	for _, uri := range uris {
		dir, err := core.DirectoryFromURL(uri)
		if err != nil {
			others++
			continue
		}
		paths = append(paths, dir.Path)
	}
	return paths, others
}
