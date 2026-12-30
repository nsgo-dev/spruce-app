package kit

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestFontFollowsTheLanguage: the font after Inter is the one of the language shown; English and Simplified Chinese share one, since English texts name Chinese files.
func TestFontFollowsTheLanguage(t *testing.T) {
	if before := shown.Load(); before != nil {
		defer shown.Store(before)
	} else {
		defer shown.Store("")
	}
	fonts := map[string]string{}
	for _, lang := range []string{"zh-Hans", "zh-Hant", "ja", "ko"} {
		if other, taken := fonts[fontSans(lang)]; taken {
			t.Errorf("%s has the fonts of %s", lang, other)
		}
		fonts[fontSans(lang)] = lang
	}
	if fontSans("en") != fontSans("zh-Hans") {
		t.Errorf("English has %s", fontSans("en"))
	}
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		UseLanguage(cx)
		return core.View{}
	}, nsgotest.Locale("zh-Hans-CN"))
	if got := shown.Load(); got != "zh-Hans" {
		t.Errorf("the language is %q", got)
	}
}
