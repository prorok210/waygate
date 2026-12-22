import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  Dialog,
  FormField,
  InlineAlertBanner,
  PillLabel,
  SegmentedControl,
  Select,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useMuteForm } from '../hooks/useMuteForm';
import { ALERT_MUTE_PRESETS, MAX_MUTE_DURATION_SEC } from '../model/alertMetadata';

export interface MuteDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  rules: readonly Schemas['AlertRuleDTO'][];
  nodes: readonly Schemas['NodeDTO'][];
  initialRuleId?: number | null;
  initialNodeId?: number | null;
}

export type MuteModalProps = MuteDrawerProps;

interface MuteDrawerFormProps {
  rules: readonly Schemas['AlertRuleDTO'][];
  nodes: readonly Schemas['NodeDTO'][];
  initialRuleId: number | null;
  initialNodeId: number | null;
  onClose: () => void;
}

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

function MuteDrawerForm({ rules, nodes, initialRuleId, initialNodeId, onClose }: MuteDrawerFormProps) {
  const { t } = useI18n();
  const {
    form,
    preset,
    customMode,
    setPreset,
    setCustomMode,
    isDirty,
    isPending,
    validationError,
    apiErr,
    handleSubmit,
  } = useMuteForm({ initialRuleId, initialNodeId, onClose });

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="md"
      title={t('alerts.muteDrawer.title')}
      description={t('alerts.muteDrawer.subtitle')}
      closeLabel={t('alerts.muteDrawer.closeLabel')}
      dirty={isDirty && !isPending}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      footer={({ requestClose }) => (
        <>
          <Button variant="secondary" onClick={requestClose} disabled={isPending}>
            {t('alerts.muteDrawer.cancel')}
          </Button>
          <Button type="submit" form="create-mute-form" variant="primary" loading={isPending}>
            {t('alerts.muteDrawer.submit')}
          </Button>
        </>
      )}
    >
      <form id="create-mute-form" noValidate onSubmit={handleSubmit} className="flex flex-col gap-4">
        {validationError ? <InlineAlertBanner severity="error" message={validationError} /> : null}
        {apiErr ? (
          <InlineAlertBanner
            severity="error"
            code={apiErr.code}
            message={apiErr.message}
            retryAfterSec={apiErr.retryAfterSec}
          />
        ) : null}

        <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface p-3.5">
          <p className="type-meta text-fg-secondary">{t('alerts.muteDrawer.targetHint')}</p>

          <form.Field name="ruleId">
            {(field) => (
              <FormField
                id="mute-rule-id"
                label={t('alerts.muteDrawer.ruleLabel')}
                optional
                optionalLabel={t('common.optional')}
              >
                <Select
                  id="mute-rule-id"
                  name="rule_id"
                  value={field.state.value}
                  onChange={(e) => field.handleChange(e.target.value)}
                >
                  <option value="">{t('alerts.muteDrawer.ruleAllOption')}</option>
                  {rules.map((rule) => (
                    <option key={rule.id} value={String(rule.id)}>
                      {rule.name} ({rule.metric} {rule.operator} {rule.threshold})
                    </option>
                  ))}
                </Select>
              </FormField>
            )}
          </form.Field>

          <form.Field name="nodeId">
            {(field) => (
              <FormField
                id="mute-node-id"
                label={t('alerts.muteDrawer.nodeLabel')}
                optional
                optionalLabel={t('common.optional')}
              >
                <Select
                  id="mute-node-id"
                  name="node_id"
                  value={field.state.value}
                  onChange={(e) => field.handleChange(e.target.value)}
                >
                  <option value="">{t('alerts.muteDrawer.nodeAllOption')}</option>
                  {nodes.map((node) => (
                    <option key={node.id} value={String(node.id)}>
                      {node.name} ({node.public_ipv4 || node.public_domain || node.agent_addr})
                    </option>
                  ))}
                </Select>
              </FormField>
            )}
          </form.Field>
        </div>

        <div className="flex flex-col gap-2">
          <span className="type-table text-fg">{t('alerts.muteDrawer.presetHeading')}</span>
          <div
            role="radiogroup"
            aria-label={t('alerts.muteDrawer.presetGroupLabel')}
            className="grid grid-cols-3 gap-2"
          >
            {ALERT_MUTE_PRESETS.map((item) => {
              const selected = preset === item.value;
              return (
                <button
                  key={item.value}
                  type="button"
                  role="radio"
                  aria-checked={selected}
                  onClick={() => setPreset(item.value)}
                  className={cn(
                    'waygate-touch-target waygate-pill inline-flex min-h-11 items-center justify-center rounded-full border px-3 text-[0.8125rem] leading-none font-medium transition-[background-color,border-color,color] duration-150 ease-out',
                    selected
                      ? 'waygate-pill-active border-accent-signal/60 text-fg'
                      : 'border-line-control bg-input text-fg-secondary hover:border-line-control-hover hover:text-fg',
                  )}
                >
                  <PillLabel>{t(`alerts.muteDrawer.presets.${item.value}`)}</PillLabel>
                </button>
              );
            })}
          </div>
        </div>

        {preset === 'custom' ? (
          <div className="flex flex-col gap-3 rounded-md border border-accent-signal/30 bg-input p-3.5">
            <SegmentedControl
              aria-label={t('alerts.muteDrawer.customModeLabel')}
              value={customMode}
              onValueChange={setCustomMode}
              size="sm"
              options={[
                { value: 'duration', label: t('alerts.muteDrawer.customDurationOption') },
                { value: 'until', label: t('alerts.muteDrawer.customUntilOption') },
              ]}
            />

            {customMode === 'duration' ? (
              <form.Field name="durationSecInput">
                {(field) => {
                  const error = firstErrorString(field.state.meta.errors);
                  return (
                    <FormField
                      id="mute-duration-sec"
                      label={t('alerts.muteDrawer.durationLabel')}
                      required
                      helperText={t('alerts.muteDrawer.durationHelper')}
                      error={error}
                    >
                      <TextInput
                        id="mute-duration-sec"
                        name="duration_sec"
                        type="number"
                        min={1}
                        max={MAX_MUTE_DURATION_SEC}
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
                        placeholder="3600"
                      />
                    </FormField>
                  );
                }}
              </form.Field>
            ) : (
              <form.Field name="untilInput">
                {(field) => {
                  const error = firstErrorString(field.state.meta.errors);
                  return (
                    <FormField
                      id="mute-until"
                      label={t('alerts.muteDrawer.untilLabel')}
                      required
                      helperText={t('alerts.muteDrawer.untilHelper')}
                      error={error}
                    >
                      <TextInput
                        id="mute-until"
                        name="until"
                        type="text"
                        monospace
                        spellCheck={false}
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
                        placeholder="2026-12-05T12:00:00Z…"
                      />
                    </FormField>
                  );
                }}
              </form.Field>
            )}
          </div>
        ) : null}

        <form.Field name="reason">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField
                id="mute-reason"
                label={t('alerts.muteDrawer.reasonLabel')}
                optional
                optionalLabel={t('common.optional')}
                helperText={t('alerts.muteDrawer.reasonHelper')}
                error={error}
              >
                <TextInput
                  id="mute-reason"
                  name="reason"
                  type="text"
                  maxLength={256}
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
                  placeholder={t('alerts.muteDrawer.reasonPlaceholder')}
                />
              </FormField>
            );
          }}
        </form.Field>
      </form>
    </Dialog>
  );
}

export function MuteDrawer({
  open,
  onOpenChange,
  rules,
  nodes,
  initialRuleId = null,
  initialNodeId = null,
}: MuteDrawerProps) {
  if (!open) return null;
  return (
    <MuteDrawerForm
      rules={rules}
      nodes={nodes}
      initialRuleId={initialRuleId}
      initialNodeId={initialNodeId}
      onClose={() => onOpenChange(false)}
    />
  );
}

export const MuteModal = MuteDrawer;
