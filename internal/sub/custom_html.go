package sub

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"html/template"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
)

const (
	maxRenderedCustomHTMLBytes    = MaxCustomTemplateBytes * 4
	maxCustomTemplateCacheEntries = 64
)

// HTMLFormatLinks contains relative subscription download links by format.
type HTMLFormatLinks struct {
	VLESS   string `json:"vless"`
	SingBox string `json:"singbox"`
	Clash   string `json:"clash"`
	HTML    string `json:"html"`
	JSON    string `json:"json"`
	Xray    string `json:"xray,omitempty"`
}

// HTMLDeepLink represents a client application deep-link entry.
type HTMLDeepLink struct {
	ID   string       `json:"id"`
	Name string       `json:"name"`
	URL  template.URL `json:"url"`
}

// HTMLEndpointSummary describes safe, non-secret display metadata for an active endpoint.
type HTMLEndpointSummary struct {
	Label          string `json:"label"`
	Family         string `json:"family,omitempty"`
	Protocol       string `json:"protocol"`
	Transport      string `json:"transport"`
	Security       string `json:"security"`
	SourceCoreType string `json:"source_core_type,omitempty"`
	EntryCoreType  string `json:"entry_core_type,omitempty"`
	IsL4Relayed    bool   `json:"is_l4_relayed,omitempty"`
}

// HTMLFormatQR pairs a subscription format link with its QR code SVG.
type HTMLFormatQR struct {
	ID    string
	Label string
	URL   string
	QRSVG template.HTML
}

// HTMLMirrorLink pairs a mirror subscription URL with its display host, QR SVG, and client deep links.
type HTMLMirrorLink struct {
	Host      string
	URL       string
	QRSVG     template.HTML
	DeepLinks []HTMLDeepLink
	FormatQRs []HTMLFormatQR
}

// HTMLTemplateData is the sanitized view model exposed to custom HTML templates.
type HTMLTemplateData struct {
	Title             string
	Subtitle          string
	SupportURL        template.URL
	Announcement      string
	Username          string
	OwnerDisplayName  string
	SubscriptionName  string
	Status            string
	IsActive          bool
	InactiveNotice    string
	TrafficUsedBytes  int64
	TrafficLimitBytes int64
	TrafficSummary    string
	HasTrafficLimit   bool
	TrafficPercent    int
	ExpirySummary     string
	SubscriptionURL   string
	MirrorURLs        []string
	Mirrors           []HTMLMirrorLink
	QRSVG             template.HTML
	DeepLinks         []HTMLDeepLink
	EndpointLabels    []string
	EndpointSummaries []HTMLEndpointSummary
	FormatQRs         []HTMLFormatQR
	HasXHTTP          bool
	Lang              string
	Theme             string
	Formats           HTMLFormatLinks
}

var (
	customTemplateCacheMu sync.RWMutex
	customTemplateCache   = make(map[[32]byte]*template.Template)

	sampleDataOnce     sync.Once
	cachedActiveSample HTMLTemplateData
	cachedInactSample  HTMLTemplateData
)

type limitWriter struct {
	buf       bytes.Buffer
	remaining int
}

func newLimitWriter(limit int) *limitWriter {
	return &limitWriter{remaining: limit}
}

func (w *limitWriter) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		return 0, fmt.Errorf("%w: rendered output exceeds safety limit", ErrInvalidCustomTemplate)
	}
	w.remaining -= len(p)
	return w.buf.Write(p)
}

// ValidateCustomTemplate validates a user-provided Go html/template override fail-closed:
// size <= 256 KiB, non-empty, no NUL bytes, valid Go html/template syntax, executes cleanly
// within streaming output bounds against RFC 5737 / example.com active and inactive sample
// data, and contains no forbidden active HTML/script constructs (<script>, on* handlers,
// javascript: URIs, <meta http-equiv=...>, <iframe>, <object>, <embed>, <base>, <form>).
func ValidateCustomTemplate(raw string) error {
	_, err := compileAndValidateCustomTemplate(raw)
	return err
}

func compileAndValidateCustomTemplate(raw string) (*template.Template, error) {
	if len(raw) > MaxCustomTemplateBytes {
		return nil, fmt.Errorf("%w: template exceeds %d bytes", ErrInvalidCustomTemplate, MaxCustomTemplateBytes)
	}
	if strings.TrimSpace(raw) == "" {
		return nil, fmt.Errorf("%w: template must not be empty", ErrInvalidCustomTemplate)
	}
	if strings.ContainsRune(raw, 0) {
		return nil, fmt.Errorf("%w: template contains NUL byte", ErrInvalidCustomTemplate)
	}

	key := sha256.Sum256([]byte(raw))
	customTemplateCacheMu.RLock()
	if cached, ok := customTemplateCache[key]; ok {
		customTemplateCacheMu.RUnlock()
		return cached, nil
	}
	customTemplateCacheMu.RUnlock()

	tmpl, err := template.New("custom-subscription").Option("missingkey=error").Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: parse: %w", ErrInvalidCustomTemplate, err)
	}

	activeOut, err := executeBoundedTemplate(tmpl, sampleTemplateData(true))
	if err != nil {
		return nil, fmt.Errorf("%w: active sample execution: %w", ErrInvalidCustomTemplate, err)
	}
	if _, err := validateAndExtractCustomHTMLStyles(activeOut); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidCustomTemplate, err)
	}

	inactiveOut, err := executeBoundedTemplate(tmpl, sampleTemplateData(false))
	if err != nil {
		return nil, fmt.Errorf("%w: inactive sample execution: %w", ErrInvalidCustomTemplate, err)
	}
	if _, err := validateAndExtractCustomHTMLStyles(inactiveOut); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidCustomTemplate, err)
	}

	customTemplateCacheMu.Lock()
	if len(customTemplateCache) >= maxCustomTemplateCacheEntries {
		clear(customTemplateCache)
	}
	customTemplateCache[key] = tmpl
	customTemplateCacheMu.Unlock()
	return tmpl, nil
}

func executeBoundedTemplate(tmpl *template.Template, data HTMLTemplateData) (string, error) {
	lw := newLimitWriter(maxRenderedCustomHTMLBytes)
	if err := tmpl.Execute(lw, data); err != nil {
		return "", err
	}
	return lw.buf.String(), nil
}

func sampleTemplateData(active bool) HTMLTemplateData {
	sampleDataOnce.Do(func() {
		cachedActiveSample = buildSampleTemplateData(true)
		cachedInactSample = buildSampleTemplateData(false)
	})
	if active {
		return cachedActiveSample
	}
	return cachedInactSample
}

func buildSampleTemplateData(active bool) HTMLTemplateData {
	data := HTMLTemplateData{
		Title:             "Waygate",
		Subtitle:          "Personal VPN Access",
		SupportURL:        "https://support.example.com",
		Announcement:      "Maintenance window on Sunday 02:00 UTC.",
		Username:          "alex",
		OwnerDisplayName:  "Alex",
		SubscriptionName:  "iPhone",
		Status:            string(StatusActive),
		IsActive:          active,
		TrafficUsedBytes:  25 * 1024 * 1024 * 1024,
		TrafficLimitBytes: 100 * 1024 * 1024 * 1024,
		TrafficSummary:    "25.00 GiB / 100.00 GiB",
		HasTrafficLimit:   true,
		TrafficPercent:    25,
		ExpirySummary:     "2026-05-31 12:00 UTC",
		Lang:              LangEN,
		Theme:             ThemeSystem,
	}
	if !active {
		data.Status = string(StatusDisabled)
		data.InactiveNotice = inactiveStatusNotice(StatusDisabled, LangEN)
		return data
	}

	sampleURL := "https://sub.example.com/sub/preview-token-example"
	sampleMirrorURL := "https://sub-mirror.example.com/sub/preview-token-example"
	svg, _ := RenderQRSVG(sampleURL)
	mirrorSVG, _ := RenderQRSVG(sampleMirrorURL)
	data.SubscriptionURL = sampleURL
	data.MirrorURLs = []string{sampleMirrorURL}
	data.Mirrors = []HTMLMirrorLink{
		{
			Host: "sub-mirror.example.com",
			URL:  sampleMirrorURL,
			//nolint:gosec // G203: svg is generated strictly from QR integer module geometry with no embedded user markup.
			QRSVG:     template.HTML(mirrorSVG),
			DeepLinks: buildClientDeepLinks(sampleMirrorURL, data.Title, AllSupportedApps()),
			FormatQRs: buildFormatQRs(sampleMirrorURL),
		},
	}
	//nolint:gosec // G203: svg is generated strictly from QR integer module geometry with no embedded user markup.
	data.QRSVG = template.HTML(svg)
	data.DeepLinks = buildClientDeepLinks(sampleURL, data.Title, AllSupportedApps())
	data.EndpointLabels = []string{"Relay 1", "Exit IPv6"}
	data.EndpointSummaries = []HTMLEndpointSummary{
		{Label: "Relay 1", Family: "ipv4", Protocol: "VLESS", Transport: "XHTTP", Security: "REALITY", SourceCoreType: "xray", EntryCoreType: "haproxy", IsL4Relayed: true},
		{Label: "Exit IPv6", Family: "ipv6", Protocol: "VLESS", Transport: "XHTTP", Security: "REALITY", SourceCoreType: "xray", EntryCoreType: "xray"},
	}
	data.FormatQRs = buildFormatQRs(sampleURL)
	data.HasXHTTP = true
	data.Formats = defaultHTMLFormatLinks()
	return data
}

func renderCustomHTML(raw string, data HTMLTemplateData) (string, string, error) {
	tmpl, err := compileAndValidateCustomTemplate(raw)
	if err != nil {
		return "", "", err
	}
	rendered, err := executeBoundedTemplate(tmpl, data)
	if err != nil {
		return "", "", fmt.Errorf("%w: execute: %w", ErrInvalidCustomTemplate, err)
	}
	styles, err := validateAndExtractCustomHTMLStyles(rendered)
	if err != nil {
		return "", "", fmt.Errorf("%w: %w", ErrInvalidCustomTemplate, err)
	}
	return rendered, buildCustomHTMLCSP(styles), nil
}

func buildCustomHTMLCSP(styleBlocks []string) string {
	styleSrc := collectStyleCSPHashes(styleBlocks)
	return fmt.Sprintf(
		"default-src 'none'; style-src %s; script-src 'none'; img-src 'self' data:; connect-src 'none'; font-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
		styleSrc,
	)
}

func collectStyleCSPHashes(styleBlocks []string) string {
	if len(styleBlocks) == 0 {
		return "'none'"
	}
	seen := make(map[string]struct{}, len(styleBlocks))
	hashes := make([]string, 0, len(styleBlocks))
	for _, css := range styleBlocks {
		token := "'sha256-" + cspSHA256(css) + "'"
		if _, dup := seen[token]; dup {
			continue
		}
		seen[token] = struct{}{}
		hashes = append(hashes, token)
	}
	if len(hashes) == 0 {
		return "'none'"
	}
	return strings.Join(hashes, " ")
}

var forbiddenCustomHTMLTags = map[string]struct{}{
	"script":        {},
	"iframe":        {},
	"object":        {},
	"embed":         {},
	"applet":        {},
	"base":          {},
	"form":          {},
	"frame":         {},
	"frameset":      {},
	"portal":        {},
	"foreignobject": {},
	"noscript":      {},
	"animate":       {},
	"set":           {},
	"use":           {},
	"link":          {},
}

var urlBearingHTMLAttrs = map[string]struct{}{
	"href":       {},
	"src":        {},
	"xlink:href": {},
	"action":     {},
	"data":       {},
	"poster":     {},
	"background": {},
	"cite":       {},
	"ping":       {},
}

func validateAndExtractCustomHTMLStyles(rendered string) ([]string, error) {
	doc, err := html.Parse(strings.NewReader(rendered))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}
	var styles []string
	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if n.Type == html.ElementNode {
			if err := validateCustomHTMLElement(n, &styles); err != nil {
				return err
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if err := walk(c); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(doc); err != nil {
		return nil, err
	}
	return styles, nil
}

func validateCustomHTMLElement(n *html.Node, styles *[]string) error {
	tag := strings.ToLower(strings.TrimSpace(n.Data))
	if _, forbidden := forbiddenCustomHTMLTags[tag]; forbidden {
		return fmt.Errorf("forbidden HTML element <%s>", tag)
	}
	if err := validateCustomHTMLAttributes(tag, n.Attr); err != nil {
		return err
	}
	if tag == "style" {
		css := extractElementText(n)
		if err := validateCustomStyleContent(css); err != nil {
			return err
		}
		*styles = append(*styles, css)
	}
	return nil
}

func validateCustomHTMLAttributes(tag string, attrs []html.Attribute) error {
	for _, attr := range attrs {
		key := strings.ToLower(strings.TrimSpace(attr.Key))
		if attr.Namespace != "" {
			key = strings.ToLower(strings.TrimSpace(attr.Namespace)) + ":" + key
		}
		if strings.HasPrefix(key, "on") {
			return fmt.Errorf("forbidden inline event handler attribute %q", attr.Key)
		}
		if key == "srcdoc" || key == "formaction" {
			return fmt.Errorf("forbidden HTML attribute %q", attr.Key)
		}
		if tag == "meta" && key == "http-equiv" {
			return fmt.Errorf("forbidden <meta http-equiv> directive")
		}
		if key == "srcset" {
			if err := validateCustomHTMLSrcset(attr.Val); err != nil {
				return err
			}
			continue
		}
		if _, isURL := urlBearingHTMLAttrs[key]; isURL {
			if err := validateCustomHTMLAttrURL(key, attr.Val); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateCustomHTMLSrcset(rawVal string) error {
	// Validate each comma-separated candidate as a whole (after stripping whitespace/controls)
	// so `img.png 1x, javascript:alert(1) 2x`, `img.png,javascript:alert(1)`, and embedded
	// tab/newline obfuscations like `ja&#x09;vascript:alert(1) 1x` are all rejected.
	for _, part := range strings.Split(rawVal, ",") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		if err := validateCustomHTMLAttrURL("srcset", part); err != nil {
			return err
		}
	}
	return nil
}

func validateCustomHTMLAttrURL(attrName, rawVal string) error {
	compact := stripWhitespaceAndControls(rawVal)
	lower := strings.ToLower(compact)
	for _, bad := range []string{"javascript:", "vbscript:", "livescript:", "mocha:", "file:", "blob:"} {
		if strings.HasPrefix(lower, bad) {
			return fmt.Errorf("forbidden URI scheme in attribute %q", attrName)
		}
	}
	if strings.HasPrefix(lower, "data:") {
		if attrName == "src" && isSafeRasterDataURI(lower) {
			return nil
		}
		return fmt.Errorf("forbidden data: URI in attribute %q", attrName)
	}
	return nil
}

func isSafeRasterDataURI(lower string) bool {
	return strings.HasPrefix(lower, "data:image/png;") ||
		strings.HasPrefix(lower, "data:image/jpeg;") ||
		strings.HasPrefix(lower, "data:image/webp;") ||
		strings.HasPrefix(lower, "data:image/gif;")
}

func stripWhitespaceAndControls(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r <= 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func extractElementText(n *html.Node) string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return b.String()
}

func validateCustomStyleContent(css string) error {
	lower := strings.ToLower(stripWhitespaceAndControls(css))
	if strings.Contains(lower, "javascript:") || strings.Contains(lower, "expression(") || strings.Contains(lower, "@import") {
		return fmt.Errorf("forbidden CSS construct inside <style>")
	}
	return nil
}

// RenderPreviewHTML renders a safe subscription page preview using strictly
// RFC 5737 / example.com sample data and the provided PageConfig.
func RenderPreviewHTML(cfg PageConfig, sampleURL string) (string, string, error) {
	return RenderPreviewHTMLWithMirrors(cfg, sampleURL, nil)
}

// RenderPreviewHTMLWithMirrors renders a safe subscription page preview including
// optional configured mirror subscription URLs.
func RenderPreviewHTMLWithMirrors(cfg PageConfig, sampleURL string, mirrorURLs []string) (string, string, error) {
	normalized, err := ValidatePageConfig(cfg)
	if err != nil {
		return "", "", err
	}

	targetURL := strings.TrimSpace(sampleURL)
	if targetURL == "" {
		targetURL = "https://sub.example.com/sub/preview-token-example"
	} else {
		targetURL, err = validateSubscriptionURL(targetURL)
		if err != nil {
			return "", "", fmt.Errorf("%w: %w", ErrInvalidPageConfig, err)
		}
	}

	cleanMirrors := make([]string, 0, len(mirrorURLs))
	for _, m := range mirrorURLs {
		trimmed := strings.TrimSpace(m)
		if trimmed == "" {
			continue
		}
		validM, mErr := validateSubscriptionURL(trimmed)
		if mErr != nil {
			return "", "", fmt.Errorf("%w: %w", ErrInvalidPageConfig, mErr)
		}
		cleanMirrors = append(cleanMirrors, validM)
	}

	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	exp := now.Add(30 * 24 * time.Hour)
	sampleProfile := &Profile{
		Username:            "alex",
		OwnerDisplayName:    "Alex",
		SubscriptionName:    "iPhone",
		VLESSUUID:           "00000000-0000-4000-8000-000000000001",
		Status:              StatusActive,
		TrafficUsedBytes:    25 * 1024 * 1024 * 1024,
		TrafficLimitBytes:   100 * 1024 * 1024 * 1024,
		ExpireAt:            &exp,
		ProfileTitle:        defaultProfileTitle,
		UpdateIntervalHours: defaultUpdateIntervalHours,
		SubscriptionURL:     targetURL,
		MirrorURLs:          cleanMirrors,
		PageConfig:          &normalized,
		Endpoints: []Endpoint{
			{
				Label:  "Node 1",
				Host:   "198.51.100.10",
				Port:   443,
				SNI:    "node1.example.com",
				Family: "ipv4",
			},
			{
				Label:  "Node 2 IPv6",
				Host:   "2001:db8::10",
				Port:   443,
				SNI:    "node2.example.com",
				Family: "ipv6",
			},
		},
	}
	return RenderHTMLWithCSP(sampleProfile, now, "")
}
