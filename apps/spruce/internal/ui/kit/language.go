package kit

import (
	"sync/atomic"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/locales"
)

// shown is the language FontSans picks its fonts for, a tag of the app's catalog; nothing before the first UseLanguage.
var shown atomic.Value

// UseLanguage makes FontSans name the fonts of the language the app shows, as the same Chinese character is drawn differently in Simplified Chinese, Traditional Chinese and Japanese. The windows' root views call it as they are made, which they are again as the language changes; the app shows one language in all of them.
func UseLanguage(cx *core.Scope) { shown.Store(locales.Catalog.Match(i18n.Language(cx))) }

// FontSans is the app's font list at every weight: Inter (bundled, Latin only), then the UI font macOS, Windows or Linux has for the language shown.
func FontSans() string {
	lang, _ := shown.Load().(string)
	return fontSans(lang)
}

func fontSans(lang string) string {
	switch lang {
	case "zh-Hant":
		return "Inter, PingFang TC, Microsoft JhengHei UI, Noto Sans TC, system-ui"
	case "ja":
		return "Inter, Hiragino Sans, Yu Gothic UI, Noto Sans JP, system-ui"
	case "ko":
		return "Inter, Apple SD Gothic Neo, Malgun Gothic, Noto Sans KR, system-ui"
	}
	return "Inter, PingFang SC, Microsoft YaHei UI, Noto Sans SC, system-ui"
}
