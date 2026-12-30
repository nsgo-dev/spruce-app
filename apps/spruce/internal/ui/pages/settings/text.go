package settings

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
)

// text writes a text of the page in the language cx shows: a message of the catalog (locales.AppearanceLabel) or a function that fills one in. The page keeps texts as these functions and calls them in the bindings that show them, so a change of language, which this page makes, reaches every row without building it again.
type text func(cx *core.Scope) string

// in is t bound to cx, for a ContentFunc or a LabelFunc.
func (t text) in(cx *core.Scope) func() string { return func() string { return t(cx) } }

// verbatim is s in every language: a path, a unit, a name.
func verbatim(s string) text { return func(*core.Scope) string { return s } }

// inLanguage shows view and builds it again as the language changes, for the parts of package kit that take their texts as they are made. A draft or an error belongs outside it, where it outlasts the change.
func inLanguage(view func(cx *core.Scope) core.Node) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		locales.For(cx)
		return core.Func(view)
	})
}

// errorText is the sentence of err, "" for nil.
func errorText(cx *core.Scope, err error) string {
	if err == nil {
		return ""
	}
	return app.ErrorText(i18n.Language(cx), err)
}
