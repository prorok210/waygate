package subutil

import (
	"strconv"
	"strings"
)

// Supported subscription page languages.
const (
	LangEN = "en"
	LangRU = "ru"
)

// NegotiatePageLang returns the supported page language ("en" or "ru") selected
// from Accept-Language, or "" when no supported language is explicitly requested.
func NegotiatePageLang(acceptLanguage string) string {
	bestLang := ""
	bestQ := -1.0
	for _, part := range strings.Split(acceptLanguage, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		tag, q := parseAcceptLangItem(part)
		if q <= 0 {
			continue
		}
		mapped := matchSupportedLang(tag)
		if mapped == "" {
			continue
		}
		if q > bestQ {
			bestQ = q
			bestLang = mapped
		}
	}
	return bestLang
}

func parseAcceptLangItem(item string) (string, float64) {
	tag := item
	q := 1.0
	if semi := strings.IndexByte(item, ';'); semi >= 0 {
		tag = strings.TrimSpace(item[:semi])
		for _, param := range strings.Split(item[semi+1:], ";") {
			p := strings.TrimSpace(param)
			if len(p) < 3 || (p[0] != 'q' && p[0] != 'Q') {
				continue
			}
			rest := strings.TrimSpace(p[1:])
			if !strings.HasPrefix(rest, "=") {
				continue
			}
			if parsed, err := strconv.ParseFloat(strings.TrimSpace(rest[1:]), 64); err == nil {
				q = parsed
			} else {
				q = 0
			}
		}
	}
	return strings.ToLower(tag), q
}

func matchSupportedLang(tag string) string {
	if tag == LangRU || strings.HasPrefix(tag, "ru-") {
		return LangRU
	}
	if tag == LangEN || strings.HasPrefix(tag, "en-") {
		return LangEN
	}
	return ""
}
