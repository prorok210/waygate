import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { settingsMutations } from '../api/settings.mutations';
import { settingsApi, settingsKeys, settingsQueries } from '../api/settings.queries';
import {
  MAX_TEMPLATE_BYTES,
  areStringArraysEqual,
  getBudgetTone,
  getUtf8ByteLength,
} from '../model/settingsUtils';
import { DEFAULT_SUBPAGE_FORM, toSubPageFormState, validateSubPageForm } from '../model/subPageTelegramUtils';
import type { SubPageFieldIssue, SubPageFormState } from '../model/subPageTelegramUtils';

export type PreviewViewport = 'desktop' | 'mobile';

function formatSubPageIssue(issue: SubPageFieldIssue, t: ReturnType<typeof useI18n>['t']): string {
  switch (issue.kind) {
    case 'titleControl':
      return t('settings.subPage.validation.titleControl');
    case 'subtitleControl':
      return t('settings.subPage.validation.subtitleControl');
    case 'announcementControl':
      return t('settings.subPage.validation.announcementControl');
    case 'announceUrlChars':
      return t('settings.subPage.validation.announceUrlChars');
    case 'announceUrlScheme':
      return t('settings.subPage.validation.announceUrlScheme');
    case 'announceUrlCredentials':
      return t('settings.subPage.validation.announceUrlCredentials');
    case 'announceUrlInvalid':
      return t('settings.subPage.validation.announceUrlInvalid');
    case 'supportUrlChars':
      return t('settings.subPage.validation.supportUrlChars');
    case 'supportUrlScheme':
      return t('settings.subPage.validation.supportUrlScheme');
    case 'supportUrlCredentials':
      return t('settings.subPage.validation.supportUrlCredentials');
    case 'supportUrlInvalid':
      return t('settings.subPage.validation.supportUrlInvalid');
    case 'customHtmlNul':
      return t('settings.subPage.validation.customHtmlNul');
    case 'customHtmlRequired':
      return t('settings.subPage.validation.customHtmlRequired');
    case 'customHtmlBudget':
      return t('settings.core.validation.templateBudget', {
        label: t('settings.subPage.validation.customHtmlLabel'),
        actual: issue.actualBytes.toLocaleString('en-US'),
        max: issue.maxBytes.toLocaleString('en-US'),
      });
    case 'payloadTooLarge':
      return t('settings.subPage.validation.payloadTooLarge', { max: issue.maxLabel });
  }
}

export function useSubPagePreview(onDirtyChange: (dirty: boolean) => void) {
  const { toast } = useToast();
  const { t, lang } = useI18n();
  const { canMutate } = useOptionalAuth();
  const queryClient = useQueryClient();

  const subPageQuery = useQuery(settingsQueries.subscriptionPage());

  const initialPreviewQuery = useQuery({
    queryKey: ['settings', 'subscription-page', 'initial-preview'] as const,
    queryFn: () => settingsApi.previewSubPage({}),
    enabled: Boolean(subPageQuery.data) && canMutate,
  });

  const baseline = useMemo(
    () => (subPageQuery.data ? toSubPageFormState(subPageQuery.data) : null),
    [subPageQuery.data],
  );

  const [draft, setDraft] = useState<SubPageFormState | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Partial<Record<keyof SubPageFormState, string>>>({});
  const [apiError, setApiError] = useState<{ code?: string; message: string } | null>(null);
  const [manualPreview, setManualPreview] = useState<Schemas['SubscriptionPagePreviewResponse'] | null>(null);
  const [previewError, setPreviewError] = useState<{ code?: string; message: string } | null>(null);
  const [viewport, setViewport] = useState<PreviewViewport>('desktop');
  const [resetDialogOpen, setResetDialogOpen] = useState(false);

  const form = draft ?? baseline ?? DEFAULT_SUBPAGE_FORM;
  const preview = manualPreview ?? initialPreviewQuery.data ?? null;

  const isDirty = Boolean(
    draft &&
    baseline &&
    (draft.title !== baseline.title ||
      draft.subtitle !== baseline.subtitle ||
      draft.announcement !== baseline.announcement ||
      draft.announce_url !== baseline.announce_url ||
      draft.support_url !== baseline.support_url ||
      draft.default_lang !== baseline.default_lang ||
      draft.default_theme !== baseline.default_theme ||
      !areStringArraysEqual(draft.enabled_apps, baseline.enabled_apps) ||
      draft.custom_template_enabled !== baseline.custom_template_enabled ||
      draft.custom_template_html !== baseline.custom_template_html),
  );

  useEffect(() => {
    onDirtyChange(isDirty);
  }, [isDirty, onDirtyChange]);

  const updateField = <K extends keyof SubPageFormState>(key: K, value: SubPageFormState[K]) => {
    setDraft((prev) => ({ ...(prev ?? baseline ?? DEFAULT_SUBPAGE_FORM), [key]: value }));
    if (fieldErrors[key]) {
      setFieldErrors((prev) => ({ ...prev, [key]: undefined }));
    }
  };

  const toggleCustomTemplate = (enabled: boolean) => {
    updateField('custom_template_enabled', enabled);
    if (!enabled && fieldErrors.custom_template_html) {
      setFieldErrors((prev) => ({ ...prev, custom_template_html: undefined }));
    }
  };

  const toggleApp = (appId: Schemas['SubPageAppId']) => {
    const exists = form.enabled_apps.includes(appId);
    const nextApps = exists
      ? form.enabled_apps.filter((item) => item !== appId)
      : [...form.enabled_apps, appId];
    updateField('enabled_apps', nextApps);
  };

  const previewMutation = useMutation({
    ...settingsMutations.previewSubPage(),
    onSuccess: (res) => {
      setManualPreview(res);
      setPreviewError(null);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (
          err.status === 400 &&
          (form.custom_template_enabled || form.custom_template_html.trim().length > 0)
        ) {
          setFieldErrors((prev) => ({ ...prev, custom_template_html: err.error }));
        }
        setPreviewError({ code: err.code, message: err.error });
        return;
      }
      setPreviewError({
        message: err instanceof Error ? err.message : t('settings.subPage.previewError'),
      });
    },
  });

  const saveMutation = useMutation({
    ...settingsMutations.updateSubPage(),
    onSuccess: (updated) => {
      queryClient.setQueryData(settingsKeys.subscriptionPage(), updated);
      setDraft(null);
      setFieldErrors({});
      setApiError(null);
      previewMutation.mutate({});
      toast({
        severity: 'success',
        title: t('settings.subPage.savedToastTitle'),
        description: t('settings.subPage.savedToastDescription'),
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (
          err.status === 400 &&
          (form.custom_template_enabled || form.custom_template_html.trim().length > 0)
        ) {
          setFieldErrors((prev) => ({ ...prev, custom_template_html: err.error }));
        }
        setApiError({ code: err.code, message: err.error });
      } else {
        setApiError({
          message: err instanceof Error ? err.message : t('settings.subPage.saveError'),
        });
      }
    },
  });

  const resetMutation = useMutation({
    ...settingsMutations.resetSubPage(),
    onSuccess: (updated) => {
      queryClient.setQueryData(settingsKeys.subscriptionPage(), updated);
      setDraft(null);
      setFieldErrors({});
      setApiError(null);
      setResetDialogOpen(false);
      previewMutation.mutate({});
      toast({
        severity: 'success',
        title: t('settings.subPage.resetToastTitle'),
        description: t('settings.subPage.resetToastDescription'),
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : t('settings.subPage.resetError');
      setApiError({
        code: err instanceof ApiError ? err.code : undefined,
        message: msg,
      });
      setResetDialogOpen(false);
    },
  });

  const localizeValidation = () => {
    const { errors, payload } = validateSubPageForm(form, lang);
    const localized: Partial<Record<keyof SubPageFormState, string>> = {};
    for (const [key, issue] of Object.entries(errors) as Array<
      [keyof SubPageFormState, SubPageFieldIssue | undefined]
    >) {
      if (issue) {
        localized[key] = formatSubPageIssue(issue, t);
      }
    }
    setFieldErrors(localized);
    return payload;
  };

  const refreshPreview = () => {
    if (!canMutate) return;
    const payload = localizeValidation();
    if (!payload) return;
    setPreviewError(null);
    previewMutation.mutate(payload);
  };

  const submitSave = () => {
    const payload = localizeValidation();
    if (!payload) return;
    setApiError(null);
    saveMutation.mutate(payload);
  };

  const confirmReset = async () => {
    await resetMutation.mutateAsync();
  };

  const loadError =
    subPageQuery.error && !subPageQuery.data
      ? {
          code: subPageQuery.error instanceof ApiError ? subPageQuery.error.code : undefined,
          message:
            subPageQuery.error instanceof ApiError
              ? subPageQuery.error.error
              : t('settings.subPage.loadError'),
        }
      : null;

  const activePreviewError =
    previewError ??
    (initialPreviewQuery.error instanceof ApiError
      ? { code: initialPreviewQuery.error.code, message: initialPreviewQuery.error.error }
      : initialPreviewQuery.error
        ? { message: t('settings.subPage.initialPreviewError') }
        : null);

  const templateBytes = getUtf8ByteLength(form.custom_template_html);
  const templateTone = getBudgetTone(templateBytes, MAX_TEMPLATE_BYTES);

  return {
    isLoading: subPageQuery.isLoading && !subPageQuery.data,
    loadError,
    retryLoad: () => void subPageQuery.refetch(),
    usingTemplateFile: Boolean(subPageQuery.data?.using_template_file),
    form,
    fieldErrors,
    apiError,
    templateBytes,
    templateTone,
    preview,
    previewLoading: (previewMutation.isPending || initialPreviewQuery.isLoading) && !preview,
    isRefreshingPreview: previewMutation.isPending,
    activePreviewError,
    viewport,
    setViewport,
    resetDialogOpen,
    setResetDialogOpen,
    isSaving: saveMutation.isPending,
    isResetting: resetMutation.isPending,
    updateField,
    toggleCustomTemplate,
    toggleApp,
    refreshPreview,
    submitSave,
    confirmReset,
  };
}
