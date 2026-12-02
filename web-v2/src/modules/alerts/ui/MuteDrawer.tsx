import { useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { AlertMutePreset, AlertRuleDTO, CreateAlertMuteRequest, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  Drawer,
  FormField,
  InlineAlertBanner,
  SegmentedControl,
  Select,
  TextInput,
  useToast,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { alertsMutations } from '../api/alerts.mutations';
import { alertsKeys } from '../api/alerts.queries';
import {
  ALERT_MUTE_PRESETS,
  MAX_MUTE_DURATION_SEC,
  defaultUntilInputValue,
  extractAlertApiError,
  hasControlChars,
  parseUtcUntilTimestamp,
} from '../model/alertMetadata';

export interface MuteDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  rules: readonly AlertRuleDTO[];
  nodes: readonly NodeDTO[];
  initialRuleId?: number | null;
  initialNodeId?: number | null;
}

export type MuteModalProps = MuteDrawerProps;

type CustomMode = 'duration' | 'until';

interface MuteDrawerFormProps {
  rules: readonly AlertRuleDTO[];
  nodes: readonly NodeDTO[];
  initialRuleId: number | null;
  initialNodeId: number | null;
  onClose: () => void;
}

function MuteDrawerForm({ rules, nodes, initialRuleId, initialNodeId, onClose }: MuteDrawerFormProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [ruleId, setRuleId] = useState<string>(initialRuleId ? String(initialRuleId) : '');
  const [nodeId, setNodeId] = useState<string>(initialNodeId ? String(initialNodeId) : '');
  const [preset, setPreset] = useState<AlertMutePreset>('1h');
  const [customMode, setCustomMode] = useState<CustomMode>('duration');
  const [durationSecInput, setDurationSecInput] = useState<string>('3600');
  const [untilInput, setUntilInput] = useState<string>(() => defaultUntilInputValue());
  const [reason, setReason] = useState<string>('');
  const [validationError, setValidationError] = useState<string | null>(null);

  const isDirty =
    ruleId !== (initialRuleId ? String(initialRuleId) : '') ||
    nodeId !== (initialNodeId ? String(initialNodeId) : '') ||
    preset !== '1h' ||
    reason.trim() !== '';

  const createMutation = useMutation({
    ...alertsMutations.createMute(),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.mutes() });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      toast({
        severity: 'success',
        title: t('alerts.muteDrawer.toastTitle'),
        description:
          preset === 'until_resolved'
            ? t('alerts.muteDrawer.toastUntilResolved')
            : t('alerts.muteDrawer.toastTimed'),
      });
      onClose();
    },
  });

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setValidationError(null);

    const parsedRuleId = ruleId ? Number.parseInt(ruleId, 10) : null;
    const parsedNodeId = nodeId ? Number.parseInt(nodeId, 10) : null;

    if (!parsedRuleId && !parsedNodeId) {
      setValidationError(t('alerts.muteDrawer.valTargetRequired'));
      return;
    }

    const trimmedReason = reason.trim();
    if (trimmedReason.length > 256) {
      setValidationError(t('alerts.muteDrawer.valReasonLength'));
      return;
    }
    if (hasControlChars(trimmedReason)) {
      setValidationError(t('alerts.muteDrawer.valReasonControl'));
      return;
    }

    const payload: CreateAlertMuteRequest = { preset };
    if (parsedRuleId && parsedRuleId > 0) payload.rule_id = parsedRuleId;
    if (parsedNodeId && parsedNodeId > 0) payload.node_id = parsedNodeId;
    if (trimmedReason) payload.reason = trimmedReason;

    if (preset === 'custom') {
      if (customMode === 'duration') {
        const parsedSec = Number(durationSecInput.trim());
        if (!Number.isInteger(parsedSec) || parsedSec < 1 || parsedSec > MAX_MUTE_DURATION_SEC) {
          setValidationError(
            t('alerts.muteDrawer.valDurationRange', {
              max: MAX_MUTE_DURATION_SEC.toLocaleString('en-US'),
            }),
          );
          return;
        }
        payload.duration_sec = parsedSec;
      } else {
        const rawUntil = untilInput.trim();
        const parsedTs = parseUtcUntilTimestamp(rawUntil);
        if (!rawUntil || Number.isNaN(parsedTs)) {
          setValidationError(t('alerts.muteDrawer.valUntilFormat'));
          return;
        }
        const now = Date.now();
        if (parsedTs <= now) {
          setValidationError(t('alerts.muteDrawer.valUntilFuture'));
          return;
        }
        if (parsedTs - now > MAX_MUTE_DURATION_SEC * 1000) {
          setValidationError(t('alerts.muteDrawer.valUntilMax'));
          return;
        }
        payload.until = new Date(parsedTs).toISOString();
      }
    }

    createMutation.mutate(payload);
  };

  const apiErr = createMutation.error ? extractAlertApiError(createMutation.error) : null;

  return (
    <Drawer
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      side="right"
      width={480}
      title={t('alerts.muteDrawer.title')}
      subtitle={t('alerts.muteDrawer.subtitle')}
      closeLabel={t('alerts.muteDrawer.closeLabel')}
      dirty={isDirty && !createMutation.isPending}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      footer={({ requestClose }) => (
        <>
          <Button variant="secondary" onClick={requestClose} disabled={createMutation.isPending}>
            {t('alerts.muteDrawer.cancel')}
          </Button>
          <Button type="submit" form="create-mute-form" variant="primary" loading={createMutation.isPending}>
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

          <FormField id="mute-rule-id" label={t('alerts.muteDrawer.ruleLabel')} optional>
            <Select
              id="mute-rule-id"
              name="rule_id"
              value={ruleId}
              onChange={(e) => setRuleId(e.target.value)}
            >
              <option value="">{t('alerts.muteDrawer.ruleAllOption')}</option>
              {rules.map((rule) => (
                <option key={rule.id} value={String(rule.id)}>
                  {rule.name} ({rule.metric} {rule.operator} {rule.threshold})
                </option>
              ))}
            </Select>
          </FormField>

          <FormField id="mute-node-id" label={t('alerts.muteDrawer.nodeLabel')} optional>
            <Select
              id="mute-node-id"
              name="node_id"
              value={nodeId}
              onChange={(e) => setNodeId(e.target.value)}
            >
              <option value="">{t('alerts.muteDrawer.nodeAllOption')}</option>
              {nodes.map((node) => (
                <option key={node.id} value={String(node.id)}>
                  {node.name} ({node.public_ipv4 || node.public_domain || node.agent_addr})
                </option>
              ))}
            </Select>
          </FormField>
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
                    'waygate-touch-target min-h-11 rounded-full border px-3 text-[0.8125rem] font-medium transition-[background-color,border-color,color] duration-150 ease-out',
                    selected
                      ? 'waygate-pill-active border-accent-signal/60 text-fg'
                      : 'border-line-control bg-input text-fg-secondary hover:border-line-control-hover hover:text-fg',
                  )}
                >
                  {item.label}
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
              <FormField
                id="mute-duration-sec"
                label={t('alerts.muteDrawer.durationLabel')}
                required
                helperText={t('alerts.muteDrawer.durationHelper')}
              >
                <TextInput
                  id="mute-duration-sec"
                  name="duration_sec"
                  type="number"
                  min={1}
                  max={MAX_MUTE_DURATION_SEC}
                  step={1}
                  monospace
                  value={durationSecInput}
                  onChange={(e) => setDurationSecInput(e.target.value)}
                  placeholder="3600"
                />
              </FormField>
            ) : (
              <FormField
                id="mute-until"
                label={t('alerts.muteDrawer.untilLabel')}
                required
                helperText={t('alerts.muteDrawer.untilHelper')}
              >
                <TextInput
                  id="mute-until"
                  name="until"
                  type="text"
                  monospace
                  spellCheck={false}
                  autoComplete="off"
                  value={untilInput}
                  onChange={(e) => setUntilInput(e.target.value)}
                  placeholder="2026-12-05T12:00:00Z…"
                />
              </FormField>
            )}
          </div>
        ) : null}

        <FormField
          id="mute-reason"
          label={t('alerts.muteDrawer.reasonLabel')}
          optional
          helperText={t('alerts.muteDrawer.reasonHelper')}
        >
          <TextInput
            id="mute-reason"
            name="reason"
            type="text"
            maxLength={256}
            autoComplete="off"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder={t('alerts.muteDrawer.reasonPlaceholder')}
          />
        </FormField>
      </form>
    </Drawer>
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
