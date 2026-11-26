import { useEffect, useRef, useState, type FormEvent, type RefObject } from "react";
import type { WaygateApiClient } from "../api/client";
import type { SubscriptionPageSettingsDTO } from "../api/types";
import { EyeIcon, UndoIcon } from "../components/Icons";
import { StatusBanners } from "../components/StatusBanners";
import { useI18n } from "../i18n";

const SUPPORTED_APPS: Array<{ id: string; label: string }> = [
  { id: "happ", label: "Happ" },
  { id: "v2rayng", label: "v2rayNG" },
  { id: "hiddify", label: "Hiddify" },
  { id: "streisand", label: "Streisand" },
  { id: "shadowrocket", label: "Shadowrocket" },
  { id: "clash", label: "Clash / Mihomo" }
];

const TEMPLATE_VARIABLES = [
  "{{.Title}}",
  "{{.Username}}",
  "{{.SubscriptionName}}",
  "{{.TrafficSummary}}",
  "{{.ExpirySummary}}",
  "{{.SubscriptionURL}}",
  "{{.QRSVG}}"
];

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
  onToggleApp: (appId: string) => void;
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
          <select
            id="wg-sp-lang"
            className="wg-select"
            value={form.default_lang}
            onChange={(e) =>
              onChange({ ...form, default_lang: e.target.value as "en" | "ru" })
            }
          >
            <option value="en">English</option>
            <option value="ru">Русский</option>
          </select>
        </div>
        <div className="wg-field">
          <label htmlFor="wg-sp-theme">{t("settings.subPage.defaultTheme")}</label>
          <select
            id="wg-sp-theme"
            className="wg-select"
            value={form.default_theme}
            onChange={(e) =>
              onChange({
                ...form,
                default_theme: e.target.value as "system" | "dark" | "light"
              })
            }
          >
            <option value="system">{t("settings.subPage.themeSystem")}</option>
            <option value="dark">{t("settings.subPage.themeDark")}</option>
            <option value="light">{t("settings.subPage.themeLight")}</option>
          </select>
        </div>
      </div>

      <div className="wg-field">
        <label>{t("settings.subPage.enabledApps")}</label>
        <div className="wg-btn-group">
          {SUPPORTED_APPS.map((app) => (
            <label key={app.id} className="wg-checkbox wg-chip-check">
              <input
                type="checkbox"
                checked={form.enabled_apps.includes(app.id)}
                onChange={() => onToggleApp(app.id)}
              />
              {app.label}
            </label>
          ))}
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
    <>
      <label className="wg-checkbox">
        <input
          type="checkbox"
          checked={form.custom_template_enabled}
          onChange={(e) => onChange({ ...form, custom_template_enabled: e.target.checked })}
        />
        {t("settings.subPage.customTemplateToggle")}
      </label>

      <div className="wg-field">
        <div className="wg-small wg-muted" style={{ marginBottom: 4 }}>
          {t("settings.subPage.customTemplateHint")}
        </div>
        <div className="wg-kv" style={{ marginBottom: 6 }}>
          {TEMPLATE_VARIABLES.map((varName) => (
            <button
              key={varName}
              type="button"
              className="wg-btn wg-btn-sm wg-mono"
              onClick={() => onInsertVariable(varName)}
            >
              {varName}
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
    </>
  );
}

function useSubPageLoader(
  api: WaygateApiClient,
  initialSettings?: SubscriptionPageSettingsDTO | null
) {
  const { t } = useI18n();
  const [form, setForm] = useState<SubscriptionPageSettingsDTO>(
    initialSettings ?? emptySubPageSettings()
  );
  const [loading, setLoading] = useState(!initialSettings);
  const [error, setError] = useState<string | null>(null);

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
          setError(null);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : t("settings.subPage.loadError"));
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
  }, [api, initialSettings, t]);

  return { form, setForm, loading, error, setError };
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
    <section className="wg-card" aria-label={t("settings.subPage.previewTitle")}>
      <div className="wg-card-header">
        <h3 className="wg-card-title">{t("settings.subPage.previewTitle")}</h3>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onClose}>
          {t("common.close")}
        </button>
      </div>
      <iframe
        className="wg-preview-frame"
        sandbox=""
        srcDoc={previewHtml}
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
    <div className="wg-btn-group">
      <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
        {saving ? t("common.saving") : t("common.save")}
      </button>
      <button type="button" className="wg-btn" disabled={previewing} onClick={onPreview}>
        <EyeIcon size={14} />
        {previewing ? t("settings.subPage.previewing") : t("settings.subPage.previewBtn")}
      </button>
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
    custom_template_html: form.custom_template_html
  };
}

export function SettingsSubPageTab({
  api,
  initialSettings,
  initialPreviewHtml = null
}: {
  api: WaygateApiClient;
  initialSettings?: SubscriptionPageSettingsDTO | null;
  initialPreviewHtml?: string | null;
}) {
  const { t } = useI18n();
  const { form, setForm, loading, error, setError } = useSubPageLoader(api, initialSettings);
  const [saving, setSaving] = useState(false);
  const [previewing, setPreviewing] = useState(false);
  const [resetting, setResetting] = useState(false);
  const [previewHtml, setPreviewHtml] = useState<string | null>(initialPreviewHtml);
  const [notice, setNotice] = useState<string | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  function toggleApp(appId: string) {
    setForm((prev) => ({
      ...prev,
      enabled_apps: prev.enabled_apps.includes(appId)
        ? prev.enabled_apps.filter((id) => id !== appId)
        : [...prev.enabled_apps, appId]
    }));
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
    setForm((prev) => ({
      ...prev,
      custom_template_html:
        prev.custom_template_html.slice(0, start) +
        token +
        prev.custom_template_html.slice(end)
    }));
  }

  async function handleSave(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError(null);
    setNotice(null);
    try {
      setForm(await api.updateSubscriptionPageSettings(buildSubPagePayload(form)));
      setNotice(t("settings.subPage.saveSuccess"));
    } catch (err) {
      setError(err instanceof Error ? err.message : t("settings.subPage.saveError"));
    } finally {
      setSaving(false);
    }
  }

  async function handlePreview() {
    setPreviewing(true);
    setError(null);
    try {
      setPreviewHtml((await api.previewSubscriptionPage(buildSubPagePayload(form))).html);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("settings.subPage.previewError"));
    } finally {
      setPreviewing(false);
    }
  }

  async function handleReset() {
    setResetting(true);
    setError(null);
    setNotice(null);
    try {
      setForm(await api.resetSubscriptionPageSettings());
      setPreviewHtml(null);
      setNotice(t("settings.subPage.resetSuccess"));
    } catch (err) {
      setError(err instanceof Error ? err.message : t("settings.subPage.resetError"));
    } finally {
      setResetting(false);
    }
  }

  return (
    <div className="wg-form">
      <StatusBanners
        error={error}
        notice={notice}
        onDismissError={() => setError(null)}
        onDismissNotice={() => setNotice(null)}
      />

      <section className="wg-card" aria-label={t("settings.subPage.title")}>
        <div className="wg-card-header">
          <div>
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
    </div>
  );
}
