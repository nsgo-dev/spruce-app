package cli

import (
	"errors"
	"strings"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/cli/locales"
)

// jsonLang is the language of every text of --json, whatever the user's: scripts of jsonVersion know the output so.
const jsonLang = "zh-Hans"

// Language is the language the command line writes to the terminal in, a tag of its catalog: the one chosen in the settings (setting, "" when they leave it to the system), else the one the environment names (getenv is os.Getenv), else the system's.
func Language(setting string, getenv func(string) string) string {
	if setting != "" {
		return locales.Catalog.Match(setting)
	}
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := getenv(name); v != "" {
			return locales.Catalog.Match(localeTag(v))
		}
	}
	return systemLanguage()
}

// localeTag is the BCP 47 tag of a locale as the environment names it: "zh-CN" for "zh_CN.UTF-8". C and POSIX, which name no language, are English.
func localeTag(v string) string {
	if i := strings.IndexAny(v, ".@"); i >= 0 {
		v = v[:i]
	}
	if v == "C" || v == "POSIX" {
		return "en"
	}
	return strings.ReplaceAll(v, "_", "-")
}

// systemLanguage stands for the system's language, which NSGo tells only a running app (nsgo-dev/nsgo#7203): Simplified Chinese, the one language Spruce had before.
func systemLanguage() string { return "zh-Hans" }

// text is a sentence that is written once its language is known.
type text func(m locales.Messages) string

// textError is an error of the command line itself. Its Error is in the language of --json; errorText writes it in another.
type textError struct{ text text }

func (e *textError) Error() string { return e.text(locales.In(jsonLang)) }

func failure(t text) error { return &textError{t} }

// errorText is err in lang: a sentence of the command line or of a controller, or else what the system said.
func errorText(lang string, err error) string {
	var e *textError
	if errors.As(err, &e) {
		return e.text(locales.In(lang))
	}
	return app.ErrorText(lang, err)
}

// say returns the command line's messages in the user's language.
func (r *run) say() locales.Messages { return locales.In(r.d.Language) }

// outLang is the language of what goes to stdout: the user's, or that of --json. Notes on stderr are in the user's either way.
func (r *run) outLang() string {
	if r.json {
		return jsonLang
	}
	return r.d.Language
}
