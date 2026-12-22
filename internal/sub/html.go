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

const htmlPageCSS = `:root{color-scheme:light dark;--bg:#f4f7f9;--bg-glow:radial-gradient(ellipse 80% 45% at 50% 0%,rgba(15,118,110,0.07),transparent 70%);--card:#ffffff;--surface:#eef3f7;--input:#f8fafc;--text:#0f172a;--muted:#475569;--border:rgba(15,23,42,0.12);--divider:rgba(15,23,42,0.08);--accent:#14b8a6;--accent-signal:#0f766e;--cta-bg:#0f766e;--cta-hover:#0d6962;--accent-text:#ffffff;--accent-tint:rgba(15,118,110,0.10);--focus-ring:#0f766e;--ok-bg:#dcfce7;--ok-fg:#166534;--warn-bg:#fef3c7;--warn-fg:#92400e;--err-bg:#fee2e2;--err-fg:#991b1b;--banner-bg:#f0fdfa;--banner-fg:#115e59;--banner-border:#99f6e4;--shadow-card:0 1px 2px rgba(15,23,42,0.05),0 6px 18px rgba(15,23,42,0.04)}
:root[data-theme="dark"]{color-scheme:dark;--bg:#0b111e;--bg-glow:radial-gradient(ellipse 80% 45% at 50% 0%,rgba(20,184,166,0.12),transparent 70%);--card:#121a2b;--surface:#182338;--input:#0d1525;--text:#f8fafc;--muted:#94a3b8;--border:rgba(148,163,184,0.16);--divider:rgba(148,163,184,0.10);--accent:#14b8a6;--accent-signal:#2dd4bf;--cta-bg:#0f766e;--cta-hover:#0d6962;--accent-text:#ffffff;--accent-tint:rgba(20,184,166,0.14);--focus-ring:#2dd4bf;--ok-bg:#112c2d;--ok-fg:#34d399;--warn-bg:#2c2519;--warn-fg:#fbbf24;--err-bg:#311d27;--err-fg:#f87171;--banner-bg:rgba(20,184,166,0.12);--banner-fg:#ccfbf1;--banner-border:rgba(45,212,191,0.34);--shadow-card:0 1px 2px rgba(2,6,23,0.42),0 6px 20px rgba(2,6,23,0.28)}
@media (prefers-color-scheme:dark){:root[data-theme="system"],:root:not([data-theme]){color-scheme:dark;--bg:#0b111e;--bg-glow:radial-gradient(ellipse 80% 45% at 50% 0%,rgba(20,184,166,0.12),transparent 70%);--card:#121a2b;--surface:#182338;--input:#0d1525;--text:#f8fafc;--muted:#94a3b8;--border:rgba(148,163,184,0.16);--divider:rgba(148,163,184,0.10);--accent:#14b8a6;--accent-signal:#2dd4bf;--cta-bg:#0f766e;--cta-hover:#0d6962;--accent-text:#ffffff;--accent-tint:rgba(20,184,166,0.14);--focus-ring:#2dd4bf;--ok-bg:#112c2d;--ok-fg:#34d399;--warn-bg:#2c2519;--warn-fg:#fbbf24;--err-bg:#311d27;--err-fg:#f87171;--banner-bg:rgba(20,184,166,0.12);--banner-fg:#ccfbf1;--banner-border:rgba(45,212,191,0.34);--shadow-card:0 1px 2px rgba(2,6,23,0.42),0 6px 20px rgba(2,6,23,0.28)}}
*{box-sizing:border-box}
body{margin:0;padding:20px 14px 36px;font-family:system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;background-color:var(--bg);background-image:var(--bg-glow);background-repeat:no-repeat;color:var(--text);line-height:1.5;min-height:100vh}
a:focus-visible,button:focus-visible,input:focus-visible,summary:focus-visible{outline:2px solid var(--focus-ring);outline-offset:2px}
.wrap{width:100%;max-width:780px;margin:0 auto;display:grid;grid-template-columns:minmax(0,1fr);gap:14px}
.topbar{display:flex;justify-content:space-between;align-items:flex-start;gap:12px;flex-wrap:wrap}
.brand{display:grid;gap:4px;min-width:0}
.brand-row{display:flex;align-items:center;gap:10px;flex-wrap:wrap}
.brand-mark{display:inline-grid;place-items:center;width:34px;height:34px;border-radius:10px;background:var(--accent-tint);border:1px solid var(--banner-border);flex-shrink:0}
.brand-mark svg{display:block;width:22px;height:22px}
.controls{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.theme-lbl-to-light{display:none}
.theme-lbl-to-dark{display:inline}
:root[data-theme="dark"] .theme-lbl-to-light{display:inline}
:root[data-theme="dark"] .theme-lbl-to-dark{display:none}
@media (prefers-color-scheme:dark){:root[data-theme="system"] .theme-lbl-to-light,:root:not([data-theme]) .theme-lbl-to-light{display:inline}:root[data-theme="system"] .theme-lbl-to-dark,:root:not([data-theme]) .theme-lbl-to-dark{display:none}}
.lang-opt{color:var(--muted);font-weight:500}
.lang-sep{color:var(--muted);opacity:0.55;margin:0 2px}
:root[lang="en"] .lang-en,:root[lang="ru"] .lang-ru{color:var(--accent-signal);font-weight:700}
.card{min-width:0;max-width:100%;background:var(--card);border:1px solid var(--border);border-radius:14px;padding:18px;box-shadow:var(--shadow-card)}
h1{margin:0;font-size:1.35rem;letter-spacing:-0.02em;line-height:1.25}
h2{margin:0 0 12px;font-size:1rem;letter-spacing:-0.01em}
.muted{color:var(--muted);font-size:0.88rem}
.meta-row{display:flex;flex-wrap:wrap;gap:6px;margin-top:6px}
.pill{display:inline-flex;align-items:center;gap:6px;padding:4px 10px;border-radius:999px;background:var(--surface);border:1px solid var(--border);font-size:0.8rem;color:var(--muted)}
.pill strong{color:var(--text);font-weight:600}
.badge{display:inline-flex;align-items:center;padding:4px 10px;border-radius:999px;font-size:0.75rem;font-weight:700;text-transform:uppercase;letter-spacing:0.04em}
.badge-active{background:var(--ok-bg);color:var(--ok-fg)}
.badge-disabled,.badge-expired{background:var(--err-bg);color:var(--err-fg)}
.badge-limited{background:var(--warn-bg);color:var(--warn-fg)}
.banner{background:var(--banner-bg);color:var(--banner-fg);border-color:var(--banner-border);padding:12px 16px;font-size:0.9rem;font-weight:500}
.stats{display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:12px;margin-top:14px;padding-top:14px;border-top:1px solid var(--divider)}
.stat{padding:2px 0}
.stat-label{font-size:0.78rem;color:var(--muted);margin-bottom:3px}
.stat-val{font-weight:600;font-size:0.96rem;font-variant-numeric:tabular-nums}
progress{appearance:none;-webkit-appearance:none;display:block;width:100%;height:8px;margin-top:8px;border:none;border-radius:999px;background:var(--surface);overflow:hidden}
progress::-webkit-progress-bar{background:var(--surface);border-radius:999px}
progress::-webkit-progress-value{background:linear-gradient(90deg,var(--cta-bg),var(--accent));border-radius:999px;transition:width 0.2s ease}
progress::-moz-progress-bar{background:linear-gradient(90deg,var(--cta-bg),var(--accent));border-radius:999px}
.notice{padding:16px 18px;border-radius:10px;background:var(--err-bg);color:var(--err-fg);font-weight:500}
.notice-limited{background:var(--warn-bg);color:var(--warn-fg)}
.sub-grid{display:grid;grid-template-columns:1fr auto;gap:16px;align-items:center}
@media (max-width:640px){.sub-grid{grid-template-columns:1fr}}
.qr-collapse{display:grid;justify-items:center}
@media (max-width:640px){.qr-collapse:not(.is-open){display:none}}
.qr-box{display:flex;justify-content:center;padding:10px;background:#ffffff;border-radius:12px;border:1px solid var(--border);width:fit-content;margin:0 auto}
.qr-box svg{display:block;width:164px;max-width:100%;height:auto}
.sub-actions{display:grid;gap:10px;min-width:0}
.copy-row{display:flex;gap:8px;flex-wrap:wrap}
.url-input{flex:1 1 220px;min-width:0;min-height:44px;padding:10px 12px;border:1px solid var(--border);border-radius:10px;background:var(--input);color:var(--text);font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:1rem}
.btn{display:inline-flex;align-items:center;justify-content:center;gap:6px;min-height:44px;padding:10px 16px;border-radius:10px;border:1px solid var(--border);background:var(--surface);color:var(--text);text-decoration:none;font-size:0.9rem;font-weight:600;white-space:nowrap;cursor:pointer;transition:border-color 0.15s ease,background-color 0.15s ease,transform 0.12s ease}
.btn:hover{border-color:var(--focus-ring)}
.btn:active:not(:disabled){transform:scale(0.98)}
.btn-sm{min-height:44px;padding:8px 12px;font-size:0.82rem;border-radius:9px}
.btn-primary{background:linear-gradient(180deg,var(--cta-bg),var(--cta-hover));border-color:var(--cta-bg);color:var(--accent-text)}
.btn-primary:hover{background:var(--cta-hover);border-color:var(--accent)}
.btn-cta{width:100%;font-size:0.96rem}
.btn.qr-toggle-btn{display:none}
@media (max-width:640px){.copy-row .btn{width:100%}.btn.qr-toggle-btn{display:inline-flex;width:100%}}
.app-static{display:inline-flex;align-items:center;justify-content:center;gap:6px;min-height:44px;padding:10px 14px;border-radius:10px;border:1px dashed var(--border);background:transparent;color:var(--muted);font-size:0.88rem;font-weight:500;white-space:nowrap;cursor:default}
.apps-stack{display:grid;gap:10px;min-width:0}
.btn-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(165px,1fr));gap:8px;min-width:0}
.os-tabs{display:flex;gap:6px;flex-wrap:nowrap;max-width:100%;overflow-x:auto;scrollbar-width:none;-webkit-overflow-scrolling:touch;margin-bottom:14px;padding-bottom:2px}
.os-tabs::-webkit-scrollbar{display:none}
.os-tab{flex:0 0 auto;min-height:44px;padding:8px 14px;border-radius:10px;border:1px solid var(--border);background:var(--surface);color:var(--muted);font-size:0.85rem;font-weight:600;white-space:nowrap;cursor:pointer;transition:border-color 0.15s ease,color 0.15s ease,background-color 0.15s ease}
.os-tab:hover{border-color:var(--focus-ring);color:var(--text)}
.os-tab.is-active{background:var(--cta-bg);border-color:var(--accent);color:var(--accent-text)}
.os-panel{min-width:0}
.os-panel[hidden]{display:none}
.steps{margin:12px 0 0;padding-left:20px;display:grid;gap:5px;font-size:0.88rem;color:var(--muted)}
.compat-note{margin:12px 0 0;font-size:0.84rem;color:var(--muted)}
.ep-list{display:grid;border-top:1px solid var(--divider)}
.ep-item{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;padding:12px 0;border-bottom:1px solid var(--divider)}
.ep-item:last-child{border-bottom:none;padding-bottom:0}
.ep-name{font-weight:600;font-size:0.92rem}
.ep-badges{display:flex;flex-wrap:wrap;gap:6px}
.ep-badge{display:inline-flex;align-items:center;padding:3px 9px;border-radius:999px;font-size:0.75rem;font-weight:600;border:1px solid var(--border);background:var(--surface);color:var(--text)}
.ep-badge-relay{background:var(--banner-bg);color:var(--banner-fg);border-color:var(--banner-border)}
.qr-formats{margin-top:12px;border-top:1px solid var(--divider);padding-top:10px}
.qr-formats summary{display:flex;align-items:center;min-height:44px;cursor:pointer;font-size:0.88rem;font-weight:600;color:var(--accent-signal)}
.qr-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:12px;margin-top:10px}
.qr-card{display:grid;justify-items:center;gap:8px;padding:12px;border:1px solid var(--divider);border-radius:10px;background:var(--surface)}
.qr-card svg{display:block;width:132px;height:132px;background:#ffffff;padding:8px;border-radius:8px}
.qr-card-label{font-size:0.82rem;font-weight:600;color:var(--text)}
.mirror-bar{display:flex;flex-wrap:wrap;align-items:center;gap:6px;margin-bottom:12px}
.mirror-btn{display:inline-flex;align-items:center;gap:6px;min-height:44px;padding:8px 12px;border-radius:10px;border:1px solid var(--border);background:var(--surface);color:var(--muted);font-size:0.82rem;font-weight:600;cursor:pointer;transition:border-color 0.15s ease,color 0.15s ease}
.mirror-btn:hover{border-color:var(--focus-ring);color:var(--text)}
.mirror-btn.is-active{background:var(--cta-bg);border-color:var(--accent);color:var(--accent-text)}
.mirror-btn .mirror-host{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:0.78rem;font-weight:500}
.btn:disabled{opacity:0.65;cursor:default}
.qr-box[hidden],.apps-stack[hidden],.btn-grid[hidden],.qr-grid[hidden]{display:none}
@media (max-width:640px){body{padding:14px 12px 28px}.card{padding:15px}h1{font-size:1.22rem}.controls{width:100%}.controls .btn{flex:1 1 auto}}
@media (prefers-reduced-motion:reduce){*,*::before,*::after{transition-duration:0.01ms !important;animation-duration:0.01ms !important}}
`

const htmlPageJS = `(function(){var root=document.documentElement;var themeBtn=document.getElementById("theme-toggle-btn");var langBtn=document.getElementById("lang-toggle-btn");var copyBtn=document.getElementById("copy-sub-btn");var subInp=document.getElementById("sub-url-input");var qrToggleBtn=document.getElementById("qr-toggle-btn");var qrCollapse=document.getElementById("qr-collapse-wrap");var mirrorBtns=document.querySelectorAll(".mirror-btn");var defMirrorBtn=document.getElementById("set-default-mirror-btn");var activeMirrorIdx="0";function safeGet(k){try{return localStorage.getItem(k);}catch(e){return null;}}function safeSet(k,v){try{localStorage.setItem(k,v);}catch(e){}}function currentTheme(){var t=root.getAttribute("data-theme")||"system";if(t==="dark"||t==="light"){return t;}if(window.matchMedia&&window.matchMedia("(prefers-color-scheme:dark)").matches){return "dark";}return "light";}function applyTheme(t){root.setAttribute("data-theme",t);}function updateQrToggleLabel(){if(!qrToggleBtn||!qrCollapse){return;}var open=qrCollapse.classList.contains("is-open");var lang=root.getAttribute("lang")==="ru"?"ru":"en";qrToggleBtn.setAttribute("aria-expanded",open?"true":"false");qrToggleBtn.textContent=open?(lang==="ru"?"Скрыть QR-код":"Hide QR code"):(lang==="ru"?"Показать QR-код для другого устройства":"Show QR code for another device");}function updateDefaultMirrorLabel(){if(!defMirrorBtn||!mirrorBtns.length){return;}var savedHost=safeGet("wg_sub_mirror_host")||"";var curHost="";for(var i=0;i<mirrorBtns.length;i++){if(mirrorBtns[i].getAttribute("data-mirror-idx")===activeMirrorIdx){curHost=mirrorBtns[i].getAttribute("data-mirror-host")||"";break;}}var lang=root.getAttribute("lang")==="ru"?"ru":"en";var isDef=savedHost!==""&&savedHost===curHost;defMirrorBtn.textContent=isDef?(lang==="ru"?"По умолчанию ✓":"Default ✓"):(lang==="ru"?"Сделать по умолчанию":"Set as default");defMirrorBtn.disabled=isDef;defMirrorBtn.setAttribute("aria-pressed",isDef?"true":"false");}function applyLang(lang){if(lang!=="ru"&&lang!=="en"){lang="en";}root.setAttribute("lang",lang);var nodes=document.querySelectorAll("[data-en][data-ru]");for(var i=0;i<nodes.length;i++){nodes[i].textContent=nodes[i].getAttribute("data-"+lang);}applyTheme(root.getAttribute("data-theme")||"system");updateDefaultMirrorLabel();updateQrToggleLabel();}var savedTheme=safeGet("wg_sub_theme");if(savedTheme==="dark"||savedTheme==="light"||savedTheme==="system"){applyTheme(savedTheme);}else{applyTheme(root.getAttribute("data-theme")||"system");}var savedLang=safeGet("wg_sub_lang");if(savedLang==="en"||savedLang==="ru"){applyLang(savedLang);}if(themeBtn){themeBtn.addEventListener("click",function(){var next=currentTheme()==="dark"?"light":"dark";safeSet("wg_sub_theme",next);applyTheme(next);});}if(langBtn){langBtn.addEventListener("click",function(){var cur=root.getAttribute("lang")==="ru"?"ru":"en";var next=cur==="ru"?"en":"ru";safeSet("wg_sub_lang",next);applyLang(next);});}if(qrToggleBtn&&qrCollapse){qrToggleBtn.addEventListener("click",function(){qrCollapse.classList.toggle("is-open");updateQrToggleLabel();});updateQrToggleLabel();}if(mirrorBtns.length){function selectMirror(idx){activeMirrorIdx=String(idx);var chosenUrl="";for(var i=0;i<mirrorBtns.length;i++){var active=mirrorBtns[i].getAttribute("data-mirror-idx")===activeMirrorIdx;mirrorBtns[i].classList.toggle("is-active",active);mirrorBtns[i].setAttribute("aria-pressed",active?"true":"false");if(active){chosenUrl=mirrorBtns[i].getAttribute("data-mirror-url")||"";}}if(subInp&&chosenUrl){subInp.value=chosenUrl;}var qrPanels=document.querySelectorAll("[data-qr-panel]");for(var q=0;q<qrPanels.length;q++){qrPanels[q].hidden=qrPanels[q].getAttribute("data-qr-panel")!==activeMirrorIdx;}var oaPanels=document.querySelectorAll("[data-os-apps-panel]");for(var o=0;o<oaPanels.length;o++){oaPanels[o].hidden=oaPanels[o].getAttribute("data-os-apps-panel")!==activeMirrorIdx;}var fqPanels=document.querySelectorAll("[data-format-qrs-panel]");for(var f=0;f<fqPanels.length;f++){fqPanels[f].hidden=fqPanels[f].getAttribute("data-format-qrs-panel")!==activeMirrorIdx;}updateDefaultMirrorLabel();}var mirrorBar=document.querySelector(".mirror-bar");var initIdx=(mirrorBar&&mirrorBar.getAttribute("data-initial-mirror-idx"))||"0";var savedMirrorHost=safeGet("wg_sub_mirror_host");if(savedMirrorHost){for(var m=0;m<mirrorBtns.length;m++){if(mirrorBtns[m].getAttribute("data-mirror-host")===savedMirrorHost){initIdx=mirrorBtns[m].getAttribute("data-mirror-idx")||initIdx;break;}}}selectMirror(initIdx);for(var mb=0;mb<mirrorBtns.length;mb++){mirrorBtns[mb].addEventListener("click",function(){selectMirror(this.getAttribute("data-mirror-idx")||"0");});}if(defMirrorBtn){defMirrorBtn.addEventListener("click",function(){for(var i=0;i<mirrorBtns.length;i++){if(mirrorBtns[i].getAttribute("data-mirror-idx")===activeMirrorIdx){safeSet("wg_sub_mirror_host",mirrorBtns[i].getAttribute("data-mirror-host")||"");break;}}updateDefaultMirrorLabel();});}}if(copyBtn&&subInp){copyBtn.addEventListener("click",function(){var text=subInp.value;function mark(){var lang=root.getAttribute("lang")==="ru"?"ru":"en";copyBtn.textContent=lang==="ru"?"Скопировано":"Copied";setTimeout(function(){var cur=root.getAttribute("lang")==="ru"?"ru":"en";copyBtn.textContent=cur==="ru"?"Копировать ссылку":"Copy URL";},1800);}if(navigator.clipboard&&navigator.clipboard.writeText){navigator.clipboard.writeText(text).then(mark,fallback);}else{fallback();}function fallback(){subInp.focus();subInp.select();try{document.execCommand("copy");mark();}catch(e){}}});}var tabs=document.querySelectorAll(".os-tab");var panels=document.querySelectorAll(".os-panel");if(tabs.length&&panels.length){function selectOS(os,focusTab){for(var i=0;i<tabs.length;i++){var active=tabs[i].getAttribute("data-os")===os;tabs[i].classList.toggle("is-active",active);tabs[i].setAttribute("aria-selected",active?"true":"false");tabs[i].setAttribute("tabindex",active?"0":"-1");if(active&&focusTab){tabs[i].focus();}}for(var j=0;j<panels.length;j++){panels[j].hidden=panels[j].getAttribute("data-os-panel")!==os;}}var ua=(navigator.userAgent||"").toLowerCase();var detected="ios";if(ua.indexOf("android")>=0){detected="android";}else if(ua.indexOf("iphone")>=0||ua.indexOf("ipad")>=0||ua.indexOf("ipod")>=0){detected="ios";}else if(ua.indexOf("mac")>=0){detected="macos";}else if(ua.indexOf("win")>=0){detected="windows";}else if(ua.indexOf("linux")>=0){detected="linux";}selectOS(detected,false);for(var k=0;k<tabs.length;k++){(function(idx){tabs[idx].addEventListener("click",function(){selectOS(this.getAttribute("data-os"),false);});tabs[idx].addEventListener("keydown",function(ev){var nextIdx=null;if(ev.key==="ArrowRight"){nextIdx=(idx+1)%tabs.length;}else if(ev.key==="ArrowLeft"){nextIdx=(idx-1+tabs.length)%tabs.length;}else if(ev.key==="Home"){nextIdx=0;}else if(ev.key==="End"){nextIdx=tabs.length-1;}if(nextIdx!==null){ev.preventDefault();selectOS(tabs[nextIdx].getAttribute("data-os"),true);}});})(k);}}})();`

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
          <span class="brand-mark" aria-hidden="true"><svg viewBox="0 0 32 32" width="22" height="22" fill="none" aria-hidden="true"><path d="M3 7.5L7.6 7.5L12.2 24.5L7.6 24.5Z" fill="#0f766e"/><path d="M13.7 7.5L18.3 7.5L24.4 24.5L19.8 24.5Z" fill="#0d6962"/><path d="M7.6 24.5L12.2 24.5L18.3 7.5L13.7 7.5Z" fill="#2dd4bf"/><path d="M19.8 24.5L24.4 24.5L29 7.5L24.4 7.5Z" fill="#38bdf8"/></svg></span>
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
        {{- if .SupportURL}}
        <a class="btn btn-sm" href="{{.SupportURL}}" rel="noopener noreferrer" data-en="Support" data-ru="Поддержка">{{if eq .Lang "ru"}}Поддержка{{else}}Support{{end}}</a>
        {{- end}}
        <button id="theme-toggle-btn" class="btn btn-sm" type="button"><span class="theme-lbl-to-light" data-en="Light theme" data-ru="Светлая тема">{{if eq .Lang "ru"}}Светлая тема{{else}}Light theme{{end}}</span><span class="theme-lbl-to-dark" data-en="Dark theme" data-ru="Тёмная тема">{{if eq .Lang "ru"}}Тёмная тема{{else}}Dark theme{{end}}</span></button>
        <button id="lang-toggle-btn" class="btn btn-sm" type="button" aria-label="Switch language"><span class="lang-opt lang-en">EN</span><span class="lang-sep" aria-hidden="true">/</span><span class="lang-opt lang-ru">RU</span></button>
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
  </section>

  {{- if .IsActive}}
  <section class="card">
    <h2 data-en="Quick Setup" data-ru="Быстрая настройка">{{if eq .Lang "ru"}}Быстрая настройка{{else}}Quick Setup{{end}}</h2>
    {{- if .HasMirrors}}
    <div class="mirror-bar" role="group" aria-label="Subscription mirrors" data-initial-mirror-idx="{{.InitialSourceIdx}}">
      {{- range .SourceOptions}}
      <button class="mirror-btn{{if eq .Index $.InitialSourceIdx}} is-active{{end}}" type="button" data-mirror-idx="{{.Index}}" data-mirror-url="{{.URL}}" data-mirror-host="{{.Host}}" aria-pressed="{{if eq .Index $.InitialSourceIdx}}true{{else}}false{{end}}"><span data-en="{{.LabelEN}}" data-ru="{{.LabelRU}}">{{.Label}}</span><span class="mirror-host">{{.Host}}</span></button>
      {{- end}}
      <button id="set-default-mirror-btn" class="btn btn-sm" type="button" data-en="Set as default" data-ru="Сделать по умолчанию">{{if eq .Lang "ru"}}Сделать по умолчанию{{else}}Set as default{{end}}</button>
    </div>
    {{- end}}
    <div class="os-tabs" role="tablist">
      {{- range $idx, $tab := .OSTabs}}
      <button id="os-tab-{{$tab.ID}}" class="os-tab{{if eq $idx 0}} is-active{{end}}" type="button" role="tab" data-os="{{$tab.ID}}" aria-controls="os-panel-{{$tab.ID}}" aria-selected="{{if eq $idx 0}}true{{else}}false{{end}}" tabindex="{{if eq $idx 0}}0{{else}}-1{{end}}">{{$tab.Label}}</button>
      {{- end}}
    </div>
    {{- range $idx, $tab := .OSTabs}}
    <div id="os-panel-{{$tab.ID}}" class="os-panel" role="tabpanel" aria-labelledby="os-tab-{{$tab.ID}}" data-os-panel="{{$tab.ID}}"{{if ne $idx 0}} hidden{{end}}>
      {{- if $tab.Apps}}
      {{- if $.HasMirrors}}
      {{- range $tab.SourceApps}}
      <div class="apps-stack" data-os-apps-panel="{{.SourceIdx}}"{{if ne .SourceIdx $.InitialSourceIdx}} hidden{{end}}>
        {{- range $appIdx, $app := .Apps}}
        {{- if eq $appIdx 0}}
        {{- if $app.URL}}
        <a class="btn btn-primary btn-cta" href="{{$app.URL}}">{{$app.Name}}</a>
        {{- else}}
        <span class="app-static">{{$app.Name}}</span>
        {{- end}}
        {{- end}}
        {{- end}}
        {{- if gt (len .Apps) 1}}
        <div class="btn-grid">
          {{- range $appIdx, $app := .Apps}}
          {{- if gt $appIdx 0}}
          {{- if $app.URL}}
          <a class="btn" href="{{$app.URL}}">{{$app.Name}}</a>
          {{- else}}
          <span class="app-static">{{$app.Name}}</span>
          {{- end}}
          {{- end}}
          {{- end}}
        </div>
        {{- end}}
      </div>
      {{- end}}
      {{- else}}
      <div class="apps-stack">
        {{- range $appIdx, $app := $tab.Apps}}
        {{- if eq $appIdx 0}}
        {{- if $app.URL}}
        <a class="btn btn-primary btn-cta" href="{{$app.URL}}">{{$app.Name}}</a>
        {{- else}}
        <span class="app-static">{{$app.Name}}</span>
        {{- end}}
        {{- end}}
        {{- end}}
        {{- if gt (len $tab.Apps) 1}}
        <div class="btn-grid">
          {{- range $appIdx, $app := $tab.Apps}}
          {{- if gt $appIdx 0}}
          {{- if $app.URL}}
          <a class="btn" href="{{$app.URL}}">{{$app.Name}}</a>
          {{- else}}
          <span class="app-static">{{$app.Name}}</span>
          {{- end}}
          {{- end}}
          {{- end}}
        </div>
        {{- end}}
      </div>
      {{- end}}
      {{- else}}
      <p class="muted" data-en="No client apps enabled for this platform. Copy the subscription link below." data-ru="Для этой платформы не выбрано приложение. Скопируйте ссылку подписки ниже.">{{if eq $.Lang "ru"}}Для этой платформы не выбрано приложение. Скопируйте ссылку подписки ниже.{{else}}No client apps enabled for this platform. Copy the subscription link below.{{end}}</p>
      {{- end}}
      <ol class="steps">
        <li data-en="{{$tab.Step1EN}}" data-ru="{{$tab.Step1RU}}">{{$tab.Step1}}</li>
        <li data-en="{{$tab.Step2EN}}" data-ru="{{$tab.Step2RU}}">{{$tab.Step2}}</li>
        <li data-en="{{$tab.Step3EN}}" data-ru="{{$tab.Step3RU}}">{{$tab.Step3}}</li>
      </ol>
    </div>
    {{- end}}
  </section>

  {{- if .SubscriptionURL}}
  <section class="card">
    <h2 data-en="Subscription Link & QR" data-ru="Ссылка подписки и QR">{{if eq .Lang "ru"}}Ссылка подписки и QR{{else}}Subscription Link &amp; QR{{end}}</h2>
    <div class="sub-grid">
      <div class="sub-actions">
        <div class="copy-row">
          <input id="sub-url-input" class="url-input" type="text" readonly value="{{.InitialSubURL}}" aria-label="Subscription URL">
          <button id="copy-sub-btn" class="btn btn-primary" type="button" data-en="Copy URL" data-ru="Копировать ссылку">{{if eq .Lang "ru"}}Копировать ссылку{{else}}Copy URL{{end}}</button>
        </div>
        {{- if or .HasMirrors .QRSVG}}
        <button id="qr-toggle-btn" class="btn qr-toggle-btn" type="button" aria-expanded="false" aria-controls="qr-collapse-wrap" data-en="Show QR code for another device" data-ru="Показать QR-код для другого устройства">{{if eq .Lang "ru"}}Показать QR-код для другого устройства{{else}}Show QR code for another device{{end}}</button>
        {{- end}}
      </div>
      {{- if or .HasMirrors .QRSVG}}
      <div id="qr-collapse-wrap" class="qr-collapse">
        {{- if .HasMirrors}}
        {{- range .SourceOptions}}
        {{- if .QRSVG}}
        <div class="qr-box" data-qr-panel="{{.Index}}"{{if ne .Index $.InitialSourceIdx}} hidden{{end}}>{{.QRSVG}}</div>
        {{- end}}
        {{- end}}
        {{- else if .QRSVG}}
        <div class="qr-box">{{.QRSVG}}</div>
        {{- end}}
      </div>
      {{- end}}
    </div>
  </section>
  {{- end}}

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
      {{- if .HasMirrors}}
      {{- range .SourceOptions}}
      <div class="qr-grid" data-format-qrs-panel="{{.Index}}"{{if ne .Index $.InitialSourceIdx}} hidden{{end}}>
        {{- range .FormatQRs}}
        <div class="qr-card" data-qr-format="{{.ID}}">
          {{.QRSVG}}
          <span class="qr-card-label">{{.Label}}</span>
        </div>
        {{- end}}
      </div>
      {{- end}}
      {{- else}}
      <div class="qr-grid">
        {{- range .FormatQRs}}
        <div class="qr-card" data-qr-format="{{.ID}}">
          {{.QRSVG}}
          <span class="qr-card-label">{{.Label}}</span>
        </div>
        {{- end}}
      </div>
      {{- end}}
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
          {{- if .Transport}}
          <span class="ep-badge">{{.Transport}}</span>
          {{- end}}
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

type htmlOSSourceApps struct {
	SourceIdx int
	Apps      []HTMLDeepLink
}

type htmlOSTab struct {
	ID         string
	Label      string
	Apps       []HTMLDeepLink
	SourceApps []htmlOSSourceApps
	Step1      string
	Step1EN    string
	Step1RU    string
	Step2      string
	Step2EN    string
	Step2RU    string
	Step3      string
	Step3EN    string
	Step3RU    string
}

type htmlSourceOption struct {
	Index     int
	IsPrimary bool
	LabelEN   string
	LabelRU   string
	Label     string
	Host      string
	URL       string
	QRSVG     template.HTML
	DeepLinks []HTMLDeepLink
	FormatQRs []HTMLFormatQR
}

type defaultHTMLViewData struct {
	HTMLTemplateData
	StatusLabel      string
	StatusRU         string
	TrafficSummaryEN string
	TrafficSummaryRU string
	ExpirySummaryEN  string
	ExpirySummaryRU  string
	InactiveNoticeEN string
	InactiveNoticeRU string
	SourceOptions    []htmlSourceOption
	InitialSourceIdx int
	InitialSubURL    string
	HasMirrors       bool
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

	view := buildDefaultHTMLViewData(data, pageCfg, p.ExpireAt, p.ActiveSubscriptionURL)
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

func buildDefaultHTMLViewData(data HTMLTemplateData, pageCfg PageConfig, expireAt *time.Time, activeSubURL string) defaultHTMLViewData {
	trafficEN, _, _ := summarizeTrafficForLang(data.TrafficUsedBytes, data.TrafficLimitBytes, LangEN)
	trafficRU, _, _ := summarizeTrafficForLang(data.TrafficUsedBytes, data.TrafficLimitBytes, LangRU)
	expiryEN := formatExpirySummary(expireAt, LangEN)
	expiryRU := formatExpirySummary(expireAt, LangRU)
	statusRU := statusLabelRU(UserStatus(data.Status))
	statusLabel := data.Status
	if data.Lang == LangRU {
		statusLabel = statusRU
	}

	sourceOptions, initialIdx, initialSubURL := buildHTMLSourceOptions(data, activeSubURL)
	var osTabs []htmlOSTab
	if data.IsActive {
		activeDeepLinks := data.DeepLinks
		if initialIdx >= 0 && initialIdx < len(sourceOptions) {
			activeDeepLinks = sourceOptions[initialIdx].DeepLinks
		}
		osTabs = buildOSTabs(activeDeepLinks, sourceOptions, pageCfg.EnabledApps, data.Lang)
	}

	return defaultHTMLViewData{
		HTMLTemplateData: data,
		StatusLabel:      statusLabel,
		StatusRU:         statusRU,
		TrafficSummaryEN: trafficEN,
		TrafficSummaryRU: trafficRU,
		ExpirySummaryEN:  expiryEN,
		ExpirySummaryRU:  expiryRU,
		InactiveNoticeEN: inactiveStatusNotice(UserStatus(data.Status), LangEN),
		InactiveNoticeRU: inactiveStatusNotice(UserStatus(data.Status), LangRU),
		SourceOptions:    sourceOptions,
		InitialSourceIdx: initialIdx,
		InitialSubURL:    initialSubURL,
		HasMirrors:       len(sourceOptions) > 1,
		OSTabs:           osTabs,
		//nolint:gosec // G203: compile-time constant CSS verified by CSP SHA-256 hash.
		CSS: template.CSS(htmlPageCSS),
		//nolint:gosec // G203: compile-time constant JS verified by CSP SHA-256 hash.
		JS: template.JS(htmlPageJS),
	}
}

func buildHTMLSourceOptions(data HTMLTemplateData, activeSubURL string) ([]htmlSourceOption, int, string) {
	if data.SubscriptionURL == "" {
		return nil, 0, ""
	}
	opts := make([]htmlSourceOption, 0, 1+len(data.Mirrors))
	primaryLabelEN := "Primary"
	primaryLabelRU := "Основной"
	primaryLabel := primaryLabelEN
	if data.Lang == LangRU {
		primaryLabel = primaryLabelRU
	}
	opts = append(opts, htmlSourceOption{
		Index:     0,
		IsPrimary: true,
		LabelEN:   primaryLabelEN,
		LabelRU:   primaryLabelRU,
		Label:     primaryLabel,
		Host:      extractDisplayHost(data.SubscriptionURL),
		URL:       data.SubscriptionURL,
		QRSVG:     data.QRSVG,
		DeepLinks: data.DeepLinks,
		FormatQRs: data.FormatQRs,
	})
	for i, m := range data.Mirrors {
		mLabelEN := fmt.Sprintf("Mirror %d", i+1)
		mLabelRU := fmt.Sprintf("Зеркало %d", i+1)
		mLabel := mLabelEN
		if data.Lang == LangRU {
			mLabel = mLabelRU
		}
		opts = append(opts, htmlSourceOption{
			Index:     i + 1,
			IsPrimary: false,
			LabelEN:   mLabelEN,
			LabelRU:   mLabelRU,
			Label:     mLabel,
			Host:      m.Host,
			URL:       m.URL,
			QRSVG:     m.QRSVG,
			DeepLinks: m.DeepLinks,
			FormatQRs: m.FormatQRs,
		})
	}
	initialIdx := 0
	if activeSubURL != "" {
		for _, opt := range opts {
			if strings.EqualFold(opt.URL, activeSubURL) {
				initialIdx = opt.Index
				break
			}
		}
	}
	return opts, initialIdx, opts[initialIdx].URL
}

func extractDisplayHost(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return u.Host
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

	if len(p.MirrorURLs) > 0 {
		if err := populateHTMLMirrors(data, p.MirrorURLs, title, enabledApps); err != nil {
			return err
		}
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

func populateHTMLMirrors(data *HTMLTemplateData, rawMirrors []string, title string, enabledApps []string) error {
	seen := make(map[string]struct{}, len(rawMirrors)+1)
	if data.SubscriptionURL != "" {
		seen[strings.ToLower(data.SubscriptionURL)] = struct{}{}
	}
	mirrorURLs := make([]string, 0, len(rawMirrors))
	mirrors := make([]HTMLMirrorLink, 0, len(rawMirrors))
	for _, raw := range rawMirrors {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		cleanMirror, err := validateSubscriptionURL(raw)
		if err != nil {
			return fmt.Errorf("%w: mirror url: %w", ErrInvalidProfile, err)
		}
		key := strings.ToLower(cleanMirror)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		svg, err := RenderQRSVG(cleanMirror)
		if err != nil {
			return fmt.Errorf("%w: mirror qr: %w", ErrInvalidProfile, err)
		}
		mirrorURLs = append(mirrorURLs, cleanMirror)
		mirrors = append(mirrors, HTMLMirrorLink{
			Host: extractDisplayHost(cleanMirror),
			URL:  cleanMirror,
			//nolint:gosec // G203: svg is generated strictly from QR integer module geometry with no embedded user markup.
			QRSVG:     template.HTML(svg),
			DeepLinks: buildClientDeepLinks(cleanMirror, title, enabledApps),
			FormatQRs: buildFormatQRs(cleanMirror),
		})
	}
	if len(mirrors) == 0 {
		return nil
	}
	if data.SubscriptionURL == "" {
		// Fallback: promote first mirror if no primary SubscriptionURL was set.
		data.SubscriptionURL = mirrors[0].URL
		data.QRSVG = mirrors[0].QRSVG
		data.DeepLinks = mirrors[0].DeepLinks
		data.FormatQRs = mirrors[0].FormatQRs
		if len(mirrors) > 1 {
			data.MirrorURLs = mirrorURLs[1:]
			data.Mirrors = mirrors[1:]
		}
		return nil
	}
	data.MirrorURLs = mirrorURLs
	data.Mirrors = mirrors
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

func resolvePageLang(acceptLanguage, fallbackLang string) string {
	if bestLang := NegotiatePageLang(acceptLanguage); bestLang != "" {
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

func buildOSAppsForLinks(spec osTabSpec, enabledSet map[string]struct{}, deepLinks []HTMLDeepLink) []HTMLDeepLink {
	linkByID := make(map[string]HTMLDeepLink, len(deepLinks))
	for _, link := range deepLinks {
		linkByID[link.ID] = link
	}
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
	return apps
}

func buildOSTabs(deepLinks []HTMLDeepLink, sourceOptions []htmlSourceOption, enabledApps []string, lang string) []htmlOSTab {
	enabledSet := make(map[string]struct{}, len(enabledApps))
	for _, appID := range enabledApps {
		enabledSet[appID] = struct{}{}
	}

	tabs := make([]htmlOSTab, 0, len(osTabSpecs))
	for _, spec := range osTabSpecs {
		apps := buildOSAppsForLinks(spec, enabledSet, deepLinks)
		var sourceApps []htmlOSSourceApps
		if len(sourceOptions) > 1 && len(apps) > 0 {
			sourceApps = make([]htmlOSSourceApps, 0, len(sourceOptions))
			for _, src := range sourceOptions {
				sourceApps = append(sourceApps, htmlOSSourceApps{
					SourceIdx: src.Index,
					Apps:      buildOSAppsForLinks(spec, enabledSet, src.DeepLinks),
				})
			}
		}
		tab := htmlOSTab{
			ID:         spec.id,
			Label:      spec.label,
			Apps:       apps,
			SourceApps: sourceApps,
			Step1EN:    "Install one of the recommended apps for " + spec.label + ".",
			Step1RU:    "Установите одно из рекомендуемых приложений для " + spec.label + ".",
			Step2EN:    "Tap the app button above to import your subscription, or paste the copied link manually.",
			Step2RU:    "Нажмите кнопку приложения выше для импорта подписки или вставьте скопированную ссылку вручную.",
			Step3EN:    "Select a node and turn on the connection.",
			Step3RU:    "Выберите узел и включите подключение.",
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
