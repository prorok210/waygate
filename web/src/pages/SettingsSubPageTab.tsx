import { useEffect, useRef, useState, type FormEvent, type RefObject } from "react";
import type { WaygateApiClient } from "../api/client";
import type { CoreSettingsDTO, SubPageAppId, SubscriptionPageSettingsDTO } from "../api/types";
import { AlertIcon, EyeIcon, UndoIcon } from "../components/Icons";
import { Select } from "../components/Select";
import { useToast } from "../components/toastContext";
import { useI18n, type I18nKey } from "../i18n";

const SUPPORTED_APPS: Array<{ id: SubPageAppId; label: string }> = [
  { id: "happ", label: "Happ" },
  { id: "v2rayng", label: "v2rayNG" },
  { id: "hiddify", label: "Hiddify" },
  { id: "streisand", label: "Streisand" },
  { id: "shadowrocket", label: "Shadowrocket" },
  { id: "clash", label: "Clash / Mihomo" }
];

const TEMPLATE_VARIABLES: Array<{ token: string; labelKey: I18nKey }> = [
  { token: "{{.Title}}", labelKey: "settings.subPage.varTitle" },
  { token: "{{.Username}}", labelKey: "settings.subPage.varUsername" },
  { token: "{{.SubscriptionName}}", labelKey: "settings.subPage.varSubscriptionName" },
  { token: "{{.TrafficSummary}}", labelKey: "settings.subPage.varTrafficSummary" },
  { token: "{{.ExpirySummary}}", labelKey: "settings.subPage.varExpirySummary" },
  { token: "{{.SubscriptionURL}}", labelKey: "settings.subPage.varSubscriptionUrl" },
  { token: "{{.QRSVG}}", labelKey: "settings.subPage.varQrSvg" }
];

const STARTER_HTML_TEMPLATE = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>{{.Title}}</title>
  <style>
    body { font-family: system-ui, sans-serif; max-width: 560px; margin: 32px auto; padding: 0 16px; }
    .card { border: 1px solid #cbd5e1; border-radius: 12px; padding: 20px; }
    code { word-break: break-all; }
  </style>
</head>
<body>
  <main class="card">
    <h1>{{.Title}}</h1>
    <p>{{.Username}} · {{.SubscriptionName}}</p>
    <p>Traffic: {{.TrafficSummary}} · Expiry: {{.ExpirySummary}}</p>
    {{if .IsActive}}
    <p><code>{{.SubscriptionURL}}</code></p>
    <div>{{.QRSVG}}</div>
    {{else}}
    <p>{{.InactiveNotice}}</p>
    {{end}}
  </main>
</body>
</html>`;

function emptySubPageSettings(): SubscriptionPageSettingsDTO {
  return {
    title: "",
    subtitle: "",
    support_url: "",
    announcement: "",
    default_lang: "en",
    default_theme: "system",
    enabled_apps: SUPPORTED_APPS.map((a) => a.id),
    custom_template_enabled: false,
    custom_template_html: "",
    using_template_file: false
  };
}

function SubPageBrandingFields({
  form,
  onChange,
  onToggleApp
}: {
  form: SubscriptionPageSettingsDTO;
  onChange: (next: SubscriptionPageSettingsDTO) => void;
  onToggleApp: (appId: SubPageAppId) => void;
}) {
  const { t } = useI18n();
  return (
    <>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-sp-title">{t("settings.subPage.pageTitle")}</label>
          <input
            id="wg-sp-title"
            className="wg-input"
            value={form.title}
            onChange={(e) => onChange({ ...form, title: e.target.value })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-sp-subtitle">{t("settings.subPage.pageSubtitle")}</label>
          <input
            id="wg-sp-subtitle"
            className="wg-input"
            value={form.subtitle}
            onChange={(e) => onChange({ ...form, subtitle: e.target.value })}
          />
        </div>
      </div>

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-sp-support">{t("settings.subPage.supportUrl")}</label>
          <input
            id="wg-sp-support"
            className="wg-input"
            value={form.support_url}
            onChange={(e) => onChange({ ...form, support_url: e.target.value })}
            placeholder={t("settings.subPage.supportUrlPlaceholder")}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-sp-announcement">{t("settings.subPage.announcement")}</label>
          <input
            id="wg-sp-announcement"
            className="wg-input"
            value={form.announcement}
            onChange={(e) => onChange({ ...form, announcement: e.target.value })}
            placeholder={t("settings.subPage.announcementPlaceholder")}
          />
        </div>
      </div>

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-sp-lang">{t("settings.subPage.defaultLang")}</label>
          <Select
            id="wg-sp-lang"
            value={form.default_lang}
            options={[
              { value: "en", label: "English" },
              { value: "ru", label: "Русский" }
            ]}
            onChange={(val) => onChange({ ...form, default_lang: val as "en" | "ru" })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-sp-theme">{t("settings.subPage.defaultTheme")}</label>
          <Select
            id="wg-sp-theme"
            value={form.default_theme}
            options={[
              { value: "system", label: t("settings.subPage.themeSystem") },
              { value: "dark", label: t("settings.subPage.themeDark") },
              { value: "light", label: t("settings.subPage.themeLight") }
            ]}
            onChange={(val) =>
              onChange({
                ...form,
                default_theme: val as "system" | "dark" | "light"
              })
            }
          />
        </div>
      </div>

      <div className="wg-subpage-section">
        <div className="wg-field">
          <h4 className="wg-subpage-section-title">{t("settings.subPage.enabledApps")}</h4>
          <span className="wg-field-hint">{t("settings.subPage.enabledAppsHint")}</span>
        </div>
        <div className="wg-app-grid">
          {SUPPORTED_APPS.map((app) => {
            const checked = form.enabled_apps.includes(app.id);
            const isLastChecked = checked && form.enabled_apps.length <= 1;
            return (
              <label
                key={app.id}
                className={`wg-checkbox wg-app-pill ${checked ? "is-checked" : ""} ${isLastChecked ? "is-locked" : ""}`.trim()}
              >
                <input
                  type="checkbox"
                  checked={checked}
                  disabled={isLastChecked}
                  onChange={() => onToggleApp(app.id)}
                />
                {app.label}
              </label>
            );
          })}
        </div>
      </div>
    </>
  );
}

function SubPageTemplateEditor({
  form,
  textareaRef,
  onChange,
  onInsertVariable
}: {
  form: SubscriptionPageSettingsDTO;
  textareaRef: RefObject<HTMLTextAreaElement | null>;
  onChange: (next: SubscriptionPageSettingsDTO) => void;
  onInsertVariable: (token: string) => void;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-subpage-section">
      <h4 className="wg-subpage-section-title">{t("settings.subPage.sectionCustomHtml")}</h4>
      {form.using_template_file ? (
        <div className="wg-banner wg-banner-info" role="status">
          <div className="wg-banner-content">
            <AlertIcon size={16} />
            <span>{t("settings.subPage.usingTemplateFileInfo")}</span>
          </div>
        </div>
      ) : null}
      <label className="wg-checkbox">
        <input
          type="checkbox"
          checked={form.custom_template_enabled}
          onChange={(e) => {
            const nextEnabled = e.target.checked;
            onChange({
              ...form,
              custom_template_enabled: nextEnabled,
              custom_template_html:
                nextEnabled && !form.custom_template_html.trim()
                  ? STARTER_HTML_TEMPLATE
                  : form.custom_template_html
            });
          }}
        />
        {t("settings.subPage.customTemplateToggle")}
      </label>
      <span className="wg-field-hint">{t("settings.subPage.customTemplateDesc")}</span>

      {form.custom_template_enabled ? (
        <div className="wg-field" style={{ marginTop: 4 }}>
          <div className="wg-template-toolbar">
            <span className="wg-small wg-muted">
              {t("settings.subPage.customTemplateHint")}
            </span>
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={() =>
                onChange({ ...form, custom_template_html: STARTER_HTML_TEMPLATE })
              }
            >
              {t("settings.subPage.loadStarterBtn")}
            </button>
          </div>
          <div className="wg-var-chips" style={{ marginBottom: 4 }}>
            {TEMPLATE_VARIABLES.map((v) => (
              <button
                key={v.token}
                type="button"
                className="wg-var-btn"
                title={v.token}
                onClick={() => onInsertVariable(v.token)}
              >
                <span>{t(v.labelKey)}</span>
                <code>{v.token}</code>
              </button>
            ))}
          </div>
          <label htmlFor="wg-sp-html">{t("settings.subPage.customTemplateLabel")}</label>
          <textarea
            ref={textareaRef}
            id="wg-sp-html"
            className="wg-textarea wg-mono wg-code-editor"
            value={form.custom_template_html}
            onChange={(e) => onChange({ ...form, custom_template_html: e.target.value })}
          />
        </div>
      ) : null}
    </div>
  );
}

function useSubPageLoader(
  api: WaygateApiClient,
  initialSettings?: SubscriptionPageSettingsDTO | null
) {
  const { t } = useI18n();
  const toast = useToast();
  const [form, setForm] = useState<SubscriptionPageSettingsDTO>(
    initialSettings ?? emptySubPageSettings()
  );
  const [loading, setLoading] = useState(!initialSettings);

  useEffect(() => {
    if (initialSettings) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const res = await api.getSubscriptionPageSettings();
        if (!cancelled) {
          setForm(res);
          toast.dismiss("settings-subpage-load");
        }
      } catch (err) {
        if (!cancelled) {
          toast.error(err instanceof Error ? err.message : t("settings.subPage.loadError"), {
            id: "settings-subpage-load"
          });
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialSettings, t, toast]);

  return { form, setForm, loading };
}

function stripPreviewScripts(html: string): string {
  // Scripts never execute inside sandbox=""; stripping inert <script> blocks avoids noisy browser sandbox errors.
  return html.replace(/<script\b[^>]*>[\s\S]*?<\/script\s*>/gi, "");
}

function SubPagePreviewCard({
  previewHtml,
  onClose
}: {
  previewHtml: string | null;
  onClose: () => void;
}) {
  const { t } = useI18n();
  if (previewHtml === null) {
    return null;
  }
  return (
    <section className="wg-card wg-ops-card" aria-label={t("settings.subPage.previewTitle")}>
      <div className="wg-ops-card-header">
        <h3 className="wg-card-title">{t("settings.subPage.previewTitle")}</h3>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onClose}>
          {t("common.close")}
        </button>
      </div>
      <iframe
        className="wg-preview-frame"
        sandbox=""
        srcDoc={stripPreviewScripts(previewHtml)}
        title={t("settings.subPage.previewTitle")}
      />
    </section>
  );
}

function SubPageActionsRow({
  saving,
  previewing,
  resetting,
  onPreview,
  onReset
}: {
  saving: boolean;
  previewing: boolean;
  resetting: boolean;
  onPreview: () => void;
  onReset: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-ops-form-footer">
      <div className="wg-btn-group">
        <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
          {saving ? t("common.saving") : t("common.save")}
        </button>
        <button type="button" className="wg-btn" disabled={previewing} onClick={onPreview}>
          <EyeIcon size={14} />
          {previewing ? t("settings.subPage.previewing") : t("settings.subPage.previewBtn")}
        </button>
      </div>
      <button
        type="button"
        className="wg-btn wg-btn-danger"
        disabled={resetting}
        onClick={onReset}
      >
        <UndoIcon size={14} />
        {resetting ? t("settings.subPage.resetting") : t("settings.subPage.resetBtn")}
      </button>
    </div>
  );
}

function buildSubPagePayload(form: SubscriptionPageSettingsDTO) {
  return {
    title: form.title,
    subtitle: form.subtitle,
    support_url: form.support_url,
    announcement: form.announcement,
    default_lang: form.default_lang,
    default_theme: form.default_theme,
    enabled_apps: form.enabled_apps,
    custom_template_enabled: form.custom_template_enabled,
    custom_template_html: form.custom_template_enabled ? form.custom_template_html : ""
  };
}

function ClientTemplatesForm({
  clashTemplate,
  singboxTemplate,
  xrayJsonTemplate,
  saving,
  onClashChange,
  onSingboxChange,
  onXrayJsonChange,
  onClear,
  onSubmit
}: {
  clashTemplate: string;
  singboxTemplate: string;
  xrayJsonTemplate: string;
  saving: boolean;
  onClashChange: (val: string) => void;
  onSingboxChange: (val: string) => void;
  onXrayJsonChange: (val: string) => void;
  onClear: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  return (
    <form className="wg-form" onSubmit={onSubmit}>
      <div className="wg-field">
        <label htmlFor="wg-tpl-clash">{t("settings.clientTemplates.clashTemplate")}</label>
        <textarea
          id="wg-tpl-clash"
          className="wg-textarea wg-mono wg-code-editor"
          rows={5}
          value={clashTemplate}
          onChange={(e) => onClashChange(e.target.value)}
          placeholder={t("settings.clientTemplates.templatePlaceholder")}
          spellCheck={false}
        />
      </div>

      <div className="wg-field">
        <label htmlFor="wg-tpl-singbox">{t("settings.clientTemplates.singboxTemplate")}</label>
        <textarea
          id="wg-tpl-singbox"
          className="wg-textarea wg-mono wg-code-editor"
          rows={5}
          value={singboxTemplate}
          onChange={(e) => onSingboxChange(e.target.value)}
          placeholder={t("settings.clientTemplates.templatePlaceholder")}
          spellCheck={false}
        />
      </div>

      <div className="wg-field">
        <label htmlFor="wg-tpl-xray">{t("settings.clientTemplates.xrayJsonTemplate")}</label>
        <textarea
          id="wg-tpl-xray"
          className="wg-textarea wg-mono wg-code-editor"
          rows={5}
          value={xrayJsonTemplate}
          onChange={(e) => onXrayJsonChange(e.target.value)}
          placeholder={t("settings.clientTemplates.templatePlaceholder")}
          spellCheck={false}
        />
      </div>

      <div className="wg-form-actions wg-ops-subpage-actions">
        <button
          id="wg-sub-templates-clear"
          type="button"
          className="wg-btn"
          disabled={saving}
          onClick={onClear}
        >
          <UndoIcon size={14} />
          {t("settings.clientTemplates.clearAllBtn")}
        </button>
        <button
          id="wg-sub-templates-save"
          type="submit"
          className="wg-btn wg-btn-primary"
          disabled={saving}
        >
          {saving ? t("common.saving") : t("settings.clientTemplates.saveBtn")}
        </button>
      </div>
    </form>
  );
}

function ClientTemplatesSection({
  api,
  initialCoreSettings
}: {
  api: WaygateApiClient;
  initialCoreSettings?: CoreSettingsDTO | null;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const canLoadCoreSettings = typeof api.getCoreSettings === "function";
  const [clashTemplate, setClashTemplate] = useState(
    initialCoreSettings?.clash_template ?? ""
  );
  const [singboxTemplate, setSingboxTemplate] = useState(
    initialCoreSettings?.singbox_template ?? ""
  );
  const [xrayJsonTemplate, setXrayJsonTemplate] = useState(
    initialCoreSettings?.xray_json_template ?? ""
  );
  const [loading, setLoading] = useState(!initialCoreSettings && canLoadCoreSettings);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (initialCoreSettings || !canLoadCoreSettings) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const res = await api.getCoreSettings();
        if (!cancelled) {
          setClashTemplate(res.clash_template ?? "");
          setSingboxTemplate(res.singbox_template ?? "");
          setXrayJsonTemplate(res.xray_json_template ?? "");
          toast.dismiss("settings-client-templates-load");
        }
      } catch (err) {
        if (!cancelled) {
          toast.error(
            err instanceof Error ? err.message : t("settings.clientTemplates.loadError"),
            { id: "settings-client-templates-load" }
          );
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, canLoadCoreSettings, initialCoreSettings, t, toast]);

  async function handleSaveTemplates(event: FormEvent) {
    event.preventDefault();
    if (typeof api.updateCoreSettings !== "function") {
      return;
    }
    setSaving(true);
    try {
      const updated = await api.updateCoreSettings({
        clash_template: clashTemplate,
        singbox_template: singboxTemplate,
        xray_json_template: xrayJsonTemplate
      });
      setClashTemplate(updated.clash_template ?? "");
      setSingboxTemplate(updated.singbox_template ?? "");
      setXrayJsonTemplate(updated.xray_json_template ?? "");
      toast.success(t("settings.clientTemplates.saveSuccess"));
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : t("settings.clientTemplates.saveError")
      );
    } finally {
      setSaving(false);
    }
  }

  return (
    <section className="wg-card wg-ops-card" aria-label={t("settings.clientTemplates.title")}>
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <h3 className="wg-card-title">{t("settings.clientTemplates.title")}</h3>
          <p className="wg-card-subtitle">{t("settings.clientTemplates.subtitle")}</p>
        </div>
      </div>

      {loading ? (
        <div className="wg-empty">{t("common.loading")}</div>
      ) : (
        <ClientTemplatesForm
          clashTemplate={clashTemplate}
          singboxTemplate={singboxTemplate}
          xrayJsonTemplate={xrayJsonTemplate}
          saving={saving}
          onClashChange={setClashTemplate}
          onSingboxChange={setSingboxTemplate}
          onXrayJsonChange={setXrayJsonTemplate}
          onClear={() => {
            setClashTemplate("");
            setSingboxTemplate("");
            setXrayJsonTemplate("");
          }}
          onSubmit={(e) => void handleSaveTemplates(e)}
        />
      )}
    </section>
  );
}

export function SettingsSubPageTab({
  api,
  initialSettings,
  initialCoreSettings,
  initialPreviewHtml = null
}: {
  api: WaygateApiClient;
  initialSettings?: SubscriptionPageSettingsDTO | null;
  initialCoreSettings?: CoreSettingsDTO | null;
  initialPreviewHtml?: string | null;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const { form, setForm, loading } = useSubPageLoader(api, initialSettings);
  const [saving, setSaving] = useState(false);
  const [previewing, setPreviewing] = useState(false);
  const [resetting, setResetting] = useState(false);
  const [previewHtml, setPreviewHtml] = useState<string | null>(initialPreviewHtml);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  function toggleApp(appId: SubPageAppId) {
    setForm((prev) => {
      if (prev.enabled_apps.includes(appId)) {
        if (prev.enabled_apps.length <= 1) {
          return prev;
        }
        return {
          ...prev,
          enabled_apps: prev.enabled_apps.filter((id) => id !== appId)
        };
      }
      return {
        ...prev,
        enabled_apps: [...prev.enabled_apps, appId]
      };
    });
  }

  function insertVariable(token: string) {
    const el = textareaRef.current;
    if (!el || typeof el.selectionStart !== "number") {
      setForm((prev) => ({
        ...prev,
        custom_template_html: `${prev.custom_template_html}${token}`
      }));
      return;
    }
    const start = el.selectionStart;
    const end = el.selectionEnd;
    const nextCursor = start + token.length;
    setForm((prev) => ({
      ...prev,
      custom_template_html:
        prev.custom_template_html.slice(0, start) +
        token +
        prev.custom_template_html.slice(end)
    }));
    if (typeof requestAnimationFrame === "function") {
      requestAnimationFrame(() => {
        el.focus();
        el.setSelectionRange(nextCursor, nextCursor);
      });
    }
  }

  async function handleSave(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    try {
      setForm(await api.updateSubscriptionPageSettings(buildSubPagePayload(form)));
      toast.success(t("settings.subPage.saveSuccess"));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.subPage.saveError"));
    } finally {
      setSaving(false);
    }
  }

  async function handlePreview() {
    setPreviewing(true);
    try {
      setPreviewHtml((await api.previewSubscriptionPage(buildSubPagePayload(form))).html);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.subPage.previewError"));
    } finally {
      setPreviewing(false);
    }
  }

  async function handleReset() {
    setResetting(true);
    try {
      setForm(await api.resetSubscriptionPageSettings());
      setPreviewHtml(null);
      toast.success(t("settings.subPage.resetSuccess"));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.subPage.resetError"));
    } finally {
      setResetting(false);
    }
  }

  return (
    <div className="wg-ops-stack">
      <section className="wg-card wg-ops-card" aria-label={t("settings.subPage.title")}>
        <div className="wg-ops-card-header">
          <div className="wg-ops-card-head-main">
            <h3 className="wg-card-title">{t("settings.subPage.title")}</h3>
            <p className="wg-card-subtitle">{t("settings.subPage.subtitle")}</p>
          </div>
        </div>
        {loading ? (
          <div className="wg-empty">{t("common.loading")}</div>
        ) : (
          <form className="wg-form" onSubmit={(e) => void handleSave(e)}>
            <SubPageBrandingFields form={form} onChange={setForm} onToggleApp={toggleApp} />
            <SubPageTemplateEditor
              form={form}
              textareaRef={textareaRef}
              onChange={setForm}
              onInsertVariable={insertVariable}
            />
            <SubPageActionsRow
              saving={saving}
              previewing={previewing}
              resetting={resetting}
              onPreview={() => void handlePreview()}
              onReset={() => void handleReset()}
            />
          </form>
        )}
      </section>

      <SubPagePreviewCard previewHtml={previewHtml} onClose={() => setPreviewHtml(null)} />

      <ClientTemplatesSection api={api} initialCoreSettings={initialCoreSettings} />
    </div>
  );
}
