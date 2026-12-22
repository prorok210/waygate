package subpreview

import (
	"strings"

	"github.com/prorok210/waygate/internal/sub"
)

// Previewer builds canonical subscription URLs and renders inline SVG QR codes.
type Previewer struct {
	baseURL string
	prefix  string
}

// New constructs a subscription Previewer for the given public base URL and path prefix.
func New(baseURL, prefix string) Previewer {
	return Previewer{
		baseURL: baseURL,
		prefix:  prefix,
	}
}

// BuildSubURL constructs the canonical public subscription URL for subToken.
func (p Previewer) BuildSubURL(subToken string) string {
	prefix := strings.Trim(strings.TrimSpace(p.prefix), "/")
	if prefix == "" {
		prefix = "sub"
	}
	base := strings.TrimRight(strings.TrimSpace(p.baseURL), "/")
	if base == "" {
		return "/" + prefix + "/" + subToken
	}
	return base + "/" + prefix + "/" + subToken
}

// RenderQRSVG renders subURL as a sanitized inline SVG QR code.
func (p Previewer) RenderQRSVG(subURL string) (string, error) {
	return sub.RenderQRSVG(subURL)
}
