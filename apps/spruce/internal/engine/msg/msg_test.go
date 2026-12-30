package msg

import (
	"encoding/json"
	"testing"
)

func TestJSONKeepsEveryArgument(t *testing.T) {
	type holder struct {
		A Msg `json:"a"`
		B Msg `json:"b,omitzero"`
	}
	in := holder{A: New("area.key", Args{"count": 3, "ratio": 1.5, "name": "a <b> & c", "what": New("area.other", Args{"n": 1}), "list": []Msg{Raw("x"), New("area.y", nil)}})}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out holder
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if !out.A.Equal(in.A) || !out.B.IsZero() {
		t.Errorf("%s came back as %+v", data, out)
	}
}

// Text alone is a plain string, as a field that was a string wrote it, so files of older versions read and the command line's JSON stays as it was.
func TestTextIsAPlainString(t *testing.T) {
	type before struct {
		Title   string `json:"title"`
		Warning string `json:"warning,omitempty"`
	}
	type after struct {
		Title   Msg `json:"title"`
		Warning Msg `json:"warning,omitzero"`
	}
	for _, s := range []string{"", "系统缓存", `a <b> & "c"` + "\u2028"} {
		want, _ := json.Marshal(before{Title: s, Warning: s})
		got, err := json.Marshal(after{Title: Raw(s), Warning: Raw(s)})
		if err != nil || string(got) != string(want) {
			t.Errorf("%s, %v; want %s", got, err, want)
		}
		var back after
		if err := json.Unmarshal(want, &back); err != nil || back.Title.Text != s || back.Title.Key != "" {
			t.Errorf("%s read as %+v, %v", want, back, err)
		}
	}
}
