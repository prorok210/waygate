import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { settingsMutations } from '../api/settings.mutations';
import { settingsKeys, settingsQueries } from '../api/settings.queries';
import { DEFAULT_GENERAL_FORM, toGeneralFormState, validateGeneralForm } from '../model/settingsUtils';
import type { GeneralFieldErrorCode, GeneralFormState } from '../model/settingsUtils';

function mapGeneralError(code: GeneralFieldErrorCode, t: ReturnType<typeof useI18n>['t']): string {
  switch (code) {
    case 'profileTitle':
      return t('settings.general.validation.profileTitle');
    case 'updateHours':
      return t('settings.general.validation.updateHours');
    case 'baseUrlLength':
      return t('settings.general.validation.baseUrlLength');
    case 'baseUrlProtocol':
      return t('settings.general.validation.baseUrlProtocol');
    case 'baseUrlOriginOnly':
      return t('settings.general.validation.baseUrlOriginOnly');
    case 'baseUrlInvalid':
      return t('settings.general.validation.baseUrlInvalid');
    case 'mirrorUrlsCount':
      return t('settings.general.validation.mirrorUrlsCount');
    case 'mirrorUrlLength':
      return t('settings.general.validation.mirrorUrlLength');
    case 'mirrorUrlProtocol':
      return t('settings.general.validation.mirrorUrlProtocol');
    case 'mirrorUrlOriginOnly':
      return t('settings.general.validation.mirrorUrlOriginOnly');
    case 'mirrorUrlInvalid':
      return t('settings.general.validation.mirrorUrlInvalid');
    case 'mirrorUrlDuplicate':
      return t('settings.general.validation.mirrorUrlDuplicate');
    case 'subPrefix':
      return t('settings.general.validation.subPrefix');
  }
}

export function useGeneralSettings(onDirtyChange: (dirty: boolean) => void) {
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const generalQuery = useQuery(settingsQueries.general());

  const baseline = useMemo(
    () => (generalQuery.data ? toGeneralFormState(generalQuery.data) : null),
    [generalQuery.data],
  );

  const [draft, setDraft] = useState<GeneralFormState | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Partial<Record<keyof GeneralFormState, string>>>({});
  const [apiError, setApiError] = useState<{ code?: string; message: string } | null>(null);

  const form = draft ?? baseline ?? DEFAULT_GENERAL_FORM;

  const isDirty = Boolean(
    draft &&
    baseline &&
    (draft.profile_title !== baseline.profile_title ||
      draft.profile_update_hours !== baseline.profile_update_hours ||
      draft.sub_base_url !== baseline.sub_base_url ||
      draft.sub_mirror_urls !== baseline.sub_mirror_urls ||
      draft.sub_prefix !== baseline.sub_prefix),
  );

  useEffect(() => {
    onDirtyChange(isDirty);
  }, [isDirty, onDirtyChange]);

  const updateField = <K extends keyof GeneralFormState>(key: K, value: GeneralFormState[K]) => {
    setDraft((prev) => ({ ...(prev ?? baseline ?? DEFAULT_GENERAL_FORM), [key]: value }));
    if (fieldErrors[key]) {
      setFieldErrors((prev) => ({ ...prev, [key]: undefined }));
    }
  };

  const saveMutation = useMutation({
    ...settingsMutations.updateGeneral(),
    onSuccess: (updated) => {
      queryClient.setQueryData(settingsKeys.general(), updated);
      void queryClient.invalidateQueries({ queryKey: ['subscriptions'] });
      void queryClient.invalidateQueries({ queryKey: ['users'] });
      setDraft(null);
      setFieldErrors({});
      setApiError(null);
      toast({
        severity: 'success',
        title: t('settings.general.toastTitle'),
        description: t('settings.general.toastDescription'),
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setApiError({ code: err.code, message: err.error });
      } else {
        setApiError({
          message: err instanceof Error ? err.message : t('settings.general.saveError'),
        });
      }
    },
  });

  const submitGeneralWithOverride = (override?: Partial<GeneralFormState>) => {
    const candidateForm = override ? { ...form, ...override } : form;
    const { errors, payload } = validateGeneralForm(candidateForm);
    const localizedErrors: Partial<Record<keyof GeneralFormState, string>> = {};
    for (const [key, code] of Object.entries(errors) as Array<
      [keyof GeneralFormState, GeneralFieldErrorCode | undefined]
    >) {
      if (code) {
        localizedErrors[key] = mapGeneralError(code, t);
      }
    }
    setFieldErrors(localizedErrors);
    if (!payload) return;
    setApiError(null);
    saveMutation.mutate(payload);
  };

  const submitGeneral = () => submitGeneralWithOverride();

  const resetChanges = () => {
    setDraft(null);
    setFieldErrors({});
    setApiError(null);
  };

  const loadError =
    generalQuery.error && !generalQuery.data
      ? {
          code: generalQuery.error instanceof ApiError ? generalQuery.error.code : undefined,
          message:
            generalQuery.error instanceof ApiError
              ? generalQuery.error.error
              : t('settings.general.loadError'),
        }
      : null;

  return {
    isLoading: generalQuery.isLoading && !generalQuery.data,
    loadError,
    retryLoad: () => void generalQuery.refetch(),
    hasPlaceholderBaseUrl: Boolean(generalQuery.data?.sub_base_url_placeholder),
    form,
    isDirty,
    fieldErrors,
    apiError,
    isSaving: saveMutation.isPending,
    updateField,
    submitGeneral,
    submitGeneralWithOverride,
    resetChanges,
  };
}
