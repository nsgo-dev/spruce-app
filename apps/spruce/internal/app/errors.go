package app

import (
	"errors"

	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/engmsg"
)

// Error is an error the page shows: Msg is its sentence, and Err, which may be nil, what it stands for, so the command line can tell a busy refusal apart with errors.Is.
type Error struct {
	Msg msg.Msg
	Err error
}

// Error is the sentence in Simplified Chinese, as --json writes it. What the user reads comes from ErrorText.
func (e *Error) Error() string { return engmsg.Stored(e.Msg) }

func (e *Error) Unwrap() error { return e.Err }

// fail returns the error that shows m.
func fail(m msg.Msg) error { return &Error{Msg: m} }

// ErrorText is the sentence of an error of this package in lang, a BCP 47 tag.
func ErrorText(lang string, err error) string {
	return engmsg.Render(lang, msgOf(err))
}

// msgOf is the message of an error of this package.
func msgOf(err error) msg.Msg {
	var e *Error
	if errors.As(err, &e) {
		return e.Msg
	}
	return msg.Raw(err.Error())
}

// lineOf is a history line that says m.
func lineOf(m msg.Msg) history.Line { return history.Line{Msg: m, Text: engmsg.Stored(m)} }

// pathLine is a history line that says m about path.
func pathLine(m msg.Msg, path string) history.Line {
	return history.Line{Msg: m, Text: engmsg.Stored(m), Path: path}
}

// stored returns r with the text older versions and scripts read.
func stored(r taskresult.Result) taskresult.Result {
	if !r.Msg.IsZero() {
		r.Message = engmsg.Stored(r.Msg)
	}
	return r
}
