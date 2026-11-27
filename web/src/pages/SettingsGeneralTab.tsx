import { useEffect, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { GeneralSettingsDTO, HealthResponse } from "../api/types";
import { AlertIcon } from "../components/Icons";
import { StatusBanners } from "../components/StatusBanners";
import { useI18n } from "../i18n";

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
            className="wg-input"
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

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-gen-relay">{t("settings.general.defaultRelayLabel")}</label>
          <input
            id="wg-gen-relay"
            className="wg-input"
            required
            maxLength={64}
            value={form.default_relay_label}
            onChange={(e) => onChange({ ...form, default_relay_label: e.target.value })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-gen-exit">{t("settings.general.defaultExitLabel")}</label>
          <input
            id="wg-gen-exit"
            className="wg-input"
            required
            maxLength={64}
            value={form.default_exit_label}
            onChange={(e) => onChange({ ...form, default_exit_label: e.target.value })}
          />
        </div>
      </div>

      <div>
        <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
          {saving ? t("common.saving") : t("common.save")}
        </button>
      </div>
    </form>
  );
}

export function SettingsGeneralTab({
  api,
  health,
  initialSettings
}: {
  api: WaygateApiClient;
  health: HealthResponse | null;
  initialSettings?: GeneralSettingsDTO | null;
}) {
  const { t } = useI18n();
  const [form, setForm] = useState<GeneralSettingsDTO>(
    initialSettings ?? {
      profile_title: "Waygate",
      profile_update_hours: 12,
      sub_base_url: "",
      sub_base_url_placeholder: false,
      sub_prefix: "",
      default_relay_label: "Relay",
      default_exit_label: "Exit"
    }
  );
  const [hoursText, setHoursText] = useState(
    String(initialSettings?.profile_update_hours ?? 12)
  );
  const [savedSubBaseUrl, setSavedSubBaseUrl] = useState(initialSettings?.sub_base_url ?? "");
  const [loading, setLoading] = useState(!initialSettings);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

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
          setError(null);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : t("settings.general.loadError"));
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

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError(null);
    setNotice(null);
    try {
      const parsedHours = Number(hoursText.trim());
      const updated = await api.updateGeneralSettings({
        profile_title: form.profile_title.trim(),
        profile_update_hours:
          Number.isInteger(parsedHours) && parsedHours >= 1 && parsedHours <= 720
            ? parsedHours
            : 12,
        sub_base_url: form.sub_base_url.trim(),
        sub_prefix: form.sub_prefix.trim(),
        default_relay_label: form.default_relay_label.trim(),
        default_exit_label: form.default_exit_label.trim()
      });
      setForm(updated);
      setHoursText(String(updated.profile_update_hours));
      setSavedSubBaseUrl(updated.sub_base_url);
      setNotice(t("settings.general.saveSuccess"));
    } catch (err) {
      setError(err instanceof Error ? err.message : t("settings.general.saveError"));
    } finally {
      setSaving(false);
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

      <section className="wg-card" aria-label={t("settings.general.title")}>
        <div className="wg-card-header">
          <div>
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

      {health ? (
        <section className="wg-card" aria-label={t("settings.general.runtimeInfoTitle")}>
          <h3 className="wg-card-title" style={{ marginBottom: 10 }}>
            {t("settings.general.runtimeInfoTitle")}
          </h3>
          <div className="wg-kv">
            <span className="wg-badge">
              {t("settings.general.versionLabel")}:{" "}
              <strong className="wg-mono">{health.version}</strong>
            </span>
            <span className="wg-badge">
              {t("settings.general.commitLabel")}:{" "}
              <strong className="wg-mono">{health.commit}</strong>
            </span>
          </div>
        </section>
      ) : null}
    </div>
  );
}
