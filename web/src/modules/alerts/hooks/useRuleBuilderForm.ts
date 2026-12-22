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
  alertRuleFormSchema,
  buildCreateAlertRulePayload,
  buildPatchAlertRulePayload,
  createAlertRuleFormDefaultValues,
} from '../model/alertForm.schema';
import type { AlertRuleFormErrorCode } from '../model/alertForm.schema';
import { ALERT_METRIC_OPTIONS, extractAlertApiError } from '../model/alertMetadata';

export interface UseRuleBuilderFormOptions {
  rule: Schemas['AlertRuleDTO'] | null;
  onClose: () => void;
}

function translateRuleError(code: string, t: ReturnType<typeof useI18n>['t']): string {
  switch (code as AlertRuleFormErrorCode) {
    case 'valNameLength':
      return t('alerts.ruleDrawer.valNameLength');
    case 'valNameControl':
      return t('alerts.ruleDrawer.valNameControl');
    case 'valThresholdRequired':
      return t('alerts.ruleDrawer.valThresholdRequired');
    case 'valThresholdFinite':
      return t('alerts.ruleDrawer.valThresholdFinite');
    case 'valDurationRequired':
      return t('alerts.ruleDrawer.valDurationRequired');
    case 'valDurationInteger':
      return t('alerts.ruleDrawer.valDurationInteger');
    default:
      return code;
  }
}

export function useRuleBuilderForm({ rule, onClose }: UseRuleBuilderFormOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const isEdit = Boolean(rule);
  const isBuiltin = Boolean(rule?.is_builtin);
  const initialValues = useMemo(() => createAlertRuleFormDefaultValues(rule), [rule]);

  const createMutation = useMutation({
    ...alertsMutations.createRule(),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      toast({
        severity: 'success',
        title: t('alerts.ruleDrawer.toastCreatedTitle'),
        description: t('alerts.ruleDrawer.toastCreatedDesc', { name: created.name }),
      });
      onClose();
    },
  });

  const patchMutation = useMutation({
    ...alertsMutations.patchRule(),
    onSuccess: (updated, variables) => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      if (variables.patch.muted_until === null) {
        void queryClient.invalidateQueries({ queryKey: alertsKeys.mutes() });
      }
      toast({
        severity: 'success',
        title: t('alerts.ruleDrawer.toastUpdatedTitle'),
        description: t('alerts.ruleDrawer.toastUpdatedDesc', { name: updated.name }),
      });
      onClose();
    },
  });

  const form = useForm({
    defaultValues: initialValues,
    validators: {
      onSubmit: ({ value }) => {
        const parsed = alertRuleFormSchema.safeParse(value);
        if (parsed.success) return undefined;

        const fields: Partial<Record<'name' | 'thresholdInput' | 'durationSecInput', string>> = {};
        for (const issue of parsed.error.issues) {
          const key = issue.path[0];
          if ((key === 'name' || key === 'thresholdInput' || key === 'durationSecInput') && !fields[key]) {
            fields[key] = translateRuleError(issue.message, t);
          }
        }
        return { fields };
      },
    },
    onSubmit: ({ value }) => {
      if (isEdit && rule) {
        patchMutation.mutate({
          id: rule.id,
          patch: buildPatchAlertRulePayload(value, isBuiltin),
        });
        return;
      }
      createMutation.mutate(buildCreateAlertRulePayload(value));
    },
  });

  const metric = useStore(form.store, (s) => s.values.metric);
  const isDirty = useStore(form.store, (s) =>
    isEdit
      ? s.values.name !== initialValues.name ||
        s.values.metric !== initialValues.metric ||
        s.values.operator !== initialValues.operator ||
        s.values.thresholdInput !== initialValues.thresholdInput ||
        s.values.durationSecInput !== initialValues.durationSecInput ||
        s.values.severity !== initialValues.severity ||
        s.values.enabled !== initialValues.enabled ||
        s.values.clearMute
      : s.values.name.trim() !== '' || s.values.thresholdInput !== '90' || s.values.durationSecInput !== '60',
  );

  const isPending = createMutation.isPending || patchMutation.isPending;
  const activeError = createMutation.error ?? patchMutation.error;
  const apiErr = activeError ? extractAlertApiError(activeError) : null;
  const selectedMetricMeta = ALERT_METRIC_OPTIONS.find((item) => item.value === metric);

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void form.handleSubmit();
  };

  return {
    form,
    isEdit,
    isBuiltin,
    isDirty,
    isPending,
    apiErr,
    selectedMetricMeta,
    handleSubmit,
  };
}
