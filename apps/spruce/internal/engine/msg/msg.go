// Package msg is text the engine hands to whoever shows it: which message, with which arguments, so that it is written in the reader's language when it is shown rather than in one language when it is made. internal/engmsg holds the messages and writes them; the engine itself knows no language.
package msg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
)

// Args are a message's arguments by name. A count is an int. A name, a size or a path is a string, already formatted. A Msg is written in the reader's language first, and a []Msg as a list in it.
type Args map[string]any

// Msg is one message; the zero Msg is no text.
type Msg struct {
	// Key names the message, "<area>.<message>" as in internal/engmsg's catalogs; "" for one that is only Text.
	Key  string
	Args Args
	// Text is shown as it is: a name, a path, or a sentence stored by a version that had one language.
	Text string
}

// New returns the message key with args.
func New(key string, args Args) Msg { return Msg{Key: key, Args: args} }

// Raw returns text as a message that reads the same in every language.
func Raw(text string) Msg { return Msg{Text: text} }

// IsZero reports whether m is no text, which also leaves it out of JSON (omitzero).
func (m Msg) IsZero() bool { return m.Key == "" && m.Text == "" }

// String is m for a log or a test's failure: its text, or its key and arguments. What the user reads comes from internal/engmsg.
func (m Msg) String() string {
	if m.Key == "" {
		return m.Text
	}
	return fmt.Sprintf("%s%v", m.Key, map[string]any(m.Args))
}

// Equal reports whether m and o say the same.
func (m Msg) Equal(o Msg) bool {
	return m.Key == o.Key && m.Text == o.Text && maps.EqualFunc(m.Args, o.Args, func(a, b any) bool { return reflect.DeepEqual(a, b) })
}

// wire is a keyed Msg in JSON.
type wire struct {
	Key  string `json:"key"`
	Args Args   `json:"args,omitempty"`
}

// MarshalJSON writes a message that is only text as a string, as the versions before there were messages did, and any other as its key and arguments.
func (m Msg) MarshalJSON() ([]byte, error) {
	if m.Key == "" {
		return marshal(m.Text)
	}
	return marshal(wire{m.Key, m.Args})
}

// marshal is json.Marshal without the escapes for HTML, which the encoder around it adds when it wants them.
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err := e.Encode(v)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), err
}

// UnmarshalJSON reads what MarshalJSON writes, with every argument of the type it was made with.
func (m *Msg) UnmarshalJSON(data []byte) error {
	*m = Msg{}
	if len(data) == 0 || data[0] != '{' {
		return json.Unmarshal(data, &m.Text)
	}
	var w struct {
		Key  string                     `json:"key"`
		Args map[string]json.RawMessage `json:"args"`
	}
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	m.Key = w.Key
	if len(w.Args) == 0 {
		return nil
	}
	m.Args = make(Args, len(w.Args))
	for name, raw := range w.Args {
		v, err := arg(raw)
		if err != nil {
			return err
		}
		m.Args[name] = v
	}
	return nil
}

func arg(raw json.RawMessage) (any, error) {
	switch raw[0] {
	case '{':
		var m Msg
		err := json.Unmarshal(raw, &m)
		return m, err
	case '[':
		var ms []Msg
		err := json.Unmarshal(raw, &ms)
		return ms, err
	case '"':
		var s string
		err := json.Unmarshal(raw, &s)
		return s, err
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, nil
	}
	var f float64
	err := json.Unmarshal(raw, &f)
	return f, err
}
