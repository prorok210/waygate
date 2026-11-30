package sub

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const htmlPageCSS = `:root{color-scheme:light dark;--bg:#f3f5f9;--bg-accent:#e8eefc;--card:#ffffff;--surface:#f8fafc;--text:#0f172a;--muted:#475569;--border:#e2e8f0;--accent:#2563eb;--accent-hover:#1d4ed8;--accent-text:#ffffff;--ok-bg:#dcfce7;--ok-fg:#166534;--warn-bg:#fef3c7;--warn-fg:#92400e;--err-bg:#fee2e2;--err-fg:#991b1b;--banner-bg:#eff6ff;--banner-fg:#1e3a8a;--banner-border:#bfdbfe}
:root[data-theme="dark"]{color-scheme:dark;--bg:#0b1120;--bg-accent:#111c36;--card:#111827;--surface:#1e293b;--text:#f8fafc;--muted:#94a3b8;--border:#293548;--accent:#3b82f6;--accent-hover:#60a5fa;--accent-text:#ffffff;--ok-bg:#052e16;--ok-fg:#86efac;--warn-bg:#451a03;--warn-fg:#fcd34d;--err-bg:#450a0a;--err-fg:#fca5a5;--banner-bg:#172554;--banner-fg:#bfdbfe;--banner-border:#1d4ed8}
@media (prefers-color-scheme:dark){:root[data-theme="system"],:root:not([data-theme]){color-scheme:dark;--bg:#0b1120;--bg-accent:#111c36;--card:#111827;--surface:#1e293b;--text:#f8fafc;--muted:#94a3b8;--border:#293548;--accent:#3b82f6;--accent-hover:#60a5fa;--accent-text:#ffffff;--ok-bg:#052e16;--ok-fg:#86efac;--warn-bg:#451a03;--warn-fg:#fcd34d;--err-bg:#450a0a;--err-fg:#fca5a5;--banner-bg:#172554;--banner-fg:#bfdbfe;--banner-border:#1d4ed8}}
*{box-sizing:border-box}
body{margin:0;padding:24px 16px 40px;font-family:system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;background:radial-gradient(circle at top,var(--bg-accent) 0%,var(--bg) 55%);color:var(--text);line-height:1.5;min-height:100vh}
.wrap{max-width:800px;margin:0 auto;display:grid;gap:16px}
.topbar{display:flex;justify-content:space-between;align-items:flex-start;gap:12px;flex-wrap:wrap}
.brand{display:grid;gap:4px}
.brand-row{display:flex;align-items:center;gap:10px;flex-wrap:wrap}
.controls{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.card{background:var(--card);border:1px solid var(--border);border-radius:16px;padding:20px;box-shadow:0 6px 24px rgba(15,23,42,0.06)}
h1{margin:0;font-size:1.45rem;letter-spacing:-0.01em}
h2{margin:0 0 12px;font-size:1.02rem}
.muted{color:var(--muted);font-size:0.9rem}
.meta-row{display:flex;flex-wrap:wrap;gap:8px;margin-top:8px}
.pill{display:inline-flex;align-items:center;gap:6px;padding:4px 10px;border-radius:999px;background:var(--surface);border:1px solid var(--border);font-size:0.82rem;color:var(--muted)}
.pill strong{color:var(--text);font-weight:600}
.badge{display:inline-flex;align-items:center;padding:5px 11px;border-radius:999px;font-size:0.78rem;font-weight:700;text-transform:uppercase;letter-spacing:0.04em}
.badge-active{background:var(--ok-bg);color:var(--ok-fg)}
.badge-disabled,.badge-expired{background:var(--err-bg);color:var(--err-fg)}
.badge-limited{background:var(--warn-bg);color:var(--warn-fg)}
.banner{background:var(--banner-bg);color:var(--banner-fg);border-color:var(--banner-border);padding:14px 18px;font-size:0.93rem;font-weight:500}
.stats{display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:12px;margin-top:16px}
.stat{padding:14px;border:1px solid var(--border);border-radius:12px;background:var(--surface)}
.stat-label{font-size:0.8rem;color:var(--muted);margin-bottom:4px}
.stat-val{font-weight:600;font-size:0.98rem}
progress{width:100%;height:10px;margin-top:10px;accent-color:var(--accent)}
.notice{padding:16px 18px;border-radius:12px;background:var(--err-bg);color:var(--err-fg);font-weight:500}
.notice-limited{background:var(--warn-bg);color:var(--warn-fg)}
.sub-grid{display:grid;grid-template-columns:auto 1fr;gap:18px;align-items:center}
@media (max-width:640px){.sub-grid{grid-template-columns:1fr}}
.qr-box{display:flex;justify-content:center;padding:12px;background:#ffffff;border-radius:12px;border:1px solid var(--border);width:fit-content;margin:0 auto}
.qr-box svg{display:block;width:190px;height:190px;max-width:100%;height:auto}
.sub-actions{display:grid;gap:12px;min-width:0}
.copy-row{display:flex;gap:8px;flex-wrap:wrap}
.url-input{flex:1 1 220px;min-width:0;padding:10px 12px;border:1px solid var(--border);border-radius:10px;background:var(--surface);color:var(--text);font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:0.84rem}
.btn{display:inline-flex;align-items:center;justify-content:center;gap:6px;padding:9px 14px;border-radius:10px;border:1px solid var(--border);background:var(--surface);color:var(--text);text-decoration:none;font-size:0.88rem;font-weight:500;white-space:nowrap;cursor:pointer;transition:border-color 0.15s ease,background 0.15s ease}
.btn:hover{border-color:var(--accent)}
.btn-sm{padding:6px 10px;font-size:0.8rem;border-radius:8px}
.btn-primary{background:var(--accent);border-color:var(--accent);color:var(--accent-text)}
.btn-primary:hover{background:var(--accent-hover);border-color:var(--accent-hover)}
.btn-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:8px}
.os-tabs{display:flex;gap:6px;flex-wrap:wrap;margin-bottom:14px}
.os-tab{padding:7px 13px;border-radius:999px;border:1px solid var(--border);background:var(--surface);color:var(--muted);font-size:0.85rem;font-weight:600;cursor:pointer}
.os-tab.is-active{background:var(--accent);border-color:var(--accent);color:var(--accent-text)}
.os-panel[hidden]{display:none}
.steps{margin:12px 0 0;padding-left:20px;display:grid;gap:6px;font-size:0.9rem;color:var(--muted)}
.compat-note{margin:12px 0 0;font-size:0.85rem;color:var(--muted)}
.support-row{margin-top:14px;display:flex;justify-content:flex-end}
.ep-list{display:grid;gap:10px}
.ep-item{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;padding:12px 14px;border:1px solid var(--border);border-radius:12px;background:var(--surface)}
.ep-name{font-weight:600;font-size:0.94rem}
.ep-badges{display:flex;flex-wrap:wrap;gap:6px}
.ep-badge{display:inline-flex;align-items:center;padding:3px 9px;border-radius:999px;font-size:0.75rem;font-weight:600;border:1px solid var(--border);background:var(--card);color:var(--text)}
.ep-badge-relay{background:var(--banner-bg);color:var(--banner-fg);border-color:var(--banner-border)}
.qr-formats{margin-top:14px;border-top:1px solid var(--border);padding-top:12px}
.qr-formats summary{cursor:pointer;font-size:0.88rem;font-weight:600;color:var(--accent)}
.qr-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:12px;margin-top:12px}
.qr-card{display:grid;justify-items:center;gap:8px;padding:12px;border:1px solid var(--border);border-radius:12px;background:var(--surface)}
.qr-card svg{display:block;width:132px;height:132px;background:#ffffff;padding:8px;border-radius:8px}
.qr-card-label{font-size:0.82rem;font-weight:600;color:var(--text)}
`

const htmlPageJS = `(function(){var root=document.documentElement;var themeBtn=document.getElementById("theme-toggle-btn");var langBtn=document.getElementById("lang-toggle-btn");var copyBtn=document.getElementById("copy-sub-btn");var subInp=document.getElementById("sub-url-input");function safeGet(k){try{return localStorage.getItem(k);}catch(e){return null;}}function safeSet(k,v){try{localStorage.setItem(k,v);}catch(e){}}function currentTheme(){var t=root.getAttribute("data-theme")||"system";if(t==="dark"||t==="light"){return t;}if(window.matchMedia&&window.matchMedia("(prefers-color-scheme:dark)").matches){return "dark";}return "light";}function applyTheme(t){root.setAttribute("data-theme",t);if(!themeBtn){return;}var eff=currentTheme();var lang=root.getAttribute("lang")||"en";if(eff==="dark"){themeBtn.textContent=lang==="ru"?"Светлая тема":"Light theme";}else{themeBtn.textContent=lang==="ru"?"Тёмная тема":"Dark theme";}}function applyLang(lang){if(lang!=="ru"&&lang!=="en"){lang="en";}root.setAttribute("lang",lang);var nodes=document.querySelectorAll("[data-en][data-ru]");for(var i=0;i<nodes.length;i++){nodes[i].textContent=nodes[i].getAttribute("data-"+lang);}if(langBtn){langBtn.textContent=lang==="ru"?"EN / RU":"EN / RU";}applyTheme(root.getAttribute("data-theme")||"system");}var savedTheme=safeGet("wg_sub_theme");if(savedTheme==="dark"||savedTheme==="light"||savedTheme==="system"){applyTheme(savedTheme);}else{applyTheme(root.getAttribute("data-theme")||"system");}var savedLang=safeGet("wg_sub_lang");if(savedLang==="en"||savedLang==="ru"){applyLang(savedLang);}if(themeBtn){themeBtn.addEventListener("click",function(){var next=currentTheme()==="dark"?"light":"dark";safeSet("wg_sub_theme",next);applyTheme(next);});}if(langBtn){langBtn.addEventListener("click",function(){var cur=root.getAttribute("lang")==="ru"?"ru":"en";var next=cur==="ru"?"en":"ru";safeSet("wg_sub_lang",next);applyLang(next);});}if(copyBtn&&subInp){copyBtn.addEventListener("click",function(){var text=subInp.value;function mark(){var lang=root.getAttribute("lang")==="ru"?"ru":"en";copyBtn.textContent=lang==="ru"?"Скопировано":"Copied";setTimeout(function(){var cur=root.getAttribute("lang")==="ru"?"ru":"en";copyBtn.textContent=cur==="ru"?"Копировать":"Copy URL";},1800);}if(navigator.clipboard&&navigator.clipboard.writeText){navigator.clipboard.writeText(text).then(mark,fallback);}else{fallback();}function fallback(){subInp.focus();subInp.select();try{document.execCommand("copy");mark();}catch(e){}}});}var tabs=document.querySelectorAll(".os-tab");var panels=document.querySelectorAll(".os-panel");if(tabs.length&&panels.length){function selectOS(os){for(var i=0;i<tabs.length;i++){var active=tabs[i].getAttribute("data-os")===os;tabs[i].classList.toggle("is-active",active);tabs[i].setAttribute("aria-selected",active?"true":"false");}for(var j=0;j<panels.length;j++){panels[j].hidden=panels[j].getAttribute("data-os-panel")!==os;}}var ua=(navigator.userAgent||"").toLowerCase();var detected="ios";if(ua.indexOf("android")>=0){detected="android";}else if(ua.indexOf("iphone")>=0||ua.indexOf("ipad")>=0||ua.indexOf("ipod")>=0){detected="ios";}else if(ua.indexOf("mac")>=0){detected="macos";}else if(ua.indexOf("win")>=0){detected="windows";}else if(ua.indexOf("linux")>=0){detected="linux";}selectOS(detected);for(var k=0;k<tabs.length;k++){tabs[k].addEventListener("click",function(){selectOS(this.getAttribute("data-os"));});}}})();`

const htmlPageTemplate = `<!DOCTYPE html>
<html lang="{{.Lang}}" data-theme="{{.Theme}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="referrer" content="no-referrer">
<title>{{.Title}}</title>
<style>{{.CSS}}</style>
</head>
<body>
<main class="wrap">
  {{- if .Announcement}}
  <section class="card banner" role="note">{{.Announcement}}</section>
  {{- end}}

  <section class="card">
    <div class="topbar">
      <div class="brand">
        <div class="brand-row">
          <h1>{{.Title}}</h1>
          <span data-en="{{.Status}}" data-ru="{{.StatusRU}}" class="badge badge-{{.Status}}">{{.StatusLabel}}</span>
        </div>
        {{- if .Subtitle}}
        <div class="muted">{{.Subtitle}}</div>
        {{- end}}
        {{- if or .OwnerDisplayName .Username .SubscriptionName}}
        <div class="meta-row">
          {{- if or .OwnerDisplayName .Username}}
          <span class="pill"><span data-en="Account:" data-ru="Аккаунт:">{{if eq .Lang "ru"}}Аккаунт:{{else}}Account:{{end}}</span> <strong>{{- if and .OwnerDisplayName .Username (ne .OwnerDisplayName .Username)}}{{.OwnerDisplayName}} (@{{.Username}}){{- else if .OwnerDisplayName}}{{.OwnerDisplayName}}{{- else}}{{.Username}}{{- end}}</strong></span>
          {{- end}}
          {{- if .SubscriptionName}}
          <span class="pill"><span data-en="Device:" data-ru="Устройство:">{{if eq .Lang "ru"}}Устройство:{{else}}Device:{{end}}</span> <strong>{{.SubscriptionName}}</strong></span>
          {{- end}}
        </div>
        {{- end}}
      </div>
      <div class="controls">
        <button id="theme-toggle-btn" class="btn btn-sm" type="button" data-en="{{.ThemeToggleEN}}" data-ru="{{.ThemeToggleRU}}">{{.ThemeToggleLabel}}</button>
        <button id="lang-toggle-btn" class="btn btn-sm" type="button" aria-label="Switch language">EN / RU</button>
      </div>
    </div>

    <div class="stats">
      <div class="stat">
        <div class="stat-label" data-en="Traffic" data-ru="Трафик">{{if eq .Lang "ru"}}Трафик{{else}}Traffic{{end}}</div>
        <div class="stat-val" data-en="{{.TrafficSummaryEN}}" data-ru="{{.TrafficSummaryRU}}">{{.TrafficSummary}}</div>
        {{- if .HasTrafficLimit}}
        <progress value="{{.TrafficPercent}}" max="100"></progress>
        {{- end}}
      </div>
      <div class="stat">
        <div class="stat-label" data-en="Expires" data-ru="Действует до">{{if eq .Lang "ru"}}Действует до{{else}}Expires{{end}}</div>
        <div class="stat-val" data-en="{{.ExpirySummaryEN}}" data-ru="{{.ExpirySummaryRU}}">{{.ExpirySummary}}</div>
      </div>
    </div>
    {{- if .SupportURL}}
    <div class="support-row">
      <a class="btn" href="{{.SupportURL}}" rel="noopener noreferrer" data-en="Support" data-ru="Поддержка">{{if eq .Lang "ru"}}Поддержка{{else}}Support{{end}}</a>
    </div>
    {{- end}}
  </section>

  {{- if .IsActive}}
  {{- if .SubscriptionURL}}
  <section class="card">
    <h2 data-en="Subscription Link" data-ru="Ссылка подписки">{{if eq .Lang "ru"}}Ссылка подписки{{else}}Subscription Link{{end}}</h2>
    <div class="sub-grid">
      {{- if .QRSVG}}
      <div class="qr-box">{{.QRSVG}}</div>
      {{- end}}
      <div class="sub-actions">
        <div class="copy-row">
          <input id="sub-url-input" class="url-input" type="text" readonly value="{{.SubscriptionURL}}" aria-label="Subscription URL">
          <button id="copy-sub-btn" class="btn btn-primary" type="button" data-en="Copy URL" data-ru="Копировать">{{if eq .Lang "ru"}}Копировать{{else}}Copy URL{{end}}</button>
        </div>
        {{- if .DeepLinks}}
        <div>
          <div class="stat-label" data-en="Open in App" data-ru="Открыть в приложении">{{if eq .Lang "ru"}}Открыть в приложении{{else}}Open in App{{end}}</div>
          <div class="btn-grid">
            {{- range .DeepLinks}}
            <a class="btn" href="{{.URL}}">{{.Name}}</a>
            {{- end}}
          </div>
        </div>
        {{- end}}
      </div>
    </div>
  </section>
  {{- end}}

  <section class="card">
    <h2 data-en="Quick Setup" data-ru="Быстрая настройка">{{if eq .Lang "ru"}}Быстрая настройка{{else}}Quick Setup{{end}}</h2>
    <div class="os-tabs" role="tablist">
      {{- range $idx, $tab := .OSTabs}}
      <button class="os-tab{{if eq $idx 0}} is-active{{end}}" type="button" role="tab" data-os="{{$tab.ID}}" aria-selected="{{if eq $idx 0}}true{{else}}false{{end}}">{{$tab.Label}}</button>
      {{- end}}
    </div>
    {{- range $idx, $tab := .OSTabs}}
    <div class="os-panel" role="tabpanel" data-os-panel="{{$tab.ID}}"{{if ne $idx 0}} hidden{{end}}>
      {{- if $tab.Apps}}
      <div class="btn-grid">
        {{- range $tab.Apps}}
        {{- if .URL}}
        <a class="btn" href="{{.URL}}">{{.Name}}</a>
        {{- else}}
        <span class="btn">{{.Name}}</span>
        {{- end}}
        {{- end}}
      </div>
      {{- else}}
      <p class="muted" data-en="No client apps enabled for this platform. Copy the subscription link above." data-ru="Для этой платформы не выбрано приложение. Скопируйте ссылку подписки выше.">{{if eq $.Lang "ru"}}Для этой платформы не выбрано приложение. Скопируйте ссылку подписки выше.{{else}}No client apps enabled for this platform. Copy the subscription link above.{{end}}</p>
      {{- end}}
      <ol class="steps">
        <li data-en="{{$tab.Step1EN}}" data-ru="{{$tab.Step1RU}}">{{$tab.Step1}}</li>
        <li data-en="{{$tab.Step2EN}}" data-ru="{{$tab.Step2RU}}">{{$tab.Step2}}</li>
        <li data-en="{{$tab.Step3EN}}" data-ru="{{$tab.Step3RU}}">{{$tab.Step3}}</li>
      </ol>
    </div>
    {{- end}}
  </section>

  <section class="card">
    <h2 data-en="Download Formats" data-ru="Форматы конфигурации">{{if eq .Lang "ru"}}Форматы конфигурации{{else}}Download Formats{{end}}</h2>
    <div class="btn-grid">
      <a class="btn" href="{{.Formats.VLESS}}">VLESS (Base64)</a>
      <a class="btn" href="{{.Formats.Xray}}" download="waygate-xray.json">Xray-core (JSON)</a>
      <a class="btn" href="{{.Formats.SingBox}}" download="waygate-singbox.json">sing-box (JSON)</a>
      <a class="btn" href="{{.Formats.Clash}}" download="waygate-clash.yaml">Clash / Mihomo (YAML)</a>
      <a class="btn" href="{{.Formats.JSON}}">JSON (Metadata)</a>
    </div>
    {{- if .FormatQRs}}
    <details class="qr-formats">
      <summary data-en="Format QR Codes" data-ru="QR-коды форматов">{{if eq .Lang "ru"}}QR-коды форматов{{else}}Format QR Codes{{end}}</summary>
      <div class="qr-grid">
        {{- range .FormatQRs}}
        <div class="qr-card" data-qr-format="{{.ID}}">
          {{.QRSVG}}
          <span class="qr-card-label">{{.Label}}</span>
        </div>
        {{- end}}
      </div>
    </details>
    {{- end}}
    {{- if .HasXHTTP}}
    <p class="compat-note" data-en="Note: XHTTP profiles work best with Happ, v2rayNG, Hiddify, Streisand, and Mihomo/Clash. Upstream sing-box does not natively support Xray XHTTP." data-ru="Примечание: профили XHTTP лучше всего работают в Happ, v2rayNG, Hiddify, Streisand и Mihomo/Clash. Оригинальный sing-box не поддерживает Xray XHTTP.">{{if eq .Lang "ru"}}Примечание: профили XHTTP лучше всего работают в Happ, v2rayNG, Hiddify, Streisand и Mihomo/Clash. Оригинальный sing-box не поддерживает Xray XHTTP.{{else}}Note: XHTTP profiles work best with Happ, v2rayNG, Hiddify, Streisand, and Mihomo/Clash. Upstream sing-box does not natively support Xray XHTTP.{{end}}</p>
    {{- end}}
  </section>

  {{- if .EndpointSummaries}}
  <section class="card">
    <h2 data-en="Routes" data-ru="Маршруты">{{if eq .Lang "ru"}}Маршруты{{else}}Routes{{end}}</h2>
    <div class="ep-list">
      {{- range .EndpointSummaries}}
      <div class="ep-item">
        <span class="ep-name">{{.Label}}</span>
        <div class="ep-badges">
          <span class="ep-badge">{{.Protocol}}</span>
          <span class="ep-badge">{{.Transport}}</span>
          <span class="ep-badge">{{.Security}}</span>
          {{- if .Family}}
          <span class="ep-badge">{{.Family}}</span>
          {{- end}}
          {{- if .IsL4Relayed}}
          <span class="ep-badge ep-badge-relay">L4 Relay: {{.EntryCoreType}}{{if .SourceCoreType}} -> {{.SourceCoreType}}{{end}}</span>
          {{- else if .EntryCoreType}}
          <span class="ep-badge">{{.EntryCoreType}}</span>
          {{- end}}
        </div>
      </div>
      {{- end}}
    </div>
  </section>
  {{- end}}
  {{- else}}
  <section class="card">
    <div class="notice{{if eq .Status "limited"}} notice-limited{{end}}" role="status" data-en="{{.InactiveNoticeEN}}" data-ru="{{.InactiveNoticeRU}}">{{.InactiveNotice}}</div>
  </section>
  {{- end}}
</main>
<script>{{.JS}}</script>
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
// matching the inline styles and script emitted by the default HTML page.
func HTMLContentSecurityPolicy() string {
	return htmlPageCSP
}

type htmlOSTab struct {
	ID      string
	Label   string
	Apps    []HTMLDeepLink
	Step1   string
	Step1EN string
	Step1RU string
	Step2   string
	Step2EN string
	Step2RU string
	Step3   string
	Step3EN string
	Step3RU string
}

type defaultHTMLViewData struct {
	HTMLTemplateData
	StatusLabel      string
	StatusRU         string
	ThemeToggleLabel string
	ThemeToggleEN    string
	ThemeToggleRU    string
	TrafficSummaryEN string
	TrafficSummaryRU string
	ExpirySummaryEN  string
	ExpirySummaryRU  string
	InactiveNoticeEN string
	InactiveNoticeRU string
	OSTabs           []htmlOSTab
	CSS              template.CSS
	JS               template.JS
}

// RenderHTML renders a self-contained responsive HTML subscription page evaluated at time.Now().
func RenderHTML(p *Profile) (string, error) {
	return RenderHTMLAt(p, time.Now())
}

// RenderHTMLAt renders a self-contained responsive HTML subscription page evaluated at time now.
// When the profile is inactive (disabled, expired, limited), no proxy URIs, endpoints,
// format download links, or client deep-links are rendered.
func RenderHTMLAt(p *Profile, now time.Time) (string, error) {
	htmlOut, _, err := RenderHTMLWithCSP(p, now, "")
	return htmlOut, err
}

// RenderHTMLForRequest renders the subscription HTML page with language negotiated
// from Accept-Language (falling back to PageConfig.DefaultLang -> "en").
func RenderHTMLForRequest(p *Profile, now time.Time, acceptLanguage string) (string, error) {
	htmlOut, _, err := RenderHTMLWithCSP(p, now, acceptLanguage)
	return htmlOut, err
}

// RenderHTMLWithCSP renders the subscription HTML page (default or custom template)
// along with the matching strict Content-Security-Policy header value.
func RenderHTMLWithCSP(p *Profile, now time.Time, acceptLanguage string) (string, string, error) {
	if p == nil {
		return "", "", ErrInvalidProfile
	}
	pageCfg, err := effectivePageConfig(p)
	if err != nil {
		return "", "", fmt.Errorf("%w: %w", ErrInvalidProfile, err)
	}

	lang := resolvePageLang(acceptLanguage, pageCfg.DefaultLang)
	data, err := buildHTMLTemplateData(p, pageCfg, lang, now)
	if err != nil {
		return "", "", err
	}

	if pageCfg.CustomTemplateEnabled {
		return renderCustomHTML(pageCfg.CustomTemplateHTML, data)
	}

	view := buildDefaultHTMLViewData(data, pageCfg, p.ExpireAt)
	var buf bytes.Buffer
	if err := htmlTemplate.Execute(&buf, view); err != nil {
		return "", "", err
	}
	return buf.String(), htmlPageCSP, nil
}

func buildHTMLTemplateData(p *Profile, pageCfg PageConfig, lang string, now time.Time) (HTMLTemplateData, error) {
	status := EffectiveStatus(p, now)
	isActive := status == StatusActive
	title := effectivePageTitle(p, pageCfg)
	trafficSummary, hasLimit, trafficPct := summarizeTrafficForLang(p.TrafficUsedBytes, p.TrafficLimitBytes, lang)

	//nolint:gosec // G203: SupportURL is strictly validated by validateSupportURL (http/https/tg only, no quotes/HTML/control chars).
	data := HTMLTemplateData{
		Title:             title,
		Subtitle:          pageCfg.Subtitle,
		SupportURL:        template.URL(pageCfg.SupportURL),
		Announcement:      pageCfg.Announcement,
		Username:          p.Username,
		OwnerDisplayName:  p.OwnerDisplayName,
		SubscriptionName:  p.SubscriptionName,
		Status:            string(status),
		IsActive:          isActive,
		TrafficUsedBytes:  nonNegativeInt64(p.TrafficUsedBytes),
		TrafficLimitBytes: nonNegativeInt64(p.TrafficLimitBytes),
		TrafficSummary:    trafficSummary,
		HasTrafficLimit:   hasLimit,
		TrafficPercent:    trafficPct,
		ExpirySummary:     formatExpirySummary(p.ExpireAt, lang),
		Lang:              lang,
		Theme:             pageCfg.DefaultTheme,
	}

	if !isActive {
		data.InactiveNotice = inactiveStatusNotice(status, lang)
		return data, nil
	}

	if err := populateActiveHTMLData(&data, p, title, pageCfg.EnabledApps, now); err != nil {
		return HTMLTemplateData{}, err
	}
	return data, nil
}

func buildDefaultHTMLViewData(data HTMLTemplateData, pageCfg PageConfig, expireAt *time.Time) defaultHTMLViewData {
	trafficEN, _, _ := summarizeTrafficForLang(data.TrafficUsedBytes, data.TrafficLimitBytes, LangEN)
	trafficRU, _, _ := summarizeTrafficForLang(data.TrafficUsedBytes, data.TrafficLimitBytes, LangRU)
	expiryEN := formatExpirySummary(expireAt, LangEN)
	expiryRU := formatExpirySummary(expireAt, LangRU)
	themeEN, themeRU := themeToggleLabels(pageCfg.DefaultTheme)
	themeLabel := themeEN
	if data.Lang == LangRU {
		themeLabel = themeRU
	}
	statusRU := statusLabelRU(UserStatus(data.Status))
	statusLabel := data.Status
	if data.Lang == LangRU {
		statusLabel = statusRU
	}

	var osTabs []htmlOSTab
	if data.IsActive {
		osTabs = buildOSTabs(data.DeepLinks, pageCfg.EnabledApps, data.Lang)
	}

	return defaultHTMLViewData{
		HTMLTemplateData: data,
		StatusLabel:      statusLabel,
		StatusRU:         statusRU,
		ThemeToggleLabel: themeLabel,
		ThemeToggleEN:    themeEN,
		ThemeToggleRU:    themeRU,
		TrafficSummaryEN: trafficEN,
		TrafficSummaryRU: trafficRU,
		ExpirySummaryEN:  expiryEN,
		ExpirySummaryRU:  expiryRU,
		InactiveNoticeEN: inactiveStatusNotice(UserStatus(data.Status), LangEN),
		InactiveNoticeRU: inactiveStatusNotice(UserStatus(data.Status), LangRU),
		OSTabs:           osTabs,
		//nolint:gosec // G203: compile-time constant CSS verified by CSP SHA-256 hash.
		CSS: template.CSS(htmlPageCSS),
		//nolint:gosec // G203: compile-time constant JS verified by CSP SHA-256 hash.
		JS: template.JS(htmlPageJS),
	}
}

func defaultHTMLFormatLinks() HTMLFormatLinks {
	return HTMLFormatLinks{
		VLESS:   "?format=vless",
		SingBox: "?format=singbox",
		Clash:   "?format=clash",
		HTML:    "?format=html",
		JSON:    "?format=json",
		Xray:    "?format=xray",
	}
}

func populateActiveHTMLData(data *HTMLTemplateData, p *Profile, title string, enabledApps []string, now time.Time) error {
	data.Formats = defaultHTMLFormatLinks()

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
		data.DeepLinks = buildClientDeepLinks(cleanURL, title, enabledApps)
		data.FormatQRs = buildFormatQRs(cleanURL)
	}

	if len(p.Endpoints) > 0 {
		eps, err := normalizeProfileEndpoints(p, now)
		if err != nil {
			return err
		}
		labels := make([]string, len(eps))
		summaries := make([]HTMLEndpointSummary, len(eps))
		for i, ep := range eps {
			labels[i] = ep.label
			summaries[i] = buildHTMLEndpointSummary(ep)
		}
		data.EndpointLabels = labels
		data.EndpointSummaries = summaries
		data.HasXHTTP = HasXHTTPEndpoints(p)
	}
	return nil
}

func buildFormatQRs(cleanURL string) []HTMLFormatQR {
	specs := []struct {
		id    string
		label string
		query string
	}{
		{id: "vless", label: "VLESS", query: "?format=vless"},
		{id: "xray", label: "Xray-core JSON", query: "?format=xray"},
		{id: "clash", label: "Clash / Mihomo", query: "?format=clash"},
		{id: "singbox", label: "sing-box", query: "?format=singbox"},
	}
	out := make([]HTMLFormatQR, 0, len(specs))
	for _, s := range specs {
		target := cleanURL + s.query
		svg, err := RenderQRSVG(target)
		if err != nil {
			continue
		}
		out = append(out, HTMLFormatQR{
			ID:    s.id,
			Label: s.label,
			URL:   target,
			//nolint:gosec // G203: svg is generated strictly from QR integer module geometry with no embedded user markup.
			QRSVG: template.HTML(svg),
		})
	}
	return out
}

func buildHTMLEndpointSummary(ep normalizedEndpoint) HTMLEndpointSummary {
	fam := ""
	switch ep.family {
	case "ipv4":
		fam = "IPv4"
	case "ipv6":
		fam = "IPv6"
	}
	return HTMLEndpointSummary{
		Label:          ep.label,
		Family:         fam,
		Protocol:       strings.ToUpper(ep.protocol),
		Transport:      formatTransportBadge(ep.transport),
		Security:       strings.ToUpper(ep.security),
		SourceCoreType: ep.sourceCoreType,
		EntryCoreType:  ep.entryCoreType,
		IsL4Relayed:    ep.isL4Relayed(),
	}
}

func formatTransportBadge(tr string) string {
	switch tr {
	case TransportGRPC:
		return "gRPC"
	case TransportHTTPUpgrade:
		return "HTTPUpgrade"
	default:
		return strings.ToUpper(tr)
	}
}

func resolvePageLang(acceptLanguage, fallbackLang string) string {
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
	if bestLang != "" {
		return bestLang
	}
	if fallbackLang == LangRU {
		return LangRU
	}
	return LangEN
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

func nonNegativeInt64(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

func summarizeTrafficForLang(used, limit int64, lang string) (summary string, hasLimit bool, percent int) {
	if used < 0 {
		used = 0
	}
	if limit <= 0 {
		unlimited := "Unlimited"
		if lang == LangRU {
			unlimited = "Безлимит"
		}
		return fmt.Sprintf("%s / %s", formatBytes(used), unlimited), false, 0
	}
	percent = 100
	if used < limit {
		percent = int((used * 100) / limit)
	}
	return fmt.Sprintf("%s / %s", formatBytes(used), formatBytes(limit)), true, percent
}

func formatExpirySummary(expireAt *time.Time, lang string) string {
	if expireAt == nil || expireAt.IsZero() {
		if lang == LangRU {
			return "Бессрочно"
		}
		return "No expiration"
	}
	return expireAt.UTC().Format("2006-01-02 15:04 UTC")
}

func statusLabelRU(status UserStatus) string {
	switch status {
	case StatusActive:
		return "Активна"
	case StatusExpired:
		return "Истекла"
	case StatusLimited:
		return "Лимит"
	default:
		return "Отключена"
	}
}

func themeToggleLabels(theme string) (string, string) {
	if theme == ThemeDark {
		return "Light theme", "Светлая тема"
	}
	return "Dark theme", "Тёмная тема"
}

func inactiveStatusNotice(status UserStatus, lang string) string {
	if lang == LangRU {
		switch status {
		case StatusExpired:
			return "Срок действия подписки истёк. Доступ к прокси недоступен."
		case StatusLimited:
			return "Подписка достигла лимита трафика. Доступ к прокси недоступен."
		default:
			return "Подписка отключена. Доступ к прокси недоступен."
		}
	}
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

func buildClientDeepLinks(subURL, title string, enabledApps []string) []HTMLDeepLink {
	encodedURL := url.QueryEscape(subURL)
	b64URL := base64.StdEncoding.EncodeToString([]byte(subURL))
	remark := url.QueryEscape(title)

	//nolint:gosec // G203: subURL is strictly validated by validateSubscriptionURL (http/https, no quotes/HTML/control chars); custom app schemes require template.URL to avoid ZgotmplZ.
	catalog := map[string]HTMLDeepLink{
		AppHapp:         {ID: AppHapp, Name: "Happ", URL: template.URL("happ://add/" + subURL)},
		AppV2RayNG:      {ID: AppV2RayNG, Name: "v2rayNG", URL: template.URL("v2rayng://install-sub?url=" + encodedURL)},
		AppHiddify:      {ID: AppHiddify, Name: "Hiddify", URL: template.URL("hiddify://import/" + subURL)},
		AppStreisand:    {ID: AppStreisand, Name: "Streisand", URL: template.URL("streisand://import/" + subURL)},
		AppShadowrocket: {ID: AppShadowrocket, Name: "Shadowrocket", URL: template.URL("shadowrocket://add/sub://" + b64URL + "?remark=" + remark)},
		AppClash:        {ID: AppClash, Name: "Clash / Mihomo", URL: template.URL("clash://install-config?url=" + encodedURL + "&name=" + remark)},
	}

	if len(enabledApps) == 0 {
		enabledApps = defaultEnabledApps
	}
	out := make([]HTMLDeepLink, 0, len(enabledApps))
	for _, appID := range enabledApps {
		if link, ok := catalog[appID]; ok {
			out = append(out, link)
		}
	}
	return out
}

type osTabSpec struct {
	id    string
	label string
	apps  []string
}

var osTabSpecs = []osTabSpec{
	{id: "ios", label: "iOS", apps: []string{AppHapp, AppStreisand, AppShadowrocket, AppHiddify}},
	{id: "android", label: "Android", apps: []string{AppHapp, AppV2RayNG, AppHiddify, AppClash}},
	{id: "macos", label: "macOS", apps: []string{AppHapp, AppHiddify, AppClash}},
	{id: "windows", label: "Windows", apps: []string{AppHiddify, AppClash, AppHapp}},
	{id: "linux", label: "Linux", apps: []string{AppHiddify, AppClash}},
}

func appDisplayName(id string) string {
	switch id {
	case AppHapp:
		return "Happ"
	case AppV2RayNG:
		return "v2rayNG"
	case AppHiddify:
		return "Hiddify"
	case AppStreisand:
		return "Streisand"
	case AppShadowrocket:
		return "Shadowrocket"
	case AppClash:
		return "Clash / Mihomo"
	default:
		return id
	}
}

func buildOSTabs(deepLinks []HTMLDeepLink, enabledApps []string, lang string) []htmlOSTab {
	enabledSet := make(map[string]struct{}, len(enabledApps))
	for _, appID := range enabledApps {
		enabledSet[appID] = struct{}{}
	}
	linkByID := make(map[string]HTMLDeepLink, len(deepLinks))
	for _, link := range deepLinks {
		linkByID[link.ID] = link
	}

	tabs := make([]htmlOSTab, 0, len(osTabSpecs))
	for _, spec := range osTabSpecs {
		apps := make([]HTMLDeepLink, 0, len(spec.apps))
		for _, appID := range spec.apps {
			if _, ok := enabledSet[appID]; !ok {
				continue
			}
			if link, hasLink := linkByID[appID]; hasLink {
				apps = append(apps, link)
			} else {
				apps = append(apps, HTMLDeepLink{ID: appID, Name: appDisplayName(appID)})
			}
		}
		tab := htmlOSTab{
			ID:      spec.id,
			Label:   spec.label,
			Apps:    apps,
			Step1EN: "Install one of the recommended apps for " + spec.label + ".",
			Step1RU: "Установите одно из рекомендуемых приложений для " + spec.label + ".",
			Step2EN: "Tap the app button above to import your subscription, or paste the copied link manually.",
			Step2RU: "Нажмите кнопку приложения выше для импорта подписки или вставьте скопированную ссылку вручную.",
			Step3EN: "Select a node and turn on the connection.",
			Step3RU: "Выберите узел и включите подключение.",
		}
		if lang == LangRU {
			tab.Step1, tab.Step2, tab.Step3 = tab.Step1RU, tab.Step2RU, tab.Step3RU
		} else {
			tab.Step1, tab.Step2, tab.Step3 = tab.Step1EN, tab.Step2EN, tab.Step3EN
		}
		tabs = append(tabs, tab)
	}
	return tabs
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
