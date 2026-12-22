import { useMemo } from 'react';
import type { FormEvent } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { alertsMutations } from '../api/alerts.mutations';
import { alertsKeys } from '../api/alerts.queries';
import {
  buildCreateAlertMutePayload,
  createAlertMuteFormDefaultValues,
  createAlertMuteFormSchema,
} from '../model/alertForm.schema';
import type { AlertMuteCustomMode, AlertMuteFormErrorCode } from '../model/alertForm.schema';
import { MAX_MUTE_DURATION_SEC, extractAlertApiError } from '../model/alertMetadata';

export interface UseMuteFormOptions {
  initialRuleId: number | null;
  initialNodeId: number | null;
  onClose: () => void;
}

function translateMuteError(code: string, t: ReturnType<typeof useI18n>['t']): string {
  switch (code as AlertMuteFormErrorCode) {
    case 'valTargetRequired':
      return t('alerts.muteDrawer.valTargetRequired');
    case 'valReasonLength':
      return t('alerts.muteDrawer.valReasonLength');
    case 'valReasonControl':
      return t('alerts.muteDrawer.valReasonControl');
    case 'valDurationRange':
      return t('alerts.muteDrawer.valDurationRange', {
        max: MAX_MUTE_DURATION_SEC.toLocaleString('en-US'),
      });
    case 'valUntilFormat':
      return t('alerts.muteDrawer.valUntilFormat');
    case 'valUntilFuture':
      return t('alerts.muteDrawer.valUntilFuture');
    case 'valUntilMax':
      return t('alerts.muteDrawer.valUntilMax');
    default:
      return code;
  }
}

export function useMuteForm({ initialRuleId, initialNodeId, onClose }: UseMuteFormOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const initialValues = useMemo(
    () => createAlertMuteFormDefaultValues(initialRuleId, initialNodeId),
    [initialRuleId, initialNodeId],
  );

  const createMutation = useMutation({
    ...alertsMutations.createMute(),
    onSuccess: (_created, payload) => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.mutes() });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      toast({
        severity: 'success',
        title: t('alerts.muteDrawer.toastTitle'),
        description:
          payload.preset === 'until_resolved'
            ? t('alerts.muteDrawer.toastUntilResolved')
            : t('alerts.muteDrawer.toastTimed'),
      });
      onClose();
    },
  });

  const form = useForm({
    defaultValues: initialValues,
    validators: {
      onSubmit: ({ value }) => {
        const parsed = createAlertMuteFormSchema(Date.now()).safeParse(value);
        if (parsed.success) return undefined;

        const fields: Partial<Record<'durationSecInput' | 'untilInput' | 'reason', string>> = {};
        let formMsg: string | undefined;
        for (const issue of parsed.error.issues) {
          const translated = translateMuteError(issue.message, t);
          const key = issue.path[0];
          if ((key === 'durationSecInput' || key === 'untilInput' || key === 'reason') && !fields[key]) {
            fields[key] = translated;
          } else if (!formMsg) {
            formMsg = translated;
          }
        }
        return { form: formMsg, fields };
      },
    },
    onSubmit: ({ value }) => {
      createMutation.mutate(buildCreateAlertMutePayload(value));
    },
  });

  const preset = useStore(form.store, (s) => s.values.preset);
  const customMode = useStore(form.store, (s) => s.values.customMode);
  const isDirty = useStore(
    form.store,
    (s) =>
      s.values.ruleId !== initialValues.ruleId ||
      s.values.nodeId !== initialValues.nodeId ||
      s.values.preset !== '1h' ||
      s.values.reason.trim() !== '',
  );
  const formValidationError = useStore(form.store, (s) => {
    const first = s.errors[0];
    return typeof first === 'string' && first.length > 0 ? first : null;
  });

  const clearCustomErrors = () => {
    for (const fieldName of ['durationSecInput', 'untilInput'] as const) {
      if (form.getFieldMeta(fieldName)?.errorMap.onSubmit) {
        form.setFieldMeta(fieldName, (prev) => ({
          ...prev,
          errorMap: { ...prev.errorMap, onSubmit: undefined },
        }));
      }
    }
  };

  const setPreset = (next: Schemas['AlertMutePreset']) => {
    form.setFieldValue('preset', next);
    clearCustomErrors();
  };

  const setCustomMode = (next: AlertMuteCustomMode) => {
    form.setFieldValue('customMode', next);
    clearCustomErrors();
  };

  const apiErr = createMutation.error ? extractAlertApiError(createMutation.error) : null;

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void form.handleSubmit();
  };

  return {
    form,
    preset,
    customMode,
    setPreset,
    setCustomMode,
    isDirty,
    isPending: createMutation.isPending,
    validationError: formValidationError,
    apiErr,
    handleSubmit,
  };
}
