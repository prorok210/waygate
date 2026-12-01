import { useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { alertsApi, queryKeys } from '../../api/queries';
import type { AlertMutePreset, AlertRuleDTO, CreateAlertMuteRequest, NodeDTO } from '../../api/types';
import {
  Button,
  FormField,
  InlineAlertBanner,
  Select,
  SlideOverInspector,
  TextInput,
  useToast,
} from '../../components/ui';
import { cn } from '../../lib/cn';
import { ALERT_MUTE_PRESETS, MAX_MUTE_DURATION_SEC, extractApiError, hasControlChars } from './alertMetadata';

export interface MuteModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  rules: readonly AlertRuleDTO[];
  nodes: readonly NodeDTO[];
  initialRuleId?: number | null;
  initialNodeId?: number | null;
}

type CustomMode = 'duration' | 'until';

interface MuteModalFormProps {
  rules: readonly AlertRuleDTO[];
  nodes: readonly NodeDTO[];
  initialRuleId: number | null;
  initialNodeId: number | null;
  onClose: () => void;
}

function defaultUntilInputValue(): string {
  const inTwoHours = new Date(Date.now() + 2 * 3600 * 1000);
  return `${inTwoHours.toISOString().slice(0, 16)}:00Z`;
}

function parseUtcUntilTimestamp(rawUntil: string): number {
  const trimmed = rawUntil.trim();
  if (!trimmed) return Number.NaN;
  const isoWithoutTimezone = /^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?$/;
  const normalized = isoWithoutTimezone.test(trimmed) ? `${trimmed.replace(' ', 'T')}Z` : trimmed;
  return Date.parse(normalized);
}

function MuteModalForm({ rules, nodes, initialRuleId, initialNodeId, onClose }: MuteModalFormProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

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
    mutationFn: (payload: CreateAlertMuteRequest) => alertsApi.createMute(payload),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.mutes() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.rules() });
      toast({
        severity: 'success',
        title: 'Alert mute created',
        description:
          preset === 'until_resolved'
            ? 'Alerts matching this target are muted until resolved.'
            : 'Matching alerts are silenced for the configured window.',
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
      setValidationError('Select at least one target: an alert rule, a node, or both.');
      return;
    }

    const trimmedReason = reason.trim();
    if (trimmedReason.length > 256) {
      setValidationError('Reason must be 256 characters or fewer.');
      return;
    }
    if (hasControlChars(trimmedReason)) {
      setValidationError('Reason cannot contain control characters.');
      return;
    }

    const payload: CreateAlertMuteRequest = {
      preset,
    };
    if (parsedRuleId && parsedRuleId > 0) {
      payload.rule_id = parsedRuleId;
    }
    if (parsedNodeId && parsedNodeId > 0) {
      payload.node_id = parsedNodeId;
    }
    if (trimmedReason) {
      payload.reason = trimmedReason;
    }

    if (preset === 'custom') {
      if (customMode === 'duration') {
        const parsedSec = Number(durationSecInput.trim());
        if (!Number.isInteger(parsedSec) || parsedSec < 1 || parsedSec > MAX_MUTE_DURATION_SEC) {
          setValidationError(
            `Custom duration must be an integer between 1 and ${MAX_MUTE_DURATION_SEC.toLocaleString('en-US')} seconds (30 days).`,
          );
          return;
        }
        payload.duration_sec = parsedSec;
      } else {
        const rawUntil = untilInput.trim();
        const parsedTs = parseUtcUntilTimestamp(rawUntil);
        if (!rawUntil || Number.isNaN(parsedTs)) {
          setValidationError('Provide a valid RFC3339 or UTC date/time for "Until".');
          return;
        }
        const now = Date.now();
        if (parsedTs <= now) {
          setValidationError('Custom mute end time must be strictly in the future.');
          return;
        }
        if (parsedTs - now > MAX_MUTE_DURATION_SEC * 1000) {
          setValidationError('Custom mute end time cannot exceed 30 days from now.');
          return;
        }
        payload.until = new Date(parsedTs).toISOString();
      }
    }

    createMutation.mutate(payload);
  };

  const apiErr = createMutation.error ? extractApiError(createMutation.error) : null;

  return (
    <SlideOverInspector
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={480}
      title="Create Alert Mute"
      subtitle="Silence alert notifications for a rule, a node, or both"
      dirty={isDirty && !createMutation.isPending}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={createMutation.isPending}>
            Cancel
          </Button>
          <Button type="submit" form="create-mute-form" variant="primary" loading={createMutation.isPending}>
            Create Mute
          </Button>
        </>
      }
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

        <div className="flex flex-col gap-3 rounded-[12px] border border-white/8 bg-[#111118] p-3.5">
          <p className="type-meta text-[#A0A4B8]">
            Choose at least one target. Selecting both narrows the mute to that rule on that specific node.
          </p>

          <FormField id="mute-rule-id" label="Alert Rule" optional>
            <Select
              id="mute-rule-id"
              name="rule_id"
              value={ruleId}
              onChange={(e) => setRuleId(e.target.value)}
            >
              <option value="">All rules (node-wide mute)</option>
              {rules.map((rule) => (
                <option key={rule.id} value={String(rule.id)}>
                  {rule.name} ({rule.metric} {rule.operator} {rule.threshold})
                </option>
              ))}
            </Select>
          </FormField>

          <FormField id="mute-node-id" label="Target Node" optional>
            <Select
              id="mute-node-id"
              name="node_id"
              value={nodeId}
              onChange={(e) => setNodeId(e.target.value)}
            >
              <option value="">All nodes (rule-wide mute)</option>
              {nodes.map((node) => (
                <option key={node.id} value={String(node.id)}>
                  {node.name} ({node.public_ipv4 || node.public_domain || node.agent_addr})
                </option>
              ))}
            </Select>
          </FormField>
        </div>

        <div className="flex flex-col gap-2">
          <span className="type-table text-[#F8FAFC]">Duration Preset</span>
          <div role="radiogroup" aria-label="Mute duration preset" className="grid grid-cols-3 gap-2">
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
                    'waygate-touch-target h-10 rounded-full border px-3 text-[0.8125rem] font-medium transition-[background-color,border-color,color] duration-150 ease-out',
                    selected
                      ? 'waygate-pill-active border-[#9D86FF]/60 text-[#F8FAFC]'
                      : 'border-[#626780] bg-[#0D0D14] text-[#A0A4B8] hover:border-[#8388A6] hover:text-[#F8FAFC]',
                  )}
                >
                  {item.label}
                </button>
              );
            })}
          </div>
        </div>

        {preset === 'custom' ? (
          <div className="flex flex-col gap-3 rounded-[12px] border border-[#9D86FF]/30 bg-[#0D0D14] p-3.5">
            <div
              className="flex flex-wrap items-center gap-2"
              role="radiogroup"
              aria-label="Custom mute mode"
            >
              <button
                type="button"
                role="radio"
                aria-checked={customMode === 'duration'}
                onClick={() => setCustomMode('duration')}
                className={cn(
                  'h-8 rounded-full border px-3 text-[0.75rem] font-medium',
                  customMode === 'duration'
                    ? 'waygate-pill-active border-[#9D86FF]/60 text-[#F8FAFC]'
                    : 'border-white/12 bg-[#171721] text-[#A0A4B8] hover:text-[#F8FAFC]',
                )}
              >
                Duration (Seconds)
              </button>
              <button
                type="button"
                role="radio"
                aria-checked={customMode === 'until'}
                onClick={() => setCustomMode('until')}
                className={cn(
                  'h-8 rounded-full border px-3 text-[0.75rem] font-medium',
                  customMode === 'until'
                    ? 'waygate-pill-active border-[#9D86FF]/60 text-[#F8FAFC]'
                    : 'border-white/12 bg-[#171721] text-[#A0A4B8] hover:text-[#F8FAFC]',
                )}
              >
                Until Timestamp
              </button>
            </div>

            {customMode === 'duration' ? (
              <FormField
                id="mute-duration-sec"
                label="Duration (seconds)"
                required
                helperText="1 to 2,592,000 seconds (maximum 30 days)"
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
                label="Mute Until (UTC / ISO-8601)"
                required
                helperText="Must be strictly in the future and within 30 days (e.g. 2026-12-05T12:00:00Z)"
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
          label="Reason"
          optional
          helperText="Up to 256 characters, recorded in the Audit Log"
        >
          <TextInput
            id="mute-reason"
            name="reason"
            type="text"
            maxLength={256}
            autoComplete="off"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder="Planned kernel maintenance on edge-eu-01…"
          />
        </FormField>
      </form>
    </SlideOverInspector>
  );
}

export function MuteModal({
  open,
  onOpenChange,
  rules,
  nodes,
  initialRuleId = null,
  initialNodeId = null,
}: MuteModalProps) {
  if (!open) return null;
  return (
    <MuteModalForm
      rules={rules}
      nodes={nodes}
      initialRuleId={initialRuleId}
      initialNodeId={initialNodeId}
      onClose={() => onOpenChange(false)}
    />
  );
}
