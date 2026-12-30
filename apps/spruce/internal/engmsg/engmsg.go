// Package engmsg writes the engine's messages (package msg) in a language. Each folder here is the catalog of one area of the engine, whose keys are "<area>.<message>": advice for the recommendations, cleaners for the scanners and the cleaning, maintenance for its tasks, app for the controllers and the history. render_gen.go calls each message by its key; go generate writes it once a catalog changed.
package engmsg

import (
	"log/slog"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/engmsg/app/locales"
	"spruce/apps/spruce/internal/ui/format"
)

//go:generate go run ./gen

// Render writes m in lang, a BCP 47 tag. Text alone is written as it is, and a message lang lacks in English. A key no catalog has, as one a newer version stored, is a general sentence and logged: a confirmation must never be blank.
func Render(lang string, m msg.Msg) string {
	if m.Key == "" {
		return m.Text
	}
	if write, ok := writers[m.Key]; ok {
		return write(lang, args{lang, m})
	}
	if m.Text != "" {
		return m.Text
	}
	slog.Error("no such message", "component", "engmsg", "key", m.Key)
	return locales.In(lang).UnknownMessage()
}

// Named is label in lang, a name the engine gave a disk or a folder; name, as the system has it, where it gave none.
func Named(lang string, label msg.Msg, name string) string {
	if label.IsZero() {
		return name
	}
	return Render(lang, label)
}

// Stored writes m as files and --json hold it: in Simplified Chinese whatever the app's language, as versions with one language did.
func Stored(m msg.Msg) string { return Render("zh-Hans", m) }

// For writes m in the language the app shows under cx; a binding that reads it follows a change.
func For(cx *core.Scope, m msg.Msg) string { return Render(i18n.Language(cx), m) }

// Line is a line of the history in lang: the text it was recorded with where that is all it has.
func Line(lang string, l history.Line) string {
	if l.Msg.IsZero() {
		return l.Text
	}
	return Render(lang, l.Msg)
}

// Result is the sentence of a maintenance result in lang, as Line.
func Result(lang string, r taskresult.Result) string {
	if r.Msg.IsZero() {
		return r.Message
	}
	return Render(lang, r.Msg)
}

// args reads the arguments of a message for lang. One that is missing or of another type reads as zero, which TestEveryMessage and the tests of its producer catch.
type args struct {
	lang string
	m    msg.Msg
}

func (a args) str(name string) string {
	switch v := a.m.Args[name].(type) {
	case string:
		return v
	case msg.Msg:
		return Render(a.lang, v)
	case []msg.Msg:
		items := make([]string, len(v))
		for i, it := range v {
			items[i] = Render(a.lang, it)
		}
		// Chinese sets the items of a list apart with 、 alone, where the last "和" of format.List would read as part of the sentence around it.
		if strings.HasPrefix(a.lang, "zh") {
			return strings.Join(items, "、")
		}
		return format.In(a.lang).List(items)
	case nil:
		// The names of the system's own places are written by every message that has them without its producer saying so.
		switch name {
		case "trash":
			return format.In(a.lang).Trash()
		case "fileManager":
			return format.In(a.lang).FileManager()
		}
	}
	slog.Error("message without its argument", "component", "engmsg", "key", a.m.Key, "arg", name)
	return ""
}

func (a args) num(name string) int {
	switch v := a.m.Args[name].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	slog.Error("message without its argument", "component", "engmsg", "key", a.m.Key, "arg", name)
	return 0
}
