// Package tabletest finds the rows and cells of a kit table in the headless tests. A row out of view does not exist: scroll it into view first.
package tabletest

import (
	"cmp"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/ui/kit/table"
)

// Row returns the row of key in the table of TestID id, failing t when it is not in view. To press it, press "id:" + table.RowTestID(id, key).
func Row(t testing.TB, a *nsgotest.App, id, key string) *nsgotest.View {
	t.Helper()
	for v := a.Find("id:" + table.RowTestID(id, key)); v != nil; v = v.Parent {
		if v.Props.Role == core.RoleRow {
			return v
		}
	}
	t.Fatalf("%s is in no row", key)
	return nil
}

// Cells returns the row's cells in view, from its start.
func Cells(row *nsgotest.View) []*nsgotest.View {
	var cells []*nsgotest.View
	for _, c := range row.Children {
		if c.Props.Role == core.RoleCell && c.Frame.Size.Width > 0 {
			cells = append(cells, c)
		}
	}
	slices.SortFunc(cells, func(a, b *nsgotest.View) int { return cmp.Compare(a.Frame.Origin.X, b.Frame.Origin.X) })
	return cells
}

// Texts returns the text of each of the row's cells, its parts with spaces between.
func Texts(row *nsgotest.View) []string {
	var out []string
	for _, c := range Cells(row) {
		text := ""
		collect(c, &text)
		out = append(out, text)
	}
	return out
}

func collect(v *nsgotest.View, text *string) {
	if v.Kind == nsgotest.KindText && v.Text != "" {
		if *text != "" {
			*text += " "
		}
		*text += v.Text
	}
	for _, c := range v.Children {
		collect(c, text)
	}
}
