import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { clusterKeys } from '@/modules/cluster';
import { settingsMutations } from '../api/settings.mutations';
import { settingsKeys, settingsQueries } from '../api/settings.queries';
import { DEFAULT_CORE_FORM, XHTTP_MODES, toCoreFormState, validateCoreForm } from '../model/settingsUtils';
import type { CoreFieldIssue, CoreFormState } from '../model/settingsUtils';

function getTemplateFieldLabel(
  target: 'clash_template' | 'singbox_template' | 'xray_json_template' | 'payload',
  t: ReturnType<typeof useI18n>['t'],
): string {
  switch (target) {
    case 'clash_template':
      return t('settings.core.validation.clashFieldLabel');
    case 'singbox_template':
      return t('settings.core.validation.singboxFieldLabel');
    case 'xray_json_template':
      return t('settings.core.validation.xrayFieldLabel');
    case 'payload':
      return t('settings.core.validation.payloadFieldLabel');
  }
}

function formatCoreIssue(issue: CoreFieldIssue, t: ReturnType<typeof useI18n>['t']): string {
  switch (issue.kind) {
    case 'fingerprint':
      return t('settings.core.validation.fingerprint');
    case 'xhttpPath':
      return t('settings.core.validation.xhttpPath');
    case 'templateNul':
      return t('settings.core.validation.templateNul', {
        label: getTemplateFieldLabel(issue.templateKey, t),
      });
    case 'budget':
      return t('settings.core.validation.templateBudget', {
        label: getTemplateFieldLabel(issue.target, t),
        actual: issue.actualBytes.toLocaleString('en-US'),
        max: issue.maxBytes.toLocaleString('en-US'),
      });
  }
}

export function useCoreSettings(onDirtyChange: (dirty: boolean) => void) {
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const coreQuery = useQuery(settingsQueries.core());

  const baseline = useMemo(() => (coreQuery.data ? toCoreFormState(coreQuery.data) : null), [coreQuery.data]);

  const [draft, setDraft] = useState<CoreFormState | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Partial<Record<keyof CoreFormState, string>>>({});
  const [apiError, setApiError] = useState<{ code?: string; message: string } | null>(null);

  const form = draft ?? baseline ?? DEFAULT_CORE_FORM;

  const isDirty = Boolean(
    draft &&
    baseline &&
    (draft.default_fingerprint !== baseline.default_fingerprint ||
      draft.xhttp_path !== baseline.xhttp_path ||
      draft.xhttp_mode !== baseline.xhttp_mode ||
      draft.x_padding_bytes !== baseline.x_padding_bytes ||
      draft.clash_template !== baseline.clash_template ||
      draft.singbox_template !== baseline.singbox_template ||
      draft.xray_json_template !== baseline.xray_json_template),
  );

  useEffect(() => {
    onDirtyChange(isDirty);
  }, [isDirty, onDirtyChange]);

  const updateField = <K extends keyof CoreFormState>(key: K, value: CoreFormState[K]) => {
    setDraft((prev) => ({ ...(prev ?? baseline ?? DEFAULT_CORE_FORM), [key]: value }));
    if (fieldErrors[key]) {
      setFieldErrors((prev) => ({ ...prev, [key]: undefined }));
    }
  };

  const saveMutation = useMutation({
    ...settingsMutations.updateCore(),
    onSuccess: (updated) => {
      queryClient.setQueryData(settingsKeys.core(), updated);
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      setDraft(null);
      setFieldErrors({});
      setApiError(null);
      toast({
        severity: 'success',
        title: t('settings.core.toastTitle'),
        description: t('settings.core.toastDescription'),
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setApiError({ code: err.code, message: err.error });
      } else {
        setApiError({
          message: err instanceof Error ? err.message : t('settings.core.saveError'),
        });
      }
    },
  });

  const submitCore = () => {
    const { errors, budgetBanner, payload } = validateCoreForm(form);
    const localizedErrors: Partial<Record<keyof CoreFormState, string>> = {};
    for (const [key, issue] of Object.entries(errors) as Array<
      [keyof CoreFormState, CoreFieldIssue | undefined]
    >) {
      if (issue) {
        localizedErrors[key] = formatCoreIssue(issue, t);
      }
    }
    setFieldErrors(localizedErrors);
    if (budgetBanner) {
      setApiError({
        code: 'payload_too_large',
        message: formatCoreIssue(budgetBanner, t),
      });
      return;
    }
    if (!payload) {
      setApiError(null);
      return;
    }
    setApiError(null);
    saveMutation.mutate(payload);
  };

  const resetChanges = () => {
    setDraft(null);
    setFieldErrors({});
    setApiError(null);
  };

  const loadError =
    coreQuery.error && !coreQuery.data
      ? {
          code: coreQuery.error instanceof ApiError ? coreQuery.error.code : undefined,
          message: coreQuery.error instanceof ApiError ? coreQuery.error.error : t('settings.core.loadError'),
        }
      : null;

  const modeOptions: readonly string[] = XHTTP_MODES.includes(form.xhttp_mode as (typeof XHTTP_MODES)[number])
    ? XHTTP_MODES
    : ([form.xhttp_mode, ...XHTTP_MODES].filter(Boolean) as string[]);

  return {
    isLoading: coreQuery.isLoading && !coreQuery.data,
    loadError,
    retryLoad: () => void coreQuery.refetch(),
    form,
    modeOptions,
    isDirty,
    fieldErrors,
    apiError,
    isSaving: saveMutation.isPending,
    updateField,
    submitCore,
    resetChanges,
  };
}
