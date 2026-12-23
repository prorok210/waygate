package subpreview

import (
	"strings"

	"github.com/prorok210/waygate/internal/sub"
)

// MirrorLink pairs a configured mirror origin with its canonical subscription URL.
type MirrorLink struct {
	BaseURL string
	SubURL  string
}

// Previewer builds canonical subscription URLs, mirror links, and inline SVG QR codes.
type Previewer struct {
	baseURL    string
	mirrorURLs []string
	prefix     string
}

// New constructs a subscription Previewer for the given public base URL and path prefix.
func New(baseURL, prefix string) Previewer {
	return Previewer{
		baseURL: baseURL,
		prefix:  prefix,
	}
}

// NewWithMirrors constructs a subscription Previewer including optional mirror base URLs.
func NewWithMirrors(baseURL string, mirrorURLs []string, prefix string) Previewer {
	return Previewer{
		baseURL:    baseURL,
		mirrorURLs: mirrorURLs,
		prefix:     prefix,
	}
}

func (p Previewer) normalizedPrefix() string {
	prefix := strings.Trim(strings.TrimSpace(p.prefix), "/")
	if prefix == "" {
		return "sub"
	}
	return prefix
}

// BuildSubURL constructs the canonical public subscription URL for subToken.
func (p Previewer) BuildSubURL(subToken string) string {
	prefix := p.normalizedPrefix()
	base := strings.TrimRight(strings.TrimSpace(p.baseURL), "/")
	if base == "" {
		return "/" + prefix + "/" + subToken
	}
	return base + "/" + prefix + "/" + subToken
}

// BuildSubMirrors constructs canonical mirror subscription links for subToken,
// skipping empty entries and duplicates of the primary base URL (case-insensitive).
func (p Previewer) BuildSubMirrors(subToken string) []MirrorLink {
	if len(p.mirrorURLs) == 0 {
		return nil
	}
	prefix := p.normalizedPrefix()
	primaryBase := strings.TrimRight(strings.TrimSpace(p.baseURL), "/")
	out := make([]MirrorLink, 0, len(p.mirrorURLs))
	for _, rawBase := range p.mirrorURLs {
		base := strings.TrimRight(strings.TrimSpace(rawBase), "/")
		if base == "" || strings.EqualFold(base, primaryBase) {
			continue
		}
		out = append(out, MirrorLink{
			BaseURL: base,
			SubURL:  base + "/" + prefix + "/" + subToken,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// RenderQRSVG renders subURL as a sanitized inline SVG QR code.
func (p Previewer) RenderQRSVG(subURL string) (string, error) {
	return sub.RenderQRSVG(subURL)
}
