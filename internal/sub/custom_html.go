package sub

import (
	"bytes"
	"fmt"
	"html/template"
	"regexp"
	"strings"
	"time"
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
	customStyleBlockRe  = regexp.MustCompile(`(?is)<style(?:\s[^>]*)?>(.*?)</style>`)
	customScriptBlockRe = regexp.MustCompile(`(?is)<script(?:\s[^>]*)?>(.*?)</script>`)
)

// ValidateCustomTemplate validates a user-provided Go html/template override fail-closed:
// size <= 256 KiB, non-empty, no NUL bytes, valid Go html/template syntax, and executes
// cleanly against RFC 5737 / example.com active and inactive sample data.
func ValidateCustomTemplate(raw string) error {
	if len(raw) > MaxCustomTemplateBytes {
		return fmt.Errorf("%w: template exceeds %d bytes", ErrInvalidCustomTemplate, MaxCustomTemplateBytes)
	}
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("%w: template must not be empty", ErrInvalidCustomTemplate)
	}
	if strings.ContainsRune(raw, 0) {
		return fmt.Errorf("%w: template contains NUL byte", ErrInvalidCustomTemplate)
	}

	tmpl, err := template.New("custom-subscription").Option("missingkey=error").Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: parse: %w", ErrInvalidCustomTemplate, err)
	}

	activeSample := sampleTemplateData(true)
	if err := executeBoundedTemplate(tmpl, activeSample); err != nil {
		return fmt.Errorf("%w: active sample execution: %w", ErrInvalidCustomTemplate, err)
	}
	inactiveSample := sampleTemplateData(false)
	if err := executeBoundedTemplate(tmpl, inactiveSample); err != nil {
		return fmt.Errorf("%w: inactive sample execution: %w", ErrInvalidCustomTemplate, err)
	}
	return nil
}

func executeBoundedTemplate(tmpl *template.Template, data HTMLTemplateData) error {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return err
	}
	if buf.Len() > MaxCustomTemplateBytes*4 {
		return fmt.Errorf("rendered output exceeds safety limit")
	}
	return nil
}

func sampleTemplateData(active bool) HTMLTemplateData {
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
	if err := ValidateCustomTemplate(raw); err != nil {
		return "", "", err
	}
	tmpl, err := template.New("custom-subscription").Option("missingkey=error").Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("%w: parse: %w", ErrInvalidCustomTemplate, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", "", fmt.Errorf("%w: execute: %w", ErrInvalidCustomTemplate, err)
	}
	if buf.Len() > MaxCustomTemplateBytes*4 {
		return "", "", fmt.Errorf("%w: rendered output exceeds safety limit", ErrInvalidCustomTemplate)
	}
	rendered := buf.String()
	return rendered, buildCustomHTMLCSP(rendered), nil
}

func buildCustomHTMLCSP(renderedHTML string) string {
	styleSrc := collectCSPHashes(customStyleBlockRe, renderedHTML)
	scriptSrc := collectCSPHashes(customScriptBlockRe, renderedHTML)
	return fmt.Sprintf(
		"default-src 'none'; style-src %s; script-src %s; img-src 'self' data:; connect-src 'none'; font-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
		styleSrc,
		scriptSrc,
	)
}

func collectCSPHashes(re *regexp.Regexp, html string) string {
	matches := re.FindAllStringSubmatch(html, -1)
	if len(matches) == 0 {
		return "'none'"
	}
	seen := make(map[string]struct{}, len(matches))
	hashes := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		token := "'sha256-" + cspSHA256(m[1]) + "'"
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
