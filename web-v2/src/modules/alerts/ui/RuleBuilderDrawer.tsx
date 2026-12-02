import { useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import type {
  AlertMetric,
  AlertOperator,
  AlertRuleDTO,
  AlertSeverity,
  PatchAlertRuleRequest,
} from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { Button, Drawer, FormField, InlineAlertBanner, Lock, Select, TextInput, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { alertsMutations } from '../api/alerts.mutations';
import { alertsKeys } from '../api/alerts.queries';
import {
  ALERT_METRIC_OPTIONS,
  ALERT_OPERATOR_OPTIONS,
  ALERT_SEVERITY_OPTIONS,
  extractAlertApiError,
  hasControlChars,
} from '../model/alertMetadata';

export interface RuleBuilderDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  rule?: AlertRuleDTO | null;
}

export type RuleBuilderModalProps = RuleBuilderDrawerProps;

interface RuleBuilderFormProps {
  rule: AlertRuleDTO | null;
  onClose: () => void;
}

function RuleBuilderForm({ rule, onClose }: RuleBuilderFormProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const isEdit = Boolean(rule);
  const isBuiltin = Boolean(rule?.is_builtin);

  const [name, setName] = useState<string>(rule?.name ?? '');
  const [metric, setMetric] = useState<AlertMetric>(rule?.metric ?? 'cpu_pct');
  const [operator, setOperator] = useState<AlertOperator>(rule?.operator ?? '>');
  const [thresholdInput, setThresholdInput] = useState<string>(rule ? String(rule.threshold) : '90');
  const [durationSecInput, setDurationSecInput] = useState<string>(rule ? String(rule.duration_sec) : '60');
  const [severity, setSeverity] = useState<AlertSeverity>(rule?.severity ?? 'warning');
  const [enabled, setEnabled] = useState<boolean>(rule ? rule.enabled : true);
  const [clearMute, setClearMute] = useState<boolean>(false);
  const [validationError, setValidationError] = useState<string | null>(null);

  const isDirty = isEdit
    ? name !== (rule?.name ?? '') ||
      metric !== (rule?.metric ?? 'cpu_pct') ||
      operator !== (rule?.operator ?? '>') ||
      thresholdInput !== String(rule?.threshold ?? 90) ||
      durationSecInput !== String(rule?.duration_sec ?? 60) ||
      severity !== (rule?.severity ?? 'warning') ||
      enabled !== (rule?.enabled ?? true) ||
      clearMute
    : name.trim() !== '' || thresholdInput !== '90' || durationSecInput !== '60';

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
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      if (clearMute) {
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

  const isPending = createMutation.isPending || patchMutation.isPending;
  const activeError = createMutation.error ?? patchMutation.error;
  const apiErr = activeError ? extractAlertApiError(activeError) : null;

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setValidationError(null);

    const trimmedName = name.trim();
    if (!trimmedName || trimmedName.length > 128) {
      setValidationError(t('alerts.ruleDrawer.valNameLength'));
      return;
    }
    if (hasControlChars(trimmedName)) {
      setValidationError(t('alerts.ruleDrawer.valNameControl'));
      return;
    }

    const trimmedThreshold = thresholdInput.trim();
    if (trimmedThreshold === '') {
      setValidationError(t('alerts.ruleDrawer.valThresholdRequired'));
      return;
    }
    const threshold = Number(trimmedThreshold);
    if (!Number.isFinite(threshold)) {
      setValidationError(t('alerts.ruleDrawer.valThresholdFinite'));
      return;
    }

    const trimmedDurationSec = durationSecInput.trim();
    if (trimmedDurationSec === '') {
      setValidationError(t('alerts.ruleDrawer.valDurationRequired'));
      return;
    }
    if (!/^\d+$/.test(trimmedDurationSec)) {
      setValidationError(t('alerts.ruleDrawer.valDurationInteger'));
      return;
    }
    const durationSec = Number(trimmedDurationSec);
    if (!Number.isSafeInteger(durationSec) || durationSec < 0) {
      setValidationError(t('alerts.ruleDrawer.valDurationInteger'));
      return;
    }

    if (isEdit && rule) {
      const patch: PatchAlertRuleRequest = {
        name: trimmedName,
        threshold,
        duration_sec: durationSec,
        severity,
        enabled,
      };
      if (!isBuiltin) {
        patch.metric = metric;
        patch.operator = operator;
      }
      if (clearMute) {
        patch.muted_until = null;
      }
      patchMutation.mutate({ id: rule.id, patch });
      return;
    }

    createMutation.mutate({
      name: trimmedName,
      metric,
      operator,
      threshold,
      duration_sec: durationSec,
      severity,
      enabled,
    });
  };

  const selectedMetricMeta = ALERT_METRIC_OPTIONS.find((item) => item.value === metric);

  return (
    <Drawer
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      side="right"
      width={480}
      title={
        isEdit
          ? t('alerts.ruleDrawer.titleEdit', { name: rule?.name ?? '' })
          : t('alerts.ruleDrawer.titleCreate')
      }
      subtitle={isBuiltin ? t('alerts.ruleDrawer.subtitleBuiltin') : t('alerts.ruleDrawer.subtitleCustom')}
      closeLabel={t('alerts.ruleDrawer.closeLabel')}
      dirty={isDirty && !isPending}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      footer={({ requestClose }) => (
        <>
          <Button variant="secondary" onClick={requestClose} disabled={isPending}>
            {t('alerts.ruleDrawer.cancel')}
          </Button>
          <Button type="submit" form="rule-builder-form" variant="primary" loading={isPending}>
            {isEdit ? t('alerts.ruleDrawer.save') : t('alerts.ruleDrawer.create')}
          </Button>
        </>
      )}
    >
      <form id="rule-builder-form" noValidate onSubmit={handleSubmit} className="flex flex-col gap-4">
        {isBuiltin ? (
          <InlineAlertBanner
            severity="info"
            code={t('alerts.ruleDrawer.builtinBannerCode')}
            message={t('alerts.ruleDrawer.builtinBannerMessage')}
          />
        ) : null}

        {validationError ? <InlineAlertBanner severity="error" message={validationError} /> : null}
        {apiErr ? (
          <InlineAlertBanner
            severity="error"
            code={apiErr.code}
            message={apiErr.message}
            retryAfterSec={apiErr.retryAfterSec}
          />
        ) : null}

        <FormField id="rule-name" label={t('alerts.ruleDrawer.nameLabel')} required>
          <TextInput
            id="rule-name"
            name="name"
            type="text"
            maxLength={128}
            autoComplete="off"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t('alerts.ruleDrawer.namePlaceholder')}
          />
        </FormField>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField
            id="rule-metric"
            label={t('alerts.ruleDrawer.metricLabel')}
            required
            helperText={isBuiltin ? t('alerts.ruleDrawer.immutableHelper') : selectedMetricMeta?.helper}
          >
            <div className="relative">
              <Select
                id="rule-metric"
                name="metric"
                value={metric}
                disabled={isBuiltin}
                onChange={(e) => setMetric(e.target.value as AlertMetric)}
              >
                {ALERT_METRIC_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </Select>
              {isBuiltin ? (
                <span
                  aria-hidden="true"
                  className="pointer-events-none absolute top-1/2 right-8 -translate-y-1/2 text-fg-secondary"
                >
                  <Lock size={14} />
                </span>
              ) : null}
            </div>
          </FormField>

          <FormField
            id="rule-operator"
            label={t('alerts.ruleDrawer.operatorLabel')}
            required
            helperText={isBuiltin ? t('alerts.ruleDrawer.immutableHelper') : undefined}
          >
            <div className="relative">
              <Select
                id="rule-operator"
                name="operator"
                value={operator}
                disabled={isBuiltin}
                onChange={(e) => setOperator(e.target.value as AlertOperator)}
              >
                {ALERT_OPERATOR_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </Select>
              {isBuiltin ? (
                <span
                  aria-hidden="true"
                  className="pointer-events-none absolute top-1/2 right-8 -translate-y-1/2 text-fg-secondary"
                >
                  <Lock size={14} />
                </span>
              ) : null}
            </div>
          </FormField>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField
            id="rule-threshold"
            label={t('alerts.ruleDrawer.thresholdLabel', { unit: selectedMetricMeta?.unit ?? 'value' })}
            required
          >
            <TextInput
              id="rule-threshold"
              name="threshold"
              type="number"
              step="any"
              monospace
              value={thresholdInput}
              onChange={(e) => setThresholdInput(e.target.value)}
            />
          </FormField>

          <FormField
            id="rule-duration-sec"
            label={t('alerts.ruleDrawer.durationLabel')}
            required
            helperText={t('alerts.ruleDrawer.durationHelper')}
          >
            <TextInput
              id="rule-duration-sec"
              name="duration_sec"
              type="number"
              min={0}
              step={1}
              monospace
              value={durationSecInput}
              onChange={(e) => setDurationSecInput(e.target.value)}
            />
          </FormField>
        </div>

        <FormField id="rule-severity" label={t('alerts.ruleDrawer.severityLabel')} required>
          <Select
            id="rule-severity"
            name="severity"
            value={severity}
            onChange={(e) => setSeverity(e.target.value as AlertSeverity)}
          >
            {ALERT_SEVERITY_OPTIONS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </Select>
        </FormField>

        <label className="flex min-h-11 cursor-pointer items-center gap-2.5 rounded-md border border-line-hairline bg-input px-3 py-2.5">
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => setEnabled(e.target.checked)}
            className="size-4 accent-accent"
          />
          <span className="type-table text-fg">{t('alerts.ruleDrawer.enabledLabel')}</span>
        </label>

        {isEdit && rule?.muted_until ? (
          <label className="flex min-h-11 cursor-pointer items-start gap-2.5 rounded-md border border-warn/30 bg-warn-tint px-3 py-2.5">
            <input
              type="checkbox"
              checked={clearMute}
              onChange={(e) => setClearMute(e.target.checked)}
              className="mt-0.5 size-4 accent-warn"
            />
            <span className="flex flex-col gap-0.5">
              <span className="type-table text-fg">{t('alerts.ruleDrawer.clearMuteLabel')}</span>
              <span className="type-mono-sm text-warn">
                {t('alerts.ruleDrawer.clearMuteHelper', { time: formatUtcTimestamp(rule.muted_until) })}
              </span>
            </span>
          </label>
        ) : null}
      </form>
    </Drawer>
  );
}

export function RuleBuilderDrawer({ open, onOpenChange, rule = null }: RuleBuilderDrawerProps) {
  if (!open) return null;
  return <RuleBuilderForm rule={rule} onClose={() => onOpenChange(false)} />;
}

export const RuleBuilderModal = RuleBuilderDrawer;
