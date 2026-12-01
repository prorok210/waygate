import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { queryKeys, settingsApi } from '../../api/queries';
import type { TelegramSettingsDTO, UpdateTelegramSettingsRequest } from '../../api/types';
import {
  Button,
  FormField,
  InlineAlertBanner,
  SecretInput,
  Skeleton,
  StatusBadge,
  TextInput,
  useToast,
} from '../../components/ui';
import { CloseIcon, Plus } from '../../components/icons';
import { parseChatIdInput } from './settingsUtils';

export interface TelegramSettingsTabProps {
  onDirtyChange: (dirty: boolean) => void;
}

interface TelegramBaseline {
  enabled: boolean;
  allowed_chat_ids: number[];
  api_base_url: string;
}

const DEFAULT_TELEGRAM_BASELINE: TelegramBaseline = {
  enabled: false,
  allowed_chat_ids: [],
  api_base_url: 'https://api.telegram.org',
};

function toBaseline(dto: TelegramSettingsDTO): TelegramBaseline {
  return {
    enabled: dto.enabled,
    allowed_chat_ids: [...dto.allowed_chat_ids],
    api_base_url: dto.api_base_url,
  };
}

function areNumberArraysEqual(a: readonly number[], b: readonly number[]): boolean {
  if (a.length !== b.length) return false;
  return a.every((val, idx) => val === b[idx]);
}

function validateApiBaseUrl(raw: string): string | null {
  const trimmed = raw.trim();
  if (trimmed.length === 0) return null;
  if (trimmed.length > 2048) {
    return 'API base URL must not exceed 2,048 characters.';
  }
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') {
      return 'API base URL must use https:// (or http:// for loopback test endpoints).';
    }
    if ((parsed.pathname && parsed.pathname !== '/') || parsed.search || parsed.hash) {
      return 'Provide scheme and host only (no path, query, or fragment).';
    }
  } catch {
    return 'Enter a valid Telegram API origin such as https://api.telegram.org.';
  }
  return null;
}

export function TelegramSettingsTab({ onDirtyChange }: TelegramSettingsTabProps) {
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const telegramQuery = useQuery({
    queryKey: queryKeys.settings.telegram(),
    queryFn: settingsApi.getTelegram,
  });

  const baseline = useMemo(
    () => (telegramQuery.data ? toBaseline(telegramQuery.data) : null),
    [telegramQuery.data],
  );

  const [draft, setDraft] = useState<TelegramBaseline | null>(null);
  const [botToken, setBotToken] = useState('');
  const [clearToken, setClearToken] = useState(false);
  const [chatIdDraft, setChatIdDraft] = useState('');

  const [chatIdError, setChatIdError] = useState<string | null>(null);
  const [formError, setFormError] = useState<{ code?: string; message: string } | null>(null);
  const [apiBaseUrlError, setApiBaseUrlError] = useState<string | undefined>(undefined);
  const [notifyFeedback, setNotifyFeedback] = useState<{
    severity: 'warning' | 'error';
    code?: string;
    message: string;
    retryAfterSec?: number | null;
  } | null>(null);

  const activeForm = draft ?? baseline ?? DEFAULT_TELEGRAM_BASELINE;

  const isDirty = Boolean(
    baseline &&
    ((draft &&
      (draft.enabled !== baseline.enabled ||
        !areNumberArraysEqual(draft.allowed_chat_ids, baseline.allowed_chat_ids) ||
        draft.api_base_url !== baseline.api_base_url)) ||
      botToken.trim().length > 0 ||
      clearToken),
  );

  useEffect(() => {
    onDirtyChange(isDirty);
  }, [isDirty, onDirtyChange]);

  const updateDraft = <K extends keyof TelegramBaseline>(key: K, value: TelegramBaseline[K]) => {
    setDraft((prev) => ({ ...(prev ?? baseline ?? DEFAULT_TELEGRAM_BASELINE), [key]: value }));
  };

  const resetAllDrafts = () => {
    setDraft(null);
    setBotToken('');
    setClearToken(false);
    setChatIdDraft('');
    setChatIdError(null);
    setApiBaseUrlError(undefined);
    setFormError(null);
  };

  const saveMutation = useMutation({
    mutationFn: (payload: UpdateTelegramSettingsRequest) => settingsApi.updateTelegram(payload),
    onSuccess: (updated) => {
      queryClient.setQueryData(queryKeys.settings.telegram(), updated);
      resetAllDrafts();
      toast({
        severity: 'success',
        title: 'Telegram settings saved',
        description: updated.enabled
          ? 'Telegram bot alerting is active.'
          : 'Telegram bot alerting is disabled.',
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setFormError({ code: err.code, message: err.error });
      } else {
        setFormError({
          message: err instanceof Error ? err.message : 'Unable to save Telegram settings.',
        });
      }
    },
  });

  const testNotifyMutation = useMutation({
    mutationFn: settingsApi.testNotify,
    onSuccess: (res) => {
      setNotifyFeedback(null);
      toast({
        severity: 'success',
        title: 'Test notification sent',
        description: `Sent test message to ${res.sent_to} chat(s).`,
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setNotifyFeedback({
          severity: err.status === 503 ? 'warning' : 'error',
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
        return;
      }
      setNotifyFeedback({
        severity: 'error',
        message: err instanceof Error ? err.message : 'Failed to send test notification.',
      });
    },
  });

  const handleAddChatId = () => {
    const { value, error } = parseChatIdInput(chatIdDraft);
    if (error || value === null) {
      setChatIdError(error ?? 'Invalid chat ID.');
      return;
    }
    if (activeForm.allowed_chat_ids.includes(value)) {
      setChatIdError(`Chat ID ${value} is already in the list.`);
      return;
    }
    updateDraft('allowed_chat_ids', [...activeForm.allowed_chat_ids, value]);
    setChatIdDraft('');
    setChatIdError(null);
  };

  const handleRemoveChatId = (idToRemove: number) => {
    updateDraft(
      'allowed_chat_ids',
      activeForm.allowed_chat_ids.filter((id) => id !== idToRemove),
    );
  };

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const urlError = validateApiBaseUrl(activeForm.api_base_url);
    setApiBaseUrlError(urlError ?? undefined);
    if (urlError) return;

    const trimmedToken = botToken.trim();
    const tokenConfigured = Boolean(telegramQuery.data?.bot_token_configured);
    const hasEffectiveToken = clearToken ? false : trimmedToken.length > 0 || tokenConfigured;

    if (activeForm.enabled && !hasEffectiveToken) {
      setFormError({
        message: 'Provide a Telegram bot token before enabling notifications.',
      });
      return;
    }

    if (activeForm.enabled && activeForm.allowed_chat_ids.length === 0) {
      setFormError({
        message: 'Add at least one allowed chat ID before enabling notifications.',
      });
      return;
    }

    setFormError(null);
    const payload: UpdateTelegramSettingsRequest = {
      enabled: activeForm.enabled,
      allowed_chat_ids: activeForm.allowed_chat_ids,
      api_base_url: activeForm.api_base_url.trim(),
      ...(clearToken ? { clear_token: true } : trimmedToken.length > 0 ? { bot_token: trimmedToken } : {}),
    };

    saveMutation.mutate(payload);
  };

  if (telegramQuery.isLoading && !telegramQuery.data) {
    return (
      <div className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5">
        <Skeleton variant="text" width="220px" />
        <Skeleton variant="row" />
        <Skeleton variant="row" />
      </div>
    );
  }

  if (telegramQuery.error && !telegramQuery.data) {
    return (
      <InlineAlertBanner
        severity="error"
        code={telegramQuery.error instanceof ApiError ? telegramQuery.error.code : undefined}
        message={
          telegramQuery.error instanceof ApiError
            ? telegramQuery.error.error
            : 'Failed to load Telegram settings.'
        }
        action={{ label: 'Retry', onClick: () => void telegramQuery.refetch() }}
      />
    );
  }

  const tokenConfigured = Boolean(telegramQuery.data?.bot_token_configured);

  return (
    <form onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
      {formError ? (
        <InlineAlertBanner severity="error" code={formError.code} message={formError.message} />
      ) : null}

      {notifyFeedback ? (
        <InlineAlertBanner
          severity={notifyFeedback.severity}
          code={notifyFeedback.code}
          message={notifyFeedback.message}
          retryAfterSec={notifyFeedback.retryAfterSec}
        />
      ) : null}

      <section className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-col gap-1">
            <h2 className="type-heading-display text-[#F8FAFC]">Telegram Bot Notifications</h2>
            <p className="type-body text-[#A0A4B8]">
              Configure write-only bot credentials and allowed destination chat IDs for alert delivery.
            </p>
          </div>

          <StatusBadge
            variant={tokenConfigured ? 'active' : 'muted'}
            label={tokenConfigured ? 'Token Configured' : 'Token Missing'}
          />
        </div>

        <label className="waygate-touch-target flex cursor-pointer items-center gap-2.5 rounded-[12px] border border-white/8 bg-[#0D0D14] px-3.5 py-2.5">
          <input
            type="checkbox"
            checked={activeForm.enabled}
            onChange={(event) => {
              updateDraft('enabled', event.target.checked);
              if (formError) setFormError(null);
            }}
            className="size-4 shrink-0 accent-[#7B61FF]"
          />
          <span className="type-table text-[#F8FAFC]">Enable Telegram Alert Delivery</span>
        </label>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div className="flex flex-col gap-2">
            <FormField
              id="telegram-bot-token"
              label="Bot Token (Write-Only)"
              optional={tokenConfigured && !clearToken}
              helperText={
                tokenConfigured
                  ? 'Stored server-side and never echoed back. Leave blank to keep the existing token.'
                  : 'Paste the token issued by BotFather.'
              }
            >
              <SecretInput
                id="telegram-bot-token"
                name="bot_token"
                value={botToken}
                readOnly={clearToken}
                onChange={(event) => {
                  const nextVal = event.target.value;
                  setBotToken(nextVal);
                  if (nextVal.trim().length > 0 && clearToken) {
                    setClearToken(false);
                  }
                  if (formError) setFormError(null);
                }}
                autoComplete="off"
                placeholder={
                  clearToken
                    ? 'Stored token will be cleared on save…'
                    : tokenConfigured
                      ? 'Configured — leave blank to keep existing token…'
                      : 'Enter Telegram bot token…'
                }
              />
            </FormField>

            <label className="waygate-touch-target flex cursor-pointer items-center gap-2 text-[0.8125rem] text-[#A0A4B8]">
              <input
                type="checkbox"
                checked={clearToken}
                disabled={!tokenConfigured}
                onChange={(event) => {
                  const checked = event.target.checked;
                  setClearToken(checked);
                  if (checked) {
                    setBotToken('');
                  }
                }}
                className="size-4 shrink-0 accent-[#7B61FF] disabled:cursor-not-allowed disabled:opacity-45"
              />
              <span>Clear Stored Token</span>
            </label>
          </div>

          <FormField
            id="telegram-api-base-url"
            label="Telegram API Base URL"
            optional
            error={apiBaseUrlError}
            helperText="Leave blank to restore https://api.telegram.org."
          >
            <TextInput
              id="telegram-api-base-url"
              name="api_base_url"
              type="url"
              spellCheck={false}
              monospace
              value={activeForm.api_base_url}
              onChange={(event) => {
                updateDraft('api_base_url', event.target.value);
                if (apiBaseUrlError) setApiBaseUrlError(undefined);
              }}
              placeholder="https://api.telegram.org…"
              hasError={Boolean(apiBaseUrlError)}
            />
          </FormField>
        </div>

        <div className="flex flex-col gap-2.5 rounded-[12px] border border-white/8 bg-[#0D0D14] p-4">
          <div className="flex flex-col gap-0.5">
            <label htmlFor="telegram-chat-id-input" className="type-table text-[#F8FAFC]">
              Allowed Chat IDs
            </label>
            <p className="type-meta text-[#A0A4B8]">
              Add numeric user, group, or supergroup IDs (negative integers such as -1001234567890 are
              supported).
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <TextInput
              id="telegram-chat-id-input"
              name="chat_id_draft"
              value={chatIdDraft}
              onChange={(event) => {
                setChatIdDraft(event.target.value);
                if (chatIdError) setChatIdError(null);
              }}
              onKeyDown={(event) => {
                if (event.key === 'Enter') {
                  event.preventDefault();
                  handleAddChatId();
                }
              }}
              monospace
              spellCheck={false}
              placeholder="-1001234567890…"
              hasError={Boolean(chatIdError)}
              className="max-w-[260px]"
            />
            <Button variant="secondary" size="md" leftIcon={<Plus size={15} />} onClick={handleAddChatId}>
              Add Chat ID
            </Button>
          </div>

          {chatIdError ? (
            <p role="alert" className="type-meta text-[#F87171]">
              {chatIdError}
            </p>
          ) : null}

          {activeForm.allowed_chat_ids.length > 0 ? (
            <div className="flex flex-wrap items-center gap-2 pt-1" aria-label="Configured chat IDs">
              {activeForm.allowed_chat_ids.map((chatId) => (
                <span
                  key={chatId}
                  className="inline-flex items-center gap-1.5 rounded-full border border-white/12 bg-[#171721] py-1 pr-1.5 pl-3 text-[#F8FAFC]"
                >
                  <span translate="no" className="type-mono-sm">
                    {chatId}
                  </span>
                  <button
                    type="button"
                    aria-label={`Remove chat ID ${chatId}`}
                    onClick={() => handleRemoveChatId(chatId)}
                    className="waygate-touch-target grid size-6 place-items-center rounded-full text-[#A0A4B8] hover:bg-white/10 hover:text-[#F8FAFC]"
                  >
                    <CloseIcon size={12} />
                  </button>
                </span>
              ))}
            </div>
          ) : (
            <p className="type-meta text-[#8B8FA3]">No chat IDs configured yet.</p>
          )}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-white/6 pt-4">
          <Button
            variant="secondary"
            size="md"
            loading={testNotifyMutation.isPending}
            onClick={() => {
              setNotifyFeedback(null);
              testNotifyMutation.mutate();
            }}
          >
            Send Test Notification
          </Button>

          <div className="flex flex-wrap items-center gap-2">
            {isDirty ? (
              <Button
                variant="secondary"
                size="md"
                disabled={saveMutation.isPending}
                onClick={resetAllDrafts}
              >
                Discard Changes
              </Button>
            ) : null}
            <Button type="submit" variant="primary" size="md" loading={saveMutation.isPending}>
              Save Telegram Settings
            </Button>
          </div>
        </div>
      </section>
    </form>
  );
}
