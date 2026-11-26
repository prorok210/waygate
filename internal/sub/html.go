package sub

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"strings"
	"time"
)

const htmlPageCSS = `:root{color-scheme:light dark;--bg:#f5f7fb;--card:#ffffff;--text:#111827;--muted:#4b5563;--border:#d1d5db;--accent:#2563eb;--accent-text:#ffffff;--ok-bg:#dcfce7;--ok-fg:#166534;--warn-bg:#fef3c7;--warn-fg:#92400e;--err-bg:#fee2e2;--err-fg:#991b1b}
@media (prefers-color-scheme:dark){:root{--bg:#0f172a;--card:#1e293b;--text:#f8fafc;--muted:#94a3b8;--border:#334155;--accent:#3b82f6;--accent-text:#ffffff;--ok-bg:#052e16;--ok-fg:#86efac;--warn-bg:#451a03;--warn-fg:#fcd34d;--err-bg:#450a0a;--err-fg:#fca5a5}}
*{box-sizing:border-box}
body{margin:0;padding:24px 16px;font-family:system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;background:var(--bg);color:var(--text);line-height:1.5}
.wrap{max-width:680px;margin:0 auto;display:grid;gap:16px}
.card{background:var(--card);border:1px solid var(--border);border-radius:14px;padding:20px}
.head{display:flex;justify-content:space-between;align-items:center;gap:12px;flex-wrap:wrap}
h1{margin:0;font-size:1.35rem}
h2{margin:0 0 12px;font-size:1rem}
.muted{color:var(--muted);font-size:0.9rem}
.badge{display:inline-block;padding:4px 10px;border-radius:999px;font-size:0.8rem;font-weight:600;text-transform:uppercase;letter-spacing:0.04em}
.badge-active{background:var(--ok-bg);color:var(--ok-fg)}
.badge-disabled,.badge-expired{background:var(--err-bg);color:var(--err-fg)}
.badge-limited{background:var(--warn-bg);color:var(--warn-fg)}
.stats{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:12px;margin-top:16px}
.stat{padding:12px;border:1px solid var(--border);border-radius:10px}
.stat-label{font-size:0.8rem;color:var(--muted);margin-bottom:4px}
.stat-val{font-weight:600;font-size:0.95rem}
progress{width:100%;height:10px;margin-top:8px;accent-color:var(--accent)}
.notice{padding:14px 16px;border-radius:10px;background:var(--err-bg);color:var(--err-fg);font-weight:500}
.notice-limited{background:var(--warn-bg);color:var(--warn-fg)}
.qr-box{display:flex;justify-content:center;padding:16px;background:#ffffff;border-radius:12px;border:1px solid var(--border);margin:0 auto 16px;width:fit-content}
.qr-box svg{display:block;width:220px;height:220px;max-width:100%;height:auto}
.copy-row{display:flex;gap:8px;flex-wrap:wrap}
.url-input{flex:1 1 240px;min-width:0;padding:10px 12px;border:1px solid var(--border);border-radius:8px;background:var(--bg);color:var(--text);font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:0.85rem}
.btn{display:inline-flex;align-items:center;justify-content:center;padding:10px 14px;border-radius:8px;border:1px solid var(--border);background:var(--card);color:var(--text);text-decoration:none;font-size:0.9rem;font-weight:500;cursor:pointer}
.btn-primary{background:var(--accent);border-color:var(--accent);color:var(--accent-text)}
.btn-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(130px,1fr));gap:8px}
.endpoints{margin:0;padding-left:18px;font-size:0.9rem;color:var(--muted)}
.compat-note{margin:12px 0 0;font-size:0.85rem;color:var(--muted)}
`

const htmlPageJS = `(function(){var btn=document.getElementById("copy-sub-btn");var inp=document.getElementById("sub-url-input");if(!btn||!inp){return;}btn.addEventListener("click",function(){var text=inp.value;function mark(){btn.textContent="Copied";setTimeout(function(){btn.textContent="Copy URL";},1800);}if(navigator.clipboard&&navigator.clipboard.writeText){navigator.clipboard.writeText(text).then(mark,fallback);}else{fallback();}function fallback(){inp.focus();inp.select();try{document.execCommand("copy");mark();}catch(e){}}});})();`

const htmlPageTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="referrer" content="no-referrer">
<title>{{.Title}}</title>
<style>{{.CSS}}</style>
</head>
<body>
<main class="wrap">
  <section class="card">
    <div class="head">
      <div>
        <h1>{{.Title}}</h1>
        {{- if .Username}}
        <div class="muted">{{.Username}}</div>
        {{- end}}
      </div>
      <span class="badge badge-{{.Status}}">{{.Status}}</span>
    </div>
    <div class="stats">
      <div class="stat">
        <div class="stat-label">Traffic</div>
        <div class="stat-val">{{.TrafficSummary}}</div>
        {{- if .HasTrafficLimit}}
        <progress value="{{.TrafficPercent}}" max="100"></progress>
        {{- end}}
      </div>
      <div class="stat">
        <div class="stat-label">Expires</div>
        <div class="stat-val">{{.ExpirySummary}}</div>
      </div>
    </div>
  </section>

  {{- if .IsActive}}
  {{- if .SubscriptionURL}}
  <section class="card">
    <h2>Subscription Link</h2>
    {{- if .QRSVG}}
    <div class="qr-box">{{.QRSVG}}</div>
    {{- end}}
    <div class="copy-row">
      <input id="sub-url-input" class="url-input" type="text" readonly value="{{.SubscriptionURL}}" aria-label="Subscription URL">
      <button id="copy-sub-btn" class="btn btn-primary" type="button">Copy URL</button>
    </div>
  </section>

  <section class="card">
    <h2>Open in App</h2>
    <div class="btn-grid">
      {{- range .DeepLinks}}
      <a class="btn" href="{{.URL}}">{{.Name}}</a>
      {{- end}}
    </div>
  </section>
  {{- end}}

  <section class="card">
    <h2>Download Formats</h2>
    <div class="btn-grid">
      <a class="btn" href="?format=vless">VLESS (Base64)</a>
      <a class="btn" href="?format=singbox">sing-box (JSON)</a>
      <a class="btn" href="?format=clash">Clash / Mihomo (YAML)</a>
    </div>
    {{- if .HasXHTTP}}
    <p class="compat-note">Note: XHTTP profiles work best with Happ, v2rayNG, Hiddify, Streisand, and Mihomo/Clash. Upstream sing-box does not natively support Xray XHTTP.</p>
    {{- end}}
  </section>

  {{- if .EndpointLabels}}
  <section class="card">
    <h2>Available Nodes ({{len .EndpointLabels}})</h2>
    <ul class="endpoints">
      {{- range .EndpointLabels}}
      <li>{{.}}</li>
      {{- end}}
    </ul>
  </section>
  {{- end}}
  {{- else}}
  <section class="card">
    <div class="notice{{if eq .Status "limited"}} notice-limited{{end}}" role="status">{{.InactiveNotice}}</div>
  </section>
  {{- end}}
</main>
{{- if and .IsActive .SubscriptionURL}}
<script>{{.JS}}</script>
{{- end}}
</body>
</html>
`

var (
	htmlPageCSP  string
	htmlTemplate *template.Template
)

func init() {
	htmlPageCSP = fmt.Sprintf(
		"default-src 'none'; style-src 'sha256-%s'; script-src 'sha256-%s'; img-src 'none'; connect-src 'none'; font-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
		cspSHA256(htmlPageCSS),
		cspSHA256(htmlPageJS),
	)
	htmlTemplate = template.Must(template.New("subscription").Parse(htmlPageTemplate))
}

func cspSHA256(s string) string {
	sum := sha256.Sum256([]byte(s))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// HTMLContentSecurityPolicy returns the strict Content-Security-Policy header
// matching the inline styles and copy script emitted by RenderHTML.
func HTMLContentSecurityPolicy() string {
	return htmlPageCSP
}

type htmlDeepLink struct {
	Name string
	URL  template.URL
}

type htmlViewData struct {
	Title           string
	Username        string
	Status          string
	IsActive        bool
	InactiveNotice  string
	TrafficSummary  string
	HasTrafficLimit bool
	TrafficPercent  int
	ExpirySummary   string
	SubscriptionURL string
	QRSVG           template.HTML
	DeepLinks       []htmlDeepLink
	EndpointLabels  []string
	HasXHTTP        bool
	CSS             template.CSS
	JS              template.JS
}

// RenderHTML renders a self-contained responsive HTML subscription page evaluated at time.Now().
func RenderHTML(p *Profile) (string, error) {
	return RenderHTMLAt(p, time.Now())
}

// RenderHTMLAt renders a self-contained responsive HTML subscription page evaluated at time now.
// When the profile is inactive (disabled, expired, limited), no proxy URIs, endpoints,
// format download links, or client deep-links are rendered.
func RenderHTMLAt(p *Profile, now time.Time) (string, error) {
	if p == nil {
		return "", ErrInvalidProfile
	}

	status := EffectiveStatus(p, now)
	isActive := status == StatusActive
	title := effectiveProfileTitle(p)
	trafficSummary, hasLimit, trafficPct := summarizeTraffic(p.TrafficUsedBytes, p.TrafficLimitBytes)

	expirySummary := "No expiration"
	if p.ExpireAt != nil && !p.ExpireAt.IsZero() {
		expirySummary = p.ExpireAt.UTC().Format("2006-01-02 15:04 UTC")
	}

	data := htmlViewData{
		Title:           title,
		Username:        p.Username,
		Status:          string(status),
		IsActive:        isActive,
		TrafficSummary:  trafficSummary,
		HasTrafficLimit: hasLimit,
		TrafficPercent:  trafficPct,
		ExpirySummary:   expirySummary,
		//nolint:gosec // G203: compile-time constant CSS verified by CSP SHA-256 hash.
		CSS: template.CSS(htmlPageCSS),
		//nolint:gosec // G203: compile-time constant JS verified by CSP SHA-256 hash.
		JS: template.JS(htmlPageJS),
	}

	if !isActive {
		data.InactiveNotice = inactiveStatusNotice(status)
	} else if err := populateActiveHTMLData(&data, p, title, now); err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := htmlTemplate.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func summarizeTraffic(used, limit int64) (summary string, hasLimit bool, percent int) {
	if used < 0 {
		used = 0
	}
	if limit <= 0 {
		return fmt.Sprintf("%s / Unlimited", formatBytes(used)), false, 0
	}
	percent = 100
	if used < limit {
		percent = int((used * 100) / limit)
	}
	return fmt.Sprintf("%s / %s", formatBytes(used), formatBytes(limit)), true, percent
}

func populateActiveHTMLData(data *htmlViewData, p *Profile, title string, now time.Time) error {
	if p.SubscriptionURL != "" {
		cleanURL, err := validateSubscriptionURL(p.SubscriptionURL)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidProfile, err)
		}
		svg, err := RenderQRSVG(cleanURL)
		if err != nil {
			return fmt.Errorf("%w: qr: %w", ErrInvalidProfile, err)
		}
		data.SubscriptionURL = cleanURL
		//nolint:gosec // G203: svg is generated strictly from QR integer module geometry with no embedded user markup.
		data.QRSVG = template.HTML(svg)
		data.DeepLinks = buildClientDeepLinks(cleanURL, title)
	}

	if len(p.Endpoints) > 0 {
		eps, err := normalizeProfileEndpoints(p, now)
		if err != nil {
			return err
		}
		labels := make([]string, len(eps))
		for i, ep := range eps {
			labels[i] = ep.label
		}
		data.EndpointLabels = labels
		data.HasXHTTP = HasXHTTPEndpoints(p)
	}
	return nil
}

func inactiveStatusNotice(status UserStatus) string {
	switch status {
	case StatusExpired:
		return "This subscription has expired. Proxy access is unavailable."
	case StatusLimited:
		return "This subscription has reached its traffic limit. Proxy access is unavailable."
	default:
		return "This subscription is disabled. Proxy access is unavailable."
	}
}

func validateSubscriptionURL(raw string) (string, error) {
	if raw == "" {
		return "", errors.New("empty subscription url")
	}
	if err := validateNoControl(raw, "subscription_url"); err != nil {
		return "", err
	}
	if strings.ContainsAny(raw, " \t\"'<>\\`") {
		return "", errors.New("subscription url contains forbidden characters")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("invalid subscription url")
	}
	if u.User != nil {
		return "", errors.New("subscription url must not contain userinfo")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("subscription url must use http or https scheme")
	}
	if u.Host == "" {
		return "", errors.New("subscription url missing host")
	}
	return u.String(), nil
}

func buildClientDeepLinks(subURL, title string) []htmlDeepLink {
	encodedURL := url.QueryEscape(subURL)
	b64URL := base64.StdEncoding.EncodeToString([]byte(subURL))
	remark := url.QueryEscape(title)

	//nolint:gosec // G203: subURL is strictly validated by validateSubscriptionURL (http/https, no quotes/HTML/control chars); custom app schemes require template.URL to avoid ZgotmplZ.
	return []htmlDeepLink{
		{Name: "Happ", URL: template.URL("happ://add/" + subURL)},
		{Name: "v2rayNG", URL: template.URL("v2rayng://install-sub?url=" + encodedURL)},
		{Name: "Hiddify", URL: template.URL("hiddify://import/" + subURL)},
		{Name: "Streisand", URL: template.URL("streisand://import/" + subURL)},
		{Name: "Shadowrocket", URL: template.URL("shadowrocket://add/sub://" + b64URL + "?remark=" + remark)},
	}
}

func formatBytes(b int64) string {
	const (
		kib = 1024
		mib = 1024 * kib
		gib = 1024 * mib
		tib = 1024 * gib
	)
	switch {
	case b >= tib:
		return fmt.Sprintf("%.2f TiB", float64(b)/float64(tib))
	case b >= gib:
		return fmt.Sprintf("%.2f GiB", float64(b)/float64(gib))
	case b >= mib:
		return fmt.Sprintf("%.2f MiB", float64(b)/float64(mib))
	case b >= kib:
		return fmt.Sprintf("%.2f KiB", float64(b)/float64(kib))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
