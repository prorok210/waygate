import { useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { alertsApi, queryKeys } from '../../api/queries';
import type {
  AlertMetric,
  AlertOperator,
  AlertRuleDTO,
  AlertSeverity,
  CreateAlertRuleRequest,
  PatchAlertRuleRequest,
} from '../../api/types';
import { Lock } from '../../components/icons';
import {
  Button,
  FormField,
  InlineAlertBanner,
  Select,
  SlideOverInspector,
  TextInput,
  useToast,
} from '../../components/ui';
import {
  ALERT_METRIC_OPTIONS,
  ALERT_OPERATOR_OPTIONS,
  ALERT_SEVERITY_OPTIONS,
  extractApiError,
  formatUtcTimestamp,
  hasControlChars,
} from './alertMetadata';

export interface RuleBuilderModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  rule?: AlertRuleDTO | null;
}

interface RuleBuilderFormProps {
  rule: AlertRuleDTO | null;
  onClose: () => void;
}

function RuleBuilderForm({ rule, onClose }: RuleBuilderFormProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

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
    mutationFn: (payload: CreateAlertRuleRequest) => alertsApi.createRule(payload),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.rules() });
      toast({
        severity: 'success',
        title: 'Custom alert rule created',
        description: `${created.name} is now active in the rule evaluator.`,
      });
      onClose();
    },
  });

  const patchMutation = useMutation({
    mutationFn: (payload: PatchAlertRuleRequest) => alertsApi.patchRule(rule!.id, payload),
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.rules() });
      if (clearMute) {
        void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.mutes() });
      }
      toast({
        severity: 'success',
        title: 'Alert rule updated',
        description: `Saved changes for ${updated.name}.`,
      });
      onClose();
    },
  });

  const isPending = createMutation.isPending || patchMutation.isPending;
  const activeError = createMutation.error ?? patchMutation.error;
  const apiErr = activeError ? extractApiError(activeError) : null;

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setValidationError(null);

    const trimmedName = name.trim();
    if (!trimmedName || trimmedName.length > 128) {
      setValidationError('Rule name must be between 1 and 128 characters.');
      return;
    }
    if (hasControlChars(trimmedName)) {
      setValidationError('Rule name cannot contain control characters.');
      return;
    }

    const trimmedThreshold = thresholdInput.trim();
    if (trimmedThreshold === '') {
      setValidationError('Threshold is required.');
      return;
    }
    const threshold = Number(trimmedThreshold);
    if (!Number.isFinite(threshold)) {
      setValidationError('Threshold must be a valid finite number.');
      return;
    }

    const trimmedDurationSec = durationSecInput.trim();
    if (trimmedDurationSec === '') {
      setValidationError('Pending duration (sec) is required.');
      return;
    }
    if (!/^\d+$/.test(trimmedDurationSec)) {
      setValidationError('Pending duration (sec) must be an integer greater than or equal to 0.');
      return;
    }
    const durationSec = Number(trimmedDurationSec);
    if (!Number.isSafeInteger(durationSec) || durationSec < 0) {
      setValidationError('Pending duration (sec) must be an integer greater than or equal to 0.');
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
      patchMutation.mutate(patch);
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
    <SlideOverInspector
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={480}
      title={isEdit ? `Edit Rule · ${rule?.name ?? ''}` : 'New Custom Alert Rule'}
      subtitle={
        isBuiltin
          ? 'Built-in system rule · Metric and operator are locked'
          : 'Evaluate node or transit metrics against a threshold'
      }
      dirty={isDirty && !isPending}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={isPending}>
            Cancel
          </Button>
          <Button type="submit" form="rule-builder-form" variant="primary" loading={isPending}>
            {isEdit ? 'Save Rule' : 'Create Rule'}
          </Button>
        </>
      }
    >
      <form id="rule-builder-form" noValidate onSubmit={handleSubmit} className="flex flex-col gap-4">
        {isBuiltin ? (
          <InlineAlertBanner
            severity="info"
            code="Built-in"
            message="Immutable on built-in rules: metric and operator cannot be changed. You can still adjust name, threshold, duration, severity, or disable the rule."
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

        <FormField id="rule-name" label="Rule Name" required>
          <TextInput
            id="rule-name"
            name="name"
            type="text"
            maxLength={128}
            autoComplete="off"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="High CPU sustained > 85%…"
          />
        </FormField>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField
            id="rule-metric"
            label="Metric"
            required
            helperText={isBuiltin ? 'Immutable on built-in rules' : selectedMetricMeta?.helper}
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
                  className="pointer-events-none absolute top-1/2 right-8 -translate-y-1/2 text-[#A0A4B8]"
                >
                  <Lock size={14} />
                </span>
              ) : null}
            </div>
          </FormField>

          <FormField
            id="rule-operator"
            label="Operator"
            required
            helperText={isBuiltin ? 'Immutable on built-in rules' : undefined}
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
                  className="pointer-events-none absolute top-1/2 right-8 -translate-y-1/2 text-[#A0A4B8]"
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
            label={`Threshold (${selectedMetricMeta?.unit ?? 'value'})`}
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
            label="Pending Duration (sec)"
            required
            helperText="Seconds condition must hold before firing (0 = immediate)"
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

        <FormField id="rule-severity" label="Severity" required>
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

        <label className="flex cursor-pointer items-center gap-2.5 rounded-[12px] border border-white/8 bg-[#0D0D14] px-3 py-2.5">
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => setEnabled(e.target.checked)}
            className="size-4 accent-[#7B61FF]"
          />
          <span className="type-table text-[#F8FAFC]">Rule enabled in evaluator</span>
        </label>

        {isEdit && rule?.muted_until ? (
          <label className="flex cursor-pointer items-start gap-2.5 rounded-[12px] border border-[#FBBF24]/30 bg-[#2D2514] px-3 py-2.5">
            <input
              type="checkbox"
              checked={clearMute}
              onChange={(e) => setClearMute(e.target.checked)}
              className="mt-0.5 size-4 accent-[#FBBF24]"
            />
            <span className="flex flex-col gap-0.5">
              <span className="type-table text-[#F8FAFC]">Clear active mute deadline</span>
              <span className="type-mono-sm text-[#FBBF24]">
                Currently muted until {formatUtcTimestamp(rule.muted_until)}
              </span>
            </span>
          </label>
        ) : null}
      </form>
    </SlideOverInspector>
  );
}

export function RuleBuilderModal({ open, onOpenChange, rule = null }: RuleBuilderModalProps) {
  if (!open) return null;
  return <RuleBuilderForm rule={rule} onClose={() => onOpenChange(false)} />;
}
