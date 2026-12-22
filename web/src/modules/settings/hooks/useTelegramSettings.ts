import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { settingsMutations } from '../api/settings.mutations';
import { settingsKeys, settingsQueries } from '../api/settings.queries';
import { areNumberArraysEqual } from '../model/settingsUtils';
import {
  DEFAULT_TELEGRAM_BASELINE,
  parseChatIdInput,
  toTelegramBaseline,
  validateTelegramApiBaseUrl,
} from '../model/subPageTelegramUtils';
import type {
  ChatIdErrorCode,
  TelegramApiUrlErrorCode,
  TelegramFormBaseline,
} from '../model/subPageTelegramUtils';

const OFFICIAL_TELEGRAM_API_ORIGIN = 'https://api.telegram.org';

function normalizeOrigin(url: string | undefined): string {
  const trimmed = (url ?? '').trim().replace(/\/+$/, '').toLowerCase();
  return trimmed || OFFICIAL_TELEGRAM_API_ORIGIN;
}

function mapApiUrlError(code: TelegramApiUrlErrorCode, t: ReturnType<typeof useI18n>['t']): string {
  switch (code) {
    case 'apiBaseUrlLength':
      return t('settings.telegram.validation.apiBaseUrlLength');
    case 'apiBaseUrlScheme':
      return t('settings.telegram.validation.apiBaseUrlScheme');
    case 'apiBaseUrlOriginOnly':
      return t('settings.telegram.validation.apiBaseUrlOriginOnly');
    case 'apiBaseUrlInvalid':
      return t('settings.telegram.validation.apiBaseUrlInvalid');
  }
}

function mapChatIdError(code: ChatIdErrorCode, t: ReturnType<typeof useI18n>['t']): string {
  switch (code) {
    case 'chatIdEmpty':
      return t('settings.telegram.validation.chatIdEmpty');
    case 'chatIdFormat':
      return t('settings.telegram.validation.chatIdFormat');
    case 'chatIdZero':
      return t('settings.telegram.validation.chatIdZero');
  }
}

export function useTelegramSettings(onDirtyChange: (dirty: boolean) => void) {
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const telegramQuery = useQuery(settingsQueries.telegram());

  const baseline = useMemo(
    () => (telegramQuery.data ? toTelegramBaseline(telegramQuery.data) : null),
    [telegramQuery.data],
  );

  const [draft, setDraft] = useState<TelegramFormBaseline | null>(null);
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
  const tokenConfigured = Boolean(telegramQuery.data?.bot_token_configured);
  const allowedCustomApiOrigins = useMemo(
    () => telegramQuery.data?.allowed_custom_api_origins ?? [],
    [telegramQuery.data?.allowed_custom_api_origins],
  );
  const hasSelectableApiBaseUrl = allowedCustomApiOrigins.length > 0;
  const hasCustomApiBaseUrl = useMemo(() => {
    const normalized = normalizeOrigin(baseline?.api_base_url);
    return normalized !== OFFICIAL_TELEGRAM_API_ORIGIN;
  }, [baseline?.api_base_url]);

  const apiBaseUrlOptions = useMemo(() => {
    const seen = new Set<string>([OFFICIAL_TELEGRAM_API_ORIGIN]);
    const options: Array<{ value: string; label: string }> = [
      { value: OFFICIAL_TELEGRAM_API_ORIGIN, label: t('settings.telegram.apiBaseUrlOfficialOption') },
    ];
    for (const origin of allowedCustomApiOrigins) {
      const norm = normalizeOrigin(origin);
      if (seen.has(norm)) continue;
      seen.add(norm);
      options.push({ value: origin, label: origin });
    }
    const saved = (baseline?.api_base_url ?? '').trim().replace(/\/+$/, '');
    if (saved && !seen.has(normalizeOrigin(saved))) {
      options.push({ value: saved, label: saved });
    }
    return options;
  }, [allowedCustomApiOrigins, baseline?.api_base_url, t]);

  const apiBaseUrlChanged = useMemo(() => {
    if (!baseline) return false;
    return normalizeOrigin(activeForm.api_base_url) !== normalizeOrigin(baseline.api_base_url);
  }, [activeForm.api_base_url, baseline]);

  const canClearToken = useMemo(() => {
    if (!tokenConfigured) return false;
    return !(apiBaseUrlChanged && normalizeOrigin(activeForm.api_base_url) !== OFFICIAL_TELEGRAM_API_ORIGIN);
  }, [activeForm.api_base_url, apiBaseUrlChanged, tokenConfigured]);

  const requiresTokenForBaseUrlChange = useMemo(() => {
    if (!apiBaseUrlChanged) return false;
    const clearingToDefault =
      clearToken && normalizeOrigin(activeForm.api_base_url) === OFFICIAL_TELEGRAM_API_ORIGIN;
    return !clearingToDefault;
  }, [activeForm.api_base_url, apiBaseUrlChanged, clearToken]);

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

  const updateDraft = <K extends keyof TelegramFormBaseline>(key: K, value: TelegramFormBaseline[K]) => {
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
    ...settingsMutations.updateTelegram(),
    onSuccess: (updated) => {
      queryClient.setQueryData(settingsKeys.telegram(), updated);
      resetAllDrafts();
      toast({
        severity: 'success',
        title: t('settings.telegram.savedToastTitle'),
        description: updated.enabled
          ? t('settings.telegram.savedToastEnabled')
          : t('settings.telegram.savedToastDisabled'),
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setFormError({ code: err.code, message: err.error });
      } else {
        setFormError({
          message: err instanceof Error ? err.message : t('settings.telegram.saveError'),
        });
      }
    },
  });

  const testNotifyMutation = useMutation({
    ...settingsMutations.testNotify(),
    onSuccess: (res) => {
      setNotifyFeedback(null);
      toast({
        severity: 'success',
        title: t('settings.telegram.testToastTitle'),
        description: t('settings.telegram.testToastDescription', { count: res.sent_to }),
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
        message: err instanceof Error ? err.message : t('settings.telegram.testError'),
      });
    },
  });

  const handleAddChatId = () => {
    const { value, errorCode } = parseChatIdInput(chatIdDraft);
    if (errorCode || value === null) {
      setChatIdError(mapChatIdError(errorCode ?? 'chatIdFormat', t));
      return;
    }
    if (activeForm.allowed_chat_ids.includes(value)) {
      setChatIdError(t('settings.telegram.validation.chatIdDuplicate', { id: value }));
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

  const handleBotTokenChange = (nextVal: string) => {
    setBotToken(nextVal);
    if (nextVal.trim().length > 0 && clearToken) {
      setClearToken(false);
    }
    if (formError) setFormError(null);
  };

  const handleClearTokenToggle = (checked: boolean) => {
    if (checked && !canClearToken) return;
    setClearToken(checked);
    if (checked) {
      setBotToken('');
    }
  };

  const submitTelegram = () => {
    const urlErrorCode = validateTelegramApiBaseUrl(activeForm.api_base_url);
    setApiBaseUrlError(urlErrorCode ? mapApiUrlError(urlErrorCode, t) : undefined);
    if (urlErrorCode) return;

    const trimmedToken = botToken.trim();
    const hasEffectiveToken = clearToken ? false : trimmedToken.length > 0 || tokenConfigured;

    if (requiresTokenForBaseUrlChange && trimmedToken.length === 0) {
      setFormError({ message: t('settings.telegram.validation.tokenRequiredForBaseUrlChange') });
      return;
    }

    if (activeForm.enabled && !hasEffectiveToken) {
      setFormError({ message: t('settings.telegram.validation.tokenRequiredWhenEnabled') });
      return;
    }

    if (activeForm.enabled && activeForm.allowed_chat_ids.length === 0) {
      setFormError({ message: t('settings.telegram.validation.chatIdRequiredWhenEnabled') });
      return;
    }

    setFormError(null);
    const payload: Schemas['UpdateTelegramSettingsRequest'] = {
      enabled: activeForm.enabled,
      allowed_chat_ids: activeForm.allowed_chat_ids,
      api_base_url: activeForm.api_base_url.trim(),
      ...(clearToken ? { clear_token: true } : trimmedToken.length > 0 ? { bot_token: trimmedToken } : {}),
    };

    saveMutation.mutate(payload);
  };

  const triggerTestNotify = () => {
    setNotifyFeedback(null);
    testNotifyMutation.mutate();
  };

  const loadError =
    telegramQuery.error && !telegramQuery.data
      ? {
          code: telegramQuery.error instanceof ApiError ? telegramQuery.error.code : undefined,
          message:
            telegramQuery.error instanceof ApiError
              ? telegramQuery.error.error
              : t('settings.telegram.loadError'),
        }
      : null;

  return {
    isLoading: telegramQuery.isLoading && !telegramQuery.data,
    loadError,
    retryLoad: () => void telegramQuery.refetch(),
    activeForm,
    tokenConfigured,
    hasCustomApiBaseUrl,
    hasSelectableApiBaseUrl,
    apiBaseUrlOptions,
    apiBaseUrlChanged,
    canClearToken,
    requiresTokenForBaseUrlChange,
    botToken,
    clearToken,
    chatIdDraft,
    chatIdError,
    formError,
    apiBaseUrlError,
    notifyFeedback,
    isDirty,
    isSaving: saveMutation.isPending,
    isTestingNotify: testNotifyMutation.isPending,
    handleToggleEnabled: (enabled: boolean) => {
      updateDraft('enabled', enabled);
      if (formError) setFormError(null);
    },
    handleBotTokenChange,
    handleClearTokenToggle,
    handleApiBaseUrlChange: (val: string) => {
      updateDraft('api_base_url', val);
      if (clearToken && normalizeOrigin(val) !== OFFICIAL_TELEGRAM_API_ORIGIN) {
        setClearToken(false);
      }
      if (apiBaseUrlError) setApiBaseUrlError(undefined);
      if (formError) setFormError(null);
    },
    handleChatIdDraftChange: (val: string) => {
      setChatIdDraft(val);
      if (chatIdError) setChatIdError(null);
    },
    handleAddChatId,
    handleRemoveChatId,
    resetAllDrafts,
    submitTelegram,
    triggerTestNotify,
  };
}
