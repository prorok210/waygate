import { useEffect, useState, type FormEvent } from "react";
import { ApiError, type WaygateApiClient } from "../api/client";
import type { TelegramSettingsDTO } from "../api/types";
import { SendIcon } from "../components/Icons";
import { StatusBanners } from "../components/StatusBanners";
import { useI18n } from "../i18n";

function isCustomTelegramApiUrl(raw: string): boolean {
  const trimmed = raw.trim().replace(/\/+$/, "");
  if (!trimmed) {
    return false;
  }
  try {
    const parsed = new URL(trimmed);
    const normalizedPath = parsed.pathname.replace(/\/+$/, "");
    return (
      parsed.protocol !== "https:" ||
      parsed.hostname.toLowerCase() !== "api.telegram.org" ||
      (parsed.port !== "" && parsed.port !== "443") ||
      normalizedPath !== ""
    );
  } catch {
    return trimmed.toLowerCase() !== "api.telegram.org";
  }
}

function parseChatIdsInput(raw: string): { ids: number[]; valid: boolean } {
  const parts = raw
    .split(",")
    .map((p) => p.trim())
    .filter(Boolean);
  const ids: number[] = [];
  for (const part of parts) {
    if (!/^-?\d+$/.test(part)) {
      return { ids: [], valid: false };
    }
    const parsed = Number(part);
    if (!Number.isSafeInteger(parsed)) {
      return { ids: [], valid: false };
    }
    ids.push(parsed);
  }
  return { ids, valid: true };
}

function TelegramSettingsForm({
  enabled,
  tokenConfigured,
  botToken,
  clearToken,
  chatIdsText,
  apiBaseUrl,
  advancedOpen,
  saving,
  testing,
  onEnabledChange,
  onBotTokenChange,
  onClearTokenChange,
  onChatIdsChange,
  onApiBaseUrlChange,
  onAdvancedToggle,
  onSubmit,
  onSendTest
}: {
  enabled: boolean;
  tokenConfigured: boolean;
  botToken: string;
  clearToken: boolean;
  chatIdsText: string;
  apiBaseUrl: string;
  advancedOpen: boolean;
  saving: boolean;
  testing: boolean;
  onEnabledChange: (val: boolean) => void;
  onBotTokenChange: (val: string) => void;
  onClearTokenChange: (val: boolean) => void;
  onChatIdsChange: (val: string) => void;
  onApiBaseUrlChange: (val: string) => void;
  onAdvancedToggle: (open: boolean) => void;
  onSubmit: (event: FormEvent) => void;
  onSendTest: () => void;
}) {
  const { t } = useI18n();
  return (
    <form className="wg-form" onSubmit={onSubmit}>
      <label className="wg-checkbox">
        <input
          type="checkbox"
          checked={enabled}
          onChange={(e) => onEnabledChange(e.target.checked)}
        />
        {t("settings.telegram.enabledLabel")}
      </label>

      <div className="wg-field">
        <label htmlFor="wg-tg-token">{t("settings.telegram.botTokenLabel")}</label>
        <input
          id="wg-tg-token"
          className="wg-input wg-mono"
          type="password"
          autoComplete="new-password"
          disabled={clearToken}
          value={botToken}
          onChange={(e) => onBotTokenChange(e.target.value)}
          placeholder={t("settings.telegram.botTokenPlaceholder")}
        />
      </div>

      {tokenConfigured ? (
        <label className="wg-checkbox">
          <input
            type="checkbox"
            checked={clearToken}
            onChange={(e) => {
              onClearTokenChange(e.target.checked);
              if (e.target.checked) {
                onBotTokenChange("");
              }
            }}
          />
          {t("settings.telegram.clearTokenLabel")}
        </label>
      ) : null}

      <div className="wg-field">
        <label htmlFor="wg-tg-chats">{t("settings.telegram.allowedChatIdsLabel")}</label>
        <input
          id="wg-tg-chats"
          className="wg-input wg-mono"
          value={chatIdsText}
          onChange={(e) => onChatIdsChange(e.target.value)}
          placeholder={t("settings.telegram.allowedChatIdsPlaceholder")}
        />
      </div>

      <details
        className="wg-details"
        open={advancedOpen}
        onToggle={(e) => onAdvancedToggle(e.currentTarget.open)}
      >
        <summary className="wg-details-summary">
          {t("settings.telegram.advancedTitle")}
        </summary>
        <div className="wg-details-body">
          <div className="wg-field">
            <label htmlFor="wg-tg-api">{t("settings.telegram.apiBaseUrlLabel")}</label>
            <input
              id="wg-tg-api"
              className="wg-input wg-mono"
              value={apiBaseUrl}
              onChange={(e) => onApiBaseUrlChange(e.target.value)}
              placeholder={t("settings.telegram.apiBaseUrlPlaceholder")}
            />
            <span className="wg-field-hint">{t("settings.telegram.apiBaseUrlHint")}</span>
          </div>
        </div>
      </details>

      <div className="wg-btn-group">
        <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
          {saving ? t("common.saving") : t("common.save")}
        </button>
        <button type="button" className="wg-btn" disabled={testing} onClick={onSendTest}>
          <SendIcon size={14} />
          {testing ? t("settings.telegram.sendingTest") : t("settings.telegram.sendTest")}
        </button>
      </div>
    </form>
  );
}

function useTelegramState(
  api: WaygateApiClient,
  initialSettings?: TelegramSettingsDTO | null
) {
  const { t } = useI18n();
  const [enabled, setEnabled] = useState(initialSettings?.enabled ?? false);
  const [tokenConfigured, setTokenConfigured] = useState(
    initialSettings?.bot_token_configured ?? false
  );
  const [botToken, setBotToken] = useState("");
  const [clearToken, setClearToken] = useState(false);
  const [chatIdsText, setChatIdsText] = useState(
    initialSettings?.allowed_chat_ids.join(", ") ?? ""
  );
  const [apiBaseUrl, setApiBaseUrl] = useState(initialSettings?.api_base_url ?? "");
  const [advancedOpen, setAdvancedOpen] = useState(() =>
    isCustomTelegramApiUrl(initialSettings?.api_base_url ?? "")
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
        const res = await api.getTelegramSettings();
        if (!cancelled) {
          setEnabled(res.enabled);
          setTokenConfigured(res.bot_token_configured);
          setChatIdsText(res.allowed_chat_ids.join(", "));
          setApiBaseUrl(res.api_base_url);
          if (isCustomTelegramApiUrl(res.api_base_url)) {
            setAdvancedOpen(true);
          }
          setError(null);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : t("settings.telegram.loadError"));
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

  return {
    enabled,
    setEnabled,
    tokenConfigured,
    setTokenConfigured,
    botToken,
    setBotToken,
    clearToken,
    setClearToken,
    chatIdsText,
    setChatIdsText,
    apiBaseUrl,
    setApiBaseUrl,
    advancedOpen,
    setAdvancedOpen,
    loading,
    error,
    setError
  };
}

export function SettingsTelegramTab({
  api,
  initialSettings
}: {
  api: WaygateApiClient;
  initialSettings?: TelegramSettingsDTO | null;
}) {
  const { t } = useI18n();
  const st = useTelegramState(api, initialSettings);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    st.setError(null);
    setNotice(null);
    const parsedIds = parseChatIdsInput(st.chatIdsText);
    if (!parsedIds.valid) {
      st.setError(t("settings.telegram.allowedChatIdsError"));
      return;
    }
    setSaving(true);
    try {
      const updated = await api.updateTelegramSettings({
        enabled: st.enabled,
        bot_token: !st.clearToken && st.botToken.trim() ? st.botToken.trim() : undefined,
        clear_token: st.clearToken || undefined,
        allowed_chat_ids: parsedIds.ids,
        api_base_url: st.apiBaseUrl.trim()
      });
      st.setEnabled(updated.enabled);
      st.setTokenConfigured(updated.bot_token_configured);
      st.setChatIdsText(updated.allowed_chat_ids.join(", "));
      st.setApiBaseUrl(updated.api_base_url);
      st.setBotToken("");
      st.setClearToken(false);
      setNotice(t("settings.telegram.saveSuccess"));
    } catch (err) {
      st.setError(err instanceof Error ? err.message : t("settings.telegram.saveError"));
    } finally {
      setSaving(false);
    }
  }

  async function handleSendTest() {
    setTesting(true);
    st.setError(null);
    setNotice(null);
    try {
      const res = await api.sendTestNotification();
      setNotice(t("settings.telegram.testSent", { count: res.sent_to }));
    } catch (err) {
      if (err instanceof ApiError && err.status === 503 && err.message === "HTTP 503") {
        st.setError(t("settings.telegram.testDisabledError"));
      } else {
        st.setError(
          err instanceof Error ? err.message : t("settings.telegram.testDisabledError")
        );
      }
    } finally {
      setTesting(false);
    }
  }

  return (
    <div className="wg-form">
      <StatusBanners
        error={st.error}
        notice={notice}
        onDismissError={() => st.setError(null)}
        onDismissNotice={() => setNotice(null)}
      />
      <section className="wg-card" aria-label={t("settings.telegram.title")}>
        <div className="wg-card-header">
          <div>
            <h3 className="wg-card-title">{t("settings.telegram.title")}</h3>
            <p className="wg-card-subtitle">{t("settings.telegram.subtitle")}</p>
          </div>
          <span className={`wg-badge ${st.tokenConfigured ? "wg-badge-ok" : "wg-badge-warn"}`}>
            {st.tokenConfigured
              ? t("settings.telegram.tokenConfigured")
              : t("settings.telegram.tokenNotConfigured")}
          </span>
        </div>
        {st.loading ? (
          <div className="wg-empty">{t("common.loading")}</div>
        ) : (
          <TelegramSettingsForm
            enabled={st.enabled}
            tokenConfigured={st.tokenConfigured}
            botToken={st.botToken}
            clearToken={st.clearToken}
            chatIdsText={st.chatIdsText}
            apiBaseUrl={st.apiBaseUrl}
            advancedOpen={st.advancedOpen}
            saving={saving}
            testing={testing}
            onEnabledChange={st.setEnabled}
            onBotTokenChange={st.setBotToken}
            onClearTokenChange={st.setClearToken}
            onChatIdsChange={st.setChatIdsText}
            onApiBaseUrlChange={st.setApiBaseUrl}
            onAdvancedToggle={st.setAdvancedOpen}
            onSubmit={(e) => void handleSubmit(e)}
            onSendTest={() => void handleSendTest()}
          />
        )}
      </section>
    </div>
  );
}
