package kit

import (
	_ "embed"

	"github.com/nsgo-dev/nsgo/core"
)

// Keep a small rendition for the sidebar and popovers to avoid decoding the
// full 1024 px application icon in every window.
//
//go:embed icons/spruce.png
var logoPNG []byte

// Logo sits beside the accessible product name.
func Logo(size core.Points) core.Image {
	return core.Image{Source: core.ImageSource{Data: logoPNG}, ElementsHidden: true,
		Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.NoShrink}}
}
