import { useEffect, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { CoreSettingsDTO, GeneralSettingsDTO, HealthResponse } from "../api/types";
import { AlertIcon, ShieldIcon } from "../components/Icons";
import { Select } from "../components/Select";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import { parseProfileUpdateHours, submitGeneralSettingsForm } from "./settingsHelpers";

const DEFAULT_CORE_DEFAULTS: CoreSettingsDTO = {
  default_fingerprint: "firefox",
  xhttp_path: "/xhttp",
  xhttp_mode: "stream-one",
  x_padding_bytes: "100-1000",
  clash_template: "",
  singbox_template: "",
  xray_json_template: ""
};

const CORE_FINGERPRINT_OPTIONS = [
  { value: "firefox", label: "firefox" },
  { value: "chrome", label: "chrome" },
  { value: "safari", label: "safari" },
  { value: "ios", label: "ios" },
  { value: "android", label: "android" },
  { value: "edge", label: "edge" },
  { value: "random", label: "random" },
  { value: "randomized", label: "randomized" }
];

const CORE_XHTTP_MODE_OPTIONS = [
  { value: "stream-one", label: "stream-one" },
  { value: "auto", label: "auto" },
  { value: "packet-up", label: "packet-up" },
  { value: "stream-up", label: "stream-up" },
  { value: "multi", label: "multi" }
];

function SubBaseUrlBanner({
  form,
  savedSubBaseUrl
}: {
  form: GeneralSettingsDTO;
  savedSubBaseUrl: string;
}) {
  const { t } = useI18n();
  const trimmedSubBaseUrl = form.sub_base_url.trim();
  const isExplicitPlaceholder =
    form.sub_base_url_placeholder &&
    trimmedSubBaseUrl !== "" &&
    trimmedSubBaseUrl === savedSubBaseUrl.trim();
  const isAutoDetectMode = trimmedSubBaseUrl === "";

  if (isExplicitPlaceholder) {
    return (
      <div className="wg-banner wg-banner-warn" role="status">
        <div className="wg-banner-content">
          <AlertIcon size={16} />
          <span>{t("settings.general.subBaseUrlWarn")}</span>
        </div>
      </div>
    );
  }
  if (isAutoDetectMode) {
    return (
      <div className="wg-banner wg-banner-info" role="status">
        <div className="wg-banner-content">
          <AlertIcon size={16} />
          <span>{t("settings.general.subBaseUrlAutoInfo")}</span>
        </div>
      </div>
    );
  }
  return null;
}

function GeneralSettingsForm({
  form,
  hoursText,
  savedSubBaseUrl,
  saving,
  onChange,
  onHoursTextChange,
  onSubmit
}: {
  form: GeneralSettingsDTO;
  hoursText: string;
  savedSubBaseUrl: string;
  saving: boolean;
  onChange: (next: GeneralSettingsDTO) => void;
  onHoursTextChange: (val: string) => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  const currentHttpsOrigin =
    typeof window !== "undefined" && window.location?.protocol === "https:"
      ? window.location.origin
      : "";

  return (
    <form className="wg-form" onSubmit={onSubmit}>
      <SubBaseUrlBanner form={form} savedSubBaseUrl={savedSubBaseUrl} />

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-gen-title">{t("settings.general.profileTitle")}</label>
          <input
            id="wg-gen-title"
            className="wg-input"
            required
            maxLength={128}
            value={form.profile_title}
            onChange={(e) => onChange({ ...form, profile_title: e.target.value })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-gen-hours">{t("settings.general.profileUpdateHours")}</label>
          <input
            id="wg-gen-hours"
            className="wg-input wg-mono"
            type="number"
            min={1}
            max={720}
            step={1}
            required
            value={hoursText}
            onChange={(e) => onHoursTextChange(e.target.value)}
          />
        </div>
      </div>

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-gen-url">{t("settings.general.subBaseUrl")}</label>
          <div className="wg-field-inline">
            <input
              id="wg-gen-url"
              className="wg-input wg-mono"
              value={form.sub_base_url}
              onChange={(e) => onChange({ ...form, sub_base_url: e.target.value })}
              placeholder={t("settings.general.subBaseUrlPlaceholder")}
            />
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={!currentHttpsOrigin}
              title={
                currentHttpsOrigin
                  ? currentHttpsOrigin
                  : t("settings.general.useCurrentOriginHint")
              }
              onClick={() => {
                if (currentHttpsOrigin) {
                  onChange({ ...form, sub_base_url: currentHttpsOrigin });
                }
              }}
            >
              {t("settings.general.useCurrentOrigin")}
            </button>
          </div>
          <span className="wg-field-hint">{t("settings.general.subBaseUrlHint")}</span>
        </div>
        <div className="wg-field">
          <label htmlFor="wg-gen-prefix">{t("settings.general.subPrefix")}</label>
          <input
            id="wg-gen-prefix"
            className="wg-input wg-mono"
            required
            maxLength={128}
            value={form.sub_prefix}
            onChange={(e) => onChange({ ...form, sub_prefix: e.target.value })}
          />
        </div>
      </div>

      <div className="wg-ops-form-footer">
        <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
          {saving ? t("common.saving") : t("common.save")}
        </button>
      </div>
    </form>
  );
}

function RuntimeStatusCard({ health }: { health: HealthResponse }) {
  const { t } = useI18n();

  return (
    <section
      className="wg-card wg-ops-card"
      aria-label={t("settings.general.runtimeInfoTitle")}
    >
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <h3 className="wg-card-title wg-title-with-icon">
            <ShieldIcon size={16} />
            {t("settings.general.runtimeInfoTitle")}
          </h3>
          <p className="wg-card-subtitle">{t("settings.general.runtimeSubtitle")}</p>
        </div>
        <span className="wg-ops-pill wg-ops-pill-healthy">
          <span className="wg-ops-pill-dot" aria-hidden="true" />
          {health.status || t("common.ok")}
        </span>
      </div>

      <div className="wg-ops-runtime-grid">
        <div className="wg-ops-runtime-tile">
          <div className="wg-ops-runtime-head">
            <span className="wg-ops-runtime-label">{t("settings.general.versionLabel")}</span>
            <span className="wg-small wg-muted wg-mono">
              {t("settings.general.commitLabel")}
            </span>
          </div>
          <div className="wg-ops-runtime-value wg-mono">
            {health.version}{" "}
            <span className="wg-small wg-muted">({health.commit || "—"})</span>
          </div>
        </div>

        <div className="wg-ops-runtime-tile">
          <div className="wg-ops-runtime-head">
            <span className="wg-ops-runtime-label">SQLite WAL</span>
            <span className="wg-ops-pill wg-ops-pill-healthy">
              <span className="wg-ops-pill-dot" aria-hidden="true" />
              {t("common.active")}
            </span>
          </div>
          <div className="wg-ops-runtime-value">
            {t("settings.general.runtimeSqliteValue")}
          </div>
        </div>

        <div className="wg-ops-runtime-tile">
          <div className="wg-ops-runtime-head">
            <span className="wg-ops-runtime-label">
              {t("settings.general.runtimeSubListenerLabel")}
            </span>
            <span className="wg-ops-pill wg-ops-pill-info">
              <span className="wg-ops-pill-dot" aria-hidden="true" />
              {t("settings.general.runtimeIsolatedBadge")}
            </span>
          </div>
          <div className="wg-ops-runtime-value">
            {t("settings.general.runtimeSubListenerValue")}
          </div>
        </div>

        <div className="wg-ops-runtime-tile">
          <div className="wg-ops-runtime-head">
            <span className="wg-ops-runtime-label">
              {t("settings.general.runtimeAdminSecLabel")}
            </span>
            <span className="wg-ops-pill wg-ops-pill-accent">
              {health.web_embedded ? "Web UI" : "API"}
            </span>
          </div>
          <div className="wg-ops-runtime-value">
            {t("settings.general.runtimeAdminSecValue")}
          </div>
        </div>
      </div>
    </section>
  );
}

function GlobalCoreDefaultsForm({
  form,
  saving,
  onChange,
  onSubmit
}: {
  form: CoreSettingsDTO;
  saving: boolean;
  onChange: (next: CoreSettingsDTO) => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  const isChrome = form.default_fingerprint.trim().toLowerCase() === "chrome";

  return (
    <form className="wg-form" onSubmit={onSubmit}>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-core-def-fingerprint">
            {t("settings.coreDefaults.defaultFingerprint")}
          </label>
          <Select
            id="wg-core-def-fingerprint"
            value={form.default_fingerprint || "firefox"}
            options={CORE_FINGERPRINT_OPTIONS}
            onChange={(val) => onChange({ ...form, default_fingerprint: val })}
          />
          <span className="wg-field-hint">{t("settings.coreDefaults.fingerprintHint")}</span>
        </div>

        <div className="wg-field">
          <label htmlFor="wg-core-def-xhttp-mode">
            {t("settings.coreDefaults.xhttpMode")}
          </label>
          <Select
            id="wg-core-def-xhttp-mode"
            value={form.xhttp_mode || "stream-one"}
            options={CORE_XHTTP_MODE_OPTIONS}
            onChange={(val) => onChange({ ...form, xhttp_mode: val })}
          />
        </div>
      </div>

      {isChrome ? (
        <div id="wg-core-def-chrome-warn" className="wg-banner wg-banner-warn" role="alert">
          <div className="wg-banner-content">
            <AlertIcon size={16} />
            <div>
              <strong>{t("settings.coreDefaults.chromeWarningTitle")}:</strong>{" "}
              <span>{t("settings.coreDefaults.chromeWarningBody")}</span>
            </div>
          </div>
        </div>
      ) : null}

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-core-def-xhttp-path">
            {t("settings.coreDefaults.xhttpPath")}
          </label>
          <input
            id="wg-core-def-xhttp-path"
            className="wg-input wg-mono"
            value={form.xhttp_path}
            onChange={(e) => onChange({ ...form, xhttp_path: e.target.value })}
            placeholder="/xhttp"
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-def-xpadding">
            {t("settings.coreDefaults.xPaddingBytes")}
          </label>
          <input
            id="wg-core-def-xpadding"
            className="wg-input wg-mono"
            value={form.x_padding_bytes}
            onChange={(e) => onChange({ ...form, x_padding_bytes: e.target.value })}
            placeholder="100-1000"
          />
        </div>
      </div>

      <div className="wg-form-actions">
        <button
          id="wg-core-defaults-save"
          type="submit"
          className="wg-btn wg-btn-primary"
          disabled={saving}
        >
          {saving ? t("common.saving") : t("settings.coreDefaults.saveBtn")}
        </button>
      </div>
    </form>
  );
}

function GlobalCoreDefaultsCard({
  api,
  initialCoreSettings
}: {
  api: WaygateApiClient;
  initialCoreSettings?: CoreSettingsDTO | null;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const canLoadCoreSettings = typeof api.getCoreSettings === "function";
  const [form, setForm] = useState<CoreSettingsDTO>(
    initialCoreSettings ?? DEFAULT_CORE_DEFAULTS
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
          setForm({
            ...DEFAULT_CORE_DEFAULTS,
            ...res,
            default_fingerprint: res.default_fingerprint || "firefox"
          });
          toast.dismiss("settings-core-defaults-load");
        }
      } catch (err) {
        if (!cancelled) {
          toast.error(
            err instanceof Error ? err.message : t("settings.coreDefaults.loadError"),
            { id: "settings-core-defaults-load" }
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

  async function handleSaveDefaults(event: FormEvent) {
    event.preventDefault();
    if (typeof api.updateCoreSettings !== "function") {
      return;
    }
    setSaving(true);
    try {
      const updated = await api.updateCoreSettings({
        default_fingerprint: form.default_fingerprint || "firefox",
        xhttp_path: form.xhttp_path.trim(),
        xhttp_mode: form.xhttp_mode || "stream-one",
        x_padding_bytes: form.x_padding_bytes.trim()
      });
      setForm({
        ...DEFAULT_CORE_DEFAULTS,
        ...updated,
        default_fingerprint: updated.default_fingerprint || "firefox"
      });
      toast.success(t("settings.coreDefaults.saveSuccess"));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.coreDefaults.saveError"));
    } finally {
      setSaving(false);
    }
  }

  return (
    <section className="wg-card wg-ops-card" aria-label={t("settings.coreDefaults.title")}>
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <h3 className="wg-card-title">{t("settings.coreDefaults.title")}</h3>
          <p className="wg-card-subtitle">{t("settings.coreDefaults.subtitle")}</p>
        </div>
      </div>

      {loading ? (
        <div className="wg-empty">{t("common.loading")}</div>
      ) : (
        <GlobalCoreDefaultsForm
          form={form}
          saving={saving}
          onChange={setForm}
          onSubmit={(e) => void handleSaveDefaults(e)}
        />
      )}
    </section>
  );
}

export function SettingsGeneralTab({
  api,
  health,
  initialSettings,
  initialCoreSettings
}: {
  api: WaygateApiClient;
  health: HealthResponse | null;
  initialSettings?: GeneralSettingsDTO | null;
  initialCoreSettings?: CoreSettingsDTO | null;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const [form, setForm] = useState<GeneralSettingsDTO>(
    initialSettings ?? {
      profile_title: "Waygate",
      profile_update_hours: 12,
      sub_base_url: "",
      sub_base_url_placeholder: false,
      sub_prefix: ""
    }
  );
  const [hoursText, setHoursText] = useState(
    String(initialSettings?.profile_update_hours ?? 12)
  );
  const [savedSubBaseUrl, setSavedSubBaseUrl] = useState(initialSettings?.sub_base_url ?? "");
  const [loading, setLoading] = useState(!initialSettings);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (initialSettings) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const res = await api.getGeneralSettings();
        if (!cancelled) {
          setForm(res);
          setHoursText(String(res.profile_update_hours));
          setSavedSubBaseUrl(res.sub_base_url);
          toast.dismiss("settings-general-load");
        }
      } catch (err) {
        if (!cancelled) {
          toast.error(err instanceof Error ? err.message : t("settings.general.loadError"), {
            id: "settings-general-load"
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

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    if (parseProfileUpdateHours(hoursText) === null) {
      toast.error(t("settings.general.profileUpdateHoursError"));
      return;
    }
    setSaving(true);
    try {
      const result = await submitGeneralSettingsForm(api, form, hoursText, t);
      if (!result.ok) {
        toast.error(result.error);
        return;
      }
      setForm(result.updated);
      setHoursText(String(result.updated.profile_update_hours));
      setSavedSubBaseUrl(result.updated.sub_base_url);
      toast.success(t("settings.general.saveSuccess"));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.general.saveError"));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="wg-ops-stack">
      <section className="wg-card wg-ops-card" aria-label={t("settings.general.title")}>
        <div className="wg-ops-card-header">
          <div className="wg-ops-card-head-main">
            <h3 className="wg-card-title">{t("settings.general.title")}</h3>
            <p className="wg-card-subtitle">{t("settings.general.subtitle")}</p>
          </div>
        </div>
        {loading ? (
          <div className="wg-empty">{t("common.loading")}</div>
        ) : (
          <GeneralSettingsForm
            form={form}
            hoursText={hoursText}
            savedSubBaseUrl={savedSubBaseUrl}
            saving={saving}
            onChange={setForm}
            onHoursTextChange={setHoursText}
            onSubmit={(e) => void handleSubmit(e)}
          />
        )}
      </section>

      <GlobalCoreDefaultsCard api={api} initialCoreSettings={initialCoreSettings} />

      {health ? <RuntimeStatusCard health={health} /> : null}
    </div>
  );
}
