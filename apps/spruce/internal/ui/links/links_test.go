package links

import (
	"maps"
	"net/url"
	"slices"
	"testing"
)

func TestAddresses(t *testing.T) {
	for got, want := range map[string]string{
		Site:                                 "https://spruce.yldm.ai",
		LatestRelease:                        "https://github.com/nsgo-dev/spruce-app/releases/latest",
		Issues:                               "https://github.com/nsgo-dev/spruce-app/issues",
		License:                              "https://github.com/nsgo-dev/spruce-app/blob/main/LICENSE",
		Release("0.4.0"):                     "https://github.com/nsgo-dev/spruce-app/releases/tag/v0.4.0",
		Release(""):                          "https://github.com/nsgo-dev/spruce-app/releases",
		NewIssue("0.4.0", "darwin", "arm64"): "https://github.com/nsgo-dev/spruce-app/issues/new?body=Version%3A+0.4.0%0AOS%3A+darwin%0AArchitecture%3A+arm64%0A",
	} {
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

// The three values are all the address says, whatever they hold.
func TestNewIssueSendsOnlyVersionSystemAndArchitecture(t *testing.T) {
	for _, c := range []struct{ version, os, arch, body string }{
		{"0.4.0", "windows", "amd64", "Version: 0.4.0\nOS: windows\nArchitecture: amd64\n"},
		{"", "darwin", "arm64", "Version: development\nOS: darwin\nArchitecture: arm64\n"},
		{"1.0&title=x#y", "a b", "ü+%", "Version: 1.0&title=x#y\nOS: a b\nArchitecture: ü+%\n"},
	} {
		u, err := url.Parse(NewIssue(c.version, c.os, c.arch))
		if err != nil {
			t.Fatal(err)
		}
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			t.Fatal(err)
		}
		if u.Host != "github.com" || u.Path != "/nsgo-dev/spruce-app/issues/new" || u.Fragment != "" || u.User != nil {
			t.Errorf("address %s", u)
		}
		if keys := slices.Collect(maps.Keys(q)); !slices.Equal(keys, []string{"body"}) || len(q["body"]) != 1 || q.Get("body") != c.body {
			t.Errorf("query %v, want only the body %q", q, c.body)
		}
	}
}

func TestReleaseEscapesTheVersion(t *testing.T) {
	if got, want := Release("1.0/../x?y"), releases+"/tag/v1.0%2F..%2Fx%3Fy"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
