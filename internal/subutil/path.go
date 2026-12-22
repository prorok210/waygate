package subutil

import (
	"net/url"
	"strings"
)

// HasUnsafePath reports whether u contains traversal, duplicate slashes,
// backslashes, NUL bytes, or encoded path separator/dot segments in Path/RawPath.
func HasUnsafePath(u *url.URL) bool {
	if u == nil {
		return true
	}
	p := u.Path
	if p == "" || !strings.HasPrefix(p, "/") {
		return true
	}
	if strings.Contains(p, "..") || strings.Contains(p, "//") || strings.ContainsAny(p, "\\\x00") {
		return true
	}
	if raw := u.RawPath; raw != "" {
		rawLower := strings.ToLower(raw)
		if strings.Contains(rawLower, "..") ||
			strings.Contains(rawLower, "//") ||
			strings.Contains(rawLower, "%2f") ||
			strings.Contains(rawLower, "%5c") ||
			strings.Contains(rawLower, "%2e") ||
			strings.Contains(rawLower, "%00") {
			return true
		}
	}
	return false
}
