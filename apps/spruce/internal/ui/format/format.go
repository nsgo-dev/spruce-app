// Package format renders numbers, sizes, times and paths the way the pages show them. It is the Go form of src/components/common/format.ts.
package format

import (
	"math"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// windows is whether sizes and names follow Windows (Explorer, 回收站) rather than macOS (Finder, 废纸篓).
var windows = runtime.GOOS == "windows"

// Bytes renders a byte count the way the system's file manager does, e.g. "1.2 GB": 1000-based on macOS (Finder), 1024-based with the same KB/MB/GB symbols on Windows (Explorer); whole numbers below 1 MB, one decimal from 1 MB up; a negative count is "0 B". The base must match internal/app's spaceMegabyte.
func Bytes(n int64) string { return BytesIn(n, windows) }

// sizeUnits are the symbols Bytes uses, from bytes up.
var sizeUnits = []string{"B", "KB", "MB", "GB", "TB", "PB", "EB"}

// BytesIn is Bytes with the base chosen: binary counts in 1024s.
func BytesIn(n int64, binary bool) string {
	if n <= 0 {
		return "0 B"
	}
	base := 1000.0
	if binary {
		base = 1024
	}
	v := float64(n)
	e := min(int(math.Floor(math.Log(v)/math.Log(base))), len(sizeUnits)-1)
	val := v / math.Pow(base, float64(e))
	decimals := 1
	if v < base*base {
		decimals = 0
	}
	p := math.Pow(10, float64(decimals))
	val = math.Round(val*p) / p
	// Rounding up to a whole next unit ("1000 KB") reads as that unit ("1 MB").
	if val == base && e < len(sizeUnits)-1 {
		val, e = 1, e+1
	}
	return strconv.FormatFloat(val, 'f', -1, 64) + " " + sizeUnits[e]
}

// Thousands renders n with a comma every three digits, "12,345".
func Thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// TruncateMiddle shortens s to at most max characters (runes) by replacing its middle with "…", keeping 60% of the rest at the end, which for a path is the file name.
func TruncateMiddle(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	keep := max - 1
	tail := int(math.Ceil(float64(keep) * 0.6))
	return string(r[:keep-tail]) + "…" + string(r[len(r)-tail:])
}

// trimSeparators drops the separators at the end of path, of either platform.
func trimSeparators(path string) string { return strings.TrimRight(path, `/\`) }

// lastSeparator is the index of path's last separator, of either platform, or -1.
func lastSeparator(path string) int { return strings.LastIndexAny(path, `/\`) }

// BaseName returns the last component of path, for either separator.
func BaseName(path string) string {
	p := trimSeparators(path)
	return p[lastSeparator(p)+1:]
}

// ParentPath returns path without its last component, for either separator: "/a" gives "/".
func ParentPath(path string) string {
	p := trimSeparators(path)
	i := lastSeparator(p)
	if i <= 0 {
		return p[:i+1]
	}
	return p[:i]
}

// Tilde writes path with the home folder as ~, as shells do, and leaves a path outside it, or any path without a home, as it is.
func Tilde(path, home string) string {
	if home == "" {
		return path
	}
	rel, err := filepath.Rel(home, path)
	switch {
	case err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel):
		return path
	case rel == ".":
		return "~"
	}
	return "~" + string(filepath.Separator) + rel
}
