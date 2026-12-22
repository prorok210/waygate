import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { Button, Dialog, FormField, InlineAlertBanner, Lock, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useRuleBuilderForm } from '../hooks/useRuleBuilderForm';
import { ALERT_METRIC_OPTIONS, ALERT_OPERATOR_OPTIONS, ALERT_SEVERITY_OPTIONS } from '../model/alertMetadata';

export interface RuleBuilderDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  rule?: Schemas['AlertRuleDTO'] | null;
}

export type RuleBuilderModalProps = RuleBuilderDrawerProps;

interface RuleBuilderFormProps {
  rule: Schemas['AlertRuleDTO'] | null;
  onClose: () => void;
}

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

function RuleBuilderForm({ rule, onClose }: RuleBuilderFormProps) {
  const { t } = useI18n();
  const { form, isEdit, isBuiltin, isDirty, isPending, apiErr, selectedMetricMeta, handleSubmit } =
    useRuleBuilderForm({ rule, onClose });

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="md"
      title={
        isEdit
          ? t('alerts.ruleDrawer.titleEdit', { name: rule?.name ?? '' })
          : t('alerts.ruleDrawer.titleCreate')
      }
      description={isBuiltin ? t('alerts.ruleDrawer.subtitleBuiltin') : t('alerts.ruleDrawer.subtitleCustom')}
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

        {apiErr ? (
          <InlineAlertBanner
            severity="error"
            code={apiErr.code}
            message={apiErr.message}
            retryAfterSec={apiErr.retryAfterSec}
          />
        ) : null}

        <form.Field name="name">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField id="rule-name" label={t('alerts.ruleDrawer.nameLabel')} required error={error}>
                <TextInput
                  id="rule-name"
                  name="name"
                  type="text"
                  maxLength={128}
                  autoComplete="off"
                  hasError={Boolean(error)}
                  value={field.state.value}
                  onChange={(e) => {
                    field.handleChange(e.target.value);
                    if (field.state.meta.errorMap.onSubmit) {
                      field.setMeta((prev) => ({
                        ...prev,
                        errorMap: { ...prev.errorMap, onSubmit: undefined },
                      }));
                    }
                  }}
                  placeholder={t('alerts.ruleDrawer.namePlaceholder')}
                />
              </FormField>
            );
          }}
        </form.Field>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <form.Field name="metric">
            {(field) => (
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
                    value={field.state.value}
                    disabled={isBuiltin}
                    onChange={(e) => field.handleChange(e.target.value as Schemas['AlertMetric'])}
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
            )}
          </form.Field>

          <form.Field name="operator">
            {(field) => (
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
                    value={field.state.value}
                    disabled={isBuiltin}
                    onChange={(e) => field.handleChange(e.target.value as Schemas['AlertOperator'])}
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
            )}
          </form.Field>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <form.Field name="thresholdInput">
            {(field) => {
              const error = firstErrorString(field.state.meta.errors);
              return (
                <FormField
                  id="rule-threshold"
                  label={t('alerts.ruleDrawer.thresholdLabel', { unit: selectedMetricMeta?.unit ?? 'value' })}
                  required
                  error={error}
                >
                  <TextInput
                    id="rule-threshold"
                    name="threshold"
                    type="number"
                    step="any"
                    monospace
                    hasError={Boolean(error)}
                    value={field.state.value}
                    onChange={(e) => {
                      field.handleChange(e.target.value);
                      if (field.state.meta.errorMap.onSubmit) {
                        field.setMeta((prev) => ({
                          ...prev,
                          errorMap: { ...prev.errorMap, onSubmit: undefined },
                        }));
                      }
                    }}
                  />
                </FormField>
              );
            }}
          </form.Field>

          <form.Field name="durationSecInput">
            {(field) => {
              const error = firstErrorString(field.state.meta.errors);
              return (
                <FormField
                  id="rule-duration-sec"
                  label={t('alerts.ruleDrawer.durationLabel')}
                  required
                  helperText={t('alerts.ruleDrawer.durationHelper')}
                  error={error}
                >
                  <TextInput
                    id="rule-duration-sec"
                    name="duration_sec"
                    type="number"
                    min={0}
                    step={1}
                    monospace
                    hasError={Boolean(error)}
                    value={field.state.value}
                    onChange={(e) => {
                      field.handleChange(e.target.value);
                      if (field.state.meta.errorMap.onSubmit) {
                        field.setMeta((prev) => ({
                          ...prev,
                          errorMap: { ...prev.errorMap, onSubmit: undefined },
                        }));
                      }
                    }}
                  />
                </FormField>
              );
            }}
          </form.Field>
        </div>

        <form.Field name="severity">
          {(field) => (
            <FormField id="rule-severity" label={t('alerts.ruleDrawer.severityLabel')} required>
              <Select
                id="rule-severity"
                name="severity"
                value={field.state.value}
                onChange={(e) => field.handleChange(e.target.value as Schemas['AlertSeverity'])}
              >
                {ALERT_SEVERITY_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </Select>
            </FormField>
          )}
        </form.Field>

        <form.Field name="enabled">
          {(field) => (
            <label className="flex min-h-11 cursor-pointer items-center gap-2.5 rounded-md border border-line-hairline bg-input px-3 py-2.5">
              <input
                type="checkbox"
                checked={field.state.value}
                onChange={(e) => field.handleChange(e.target.checked)}
                className="size-4 accent-accent"
              />
              <span className="type-table text-fg">{t('alerts.ruleDrawer.enabledLabel')}</span>
            </label>
          )}
        </form.Field>

        {isEdit && rule?.muted_until ? (
          <form.Field name="clearMute">
            {(field) => (
              <label className="flex min-h-11 cursor-pointer items-start gap-2.5 rounded-md border border-warn/30 bg-warn-tint px-3 py-2.5">
                <input
                  type="checkbox"
                  checked={field.state.value}
                  onChange={(e) => field.handleChange(e.target.checked)}
                  className="mt-0.5 size-4 accent-warn"
                />
                <span className="flex flex-col gap-0.5">
                  <span className="type-table text-fg">{t('alerts.ruleDrawer.clearMuteLabel')}</span>
                  <span className="type-mono-sm text-warn">
                    {t('alerts.ruleDrawer.clearMuteHelper', { time: formatUtcTimestamp(rule.muted_until!) })}
                  </span>
                </span>
              </label>
            )}
          </form.Field>
        ) : null}
      </form>
    </Dialog>
  );
}

export function RuleBuilderDrawer({ open, onOpenChange, rule = null }: RuleBuilderDrawerProps) {
  if (!open) return null;
  return <RuleBuilderForm rule={rule} onClose={() => onOpenChange(false)} />;
}

export const RuleBuilderModal = RuleBuilderDrawer;
