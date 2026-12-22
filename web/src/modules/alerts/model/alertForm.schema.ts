import { z } from 'zod/mini';
import type {
  AlertMetric,
  AlertMutePreset,
  AlertOperator,
  AlertRuleDTO,
  AlertSeverity,
  CreateAlertMuteRequest,
  CreateAlertRuleRequest,
  PatchAlertRuleRequest,
} from '@/api/types';
import {
  MAX_MUTE_DURATION_SEC,
  defaultUntilInputValue,
  hasControlChars,
  parseUtcUntilTimestamp,
} from './alertMetadata';

export type AlertRuleFormErrorCode =
  | 'valNameLength'
  | 'valNameControl'
  | 'valThresholdRequired'
  | 'valThresholdFinite'
  | 'valDurationRequired'
  | 'valDurationInteger';

export type AlertMuteFormErrorCode =
  | 'valTargetRequired'
  | 'valReasonLength'
  | 'valReasonControl'
  | 'valDurationRange'
  | 'valUntilFormat'
  | 'valUntilFuture'
  | 'valUntilMax';

export type AlertMuteCustomMode = 'duration' | 'until';

export interface AlertRuleFormValues {
  name: string;
  metric: AlertMetric;
  operator: AlertOperator;
  thresholdInput: string;
  durationSecInput: string;
  severity: AlertSeverity;
  enabled: boolean;
  clearMute: boolean;
}

export function createAlertRuleFormDefaultValues(rule: AlertRuleDTO | null): AlertRuleFormValues {
  return {
    name: rule?.name ?? '',
    metric: rule?.metric ?? 'cpu_pct',
    operator: rule?.operator ?? '>',
    thresholdInput: rule ? String(rule.threshold) : '90',
    durationSecInput: rule ? String(rule.duration_sec) : '60',
    severity: rule?.severity ?? 'warning',
    enabled: rule ? rule.enabled : true,
    clearMute: false,
  };
}

const ALERT_METRIC_ENUM = z.enum([
  'cpu_pct',
  'mem_used_pct',
  'net_rx_bps',
  'net_tx_bps',
  'disk_used_pct',
  'load1',
  'node_down',
  'xray_down',
  'transit_down',
  'transit_degraded',
  'ip_unhealthy',
  'cert_expiry_days',
  'mirror_down',
  'mirror_cert_expiry_days',
]);

const ALERT_OPERATOR_ENUM = z.enum(['>', '>=', '<', '<=', '==']);
const ALERT_SEVERITY_ENUM = z.enum(['info', 'warning', 'critical']);
const ALERT_MUTE_PRESET_ENUM = z.enum(['15m', '1h', '8h', '24h', 'until_resolved', 'custom']);

export const alertRuleFormSchema = z
  .object({
    name: z.string(),
    metric: ALERT_METRIC_ENUM,
    operator: ALERT_OPERATOR_ENUM,
    thresholdInput: z.string(),
    durationSecInput: z.string(),
    severity: ALERT_SEVERITY_ENUM,
    enabled: z.boolean(),
    clearMute: z.boolean(),
  })
  .check(
    z.superRefine((values, ctx) => {
      const trimmedName = values.name.trim();
      if (!trimmedName || trimmedName.length > 128) {
        ctx.addIssue({
          code: 'custom',
          path: ['name'],
          message: 'valNameLength' satisfies AlertRuleFormErrorCode,
        });
      } else if (hasControlChars(trimmedName)) {
        ctx.addIssue({
          code: 'custom',
          path: ['name'],
          message: 'valNameControl' satisfies AlertRuleFormErrorCode,
        });
      }

      const trimmedThreshold = values.thresholdInput.trim();
      if (trimmedThreshold === '') {
        ctx.addIssue({
          code: 'custom',
          path: ['thresholdInput'],
          message: 'valThresholdRequired' satisfies AlertRuleFormErrorCode,
        });
      } else if (!Number.isFinite(Number(trimmedThreshold))) {
        ctx.addIssue({
          code: 'custom',
          path: ['thresholdInput'],
          message: 'valThresholdFinite' satisfies AlertRuleFormErrorCode,
        });
      }

      const trimmedDuration = values.durationSecInput.trim();
      if (trimmedDuration === '') {
        ctx.addIssue({
          code: 'custom',
          path: ['durationSecInput'],
          message: 'valDurationRequired' satisfies AlertRuleFormErrorCode,
        });
      } else if (!/^\d+$/.test(trimmedDuration)) {
        ctx.addIssue({
          code: 'custom',
          path: ['durationSecInput'],
          message: 'valDurationInteger' satisfies AlertRuleFormErrorCode,
        });
      } else {
        const durationSec = Number(trimmedDuration);
        if (!Number.isSafeInteger(durationSec) || durationSec < 0) {
          ctx.addIssue({
            code: 'custom',
            path: ['durationSecInput'],
            message: 'valDurationInteger' satisfies AlertRuleFormErrorCode,
          });
        }
      }
    }),
  );

export function buildCreateAlertRulePayload(values: AlertRuleFormValues): CreateAlertRuleRequest {
  return {
    name: values.name.trim(),
    metric: values.metric,
    operator: values.operator,
    threshold: Number(values.thresholdInput.trim()),
    duration_sec: Number(values.durationSecInput.trim()),
    severity: values.severity,
    enabled: values.enabled,
  };
}

export function buildPatchAlertRulePayload(
  values: AlertRuleFormValues,
  isBuiltin: boolean,
): PatchAlertRuleRequest {
  const patch: PatchAlertRuleRequest = {
    name: values.name.trim(),
    threshold: Number(values.thresholdInput.trim()),
    duration_sec: Number(values.durationSecInput.trim()),
    severity: values.severity,
    enabled: values.enabled,
  };
  if (!isBuiltin) {
    patch.metric = values.metric;
    patch.operator = values.operator;
  }
  if (values.clearMute) {
    patch.muted_until = null;
  }
  return patch;
}

export interface AlertMuteFormValues {
  ruleId: string;
  nodeId: string;
  preset: AlertMutePreset;
  customMode: AlertMuteCustomMode;
  durationSecInput: string;
  untilInput: string;
  reason: string;
}

export function createAlertMuteFormDefaultValues(
  initialRuleId: number | null,
  initialNodeId: number | null,
): AlertMuteFormValues {
  return {
    ruleId: initialRuleId ? String(initialRuleId) : '',
    nodeId: initialNodeId ? String(initialNodeId) : '',
    preset: '1h',
    customMode: 'duration',
    durationSecInput: '3600',
    untilInput: defaultUntilInputValue(),
    reason: '',
  };
}

export function createAlertMuteFormSchema(nowMs: number = Date.now()) {
  return z
    .object({
      ruleId: z.string(),
      nodeId: z.string(),
      preset: ALERT_MUTE_PRESET_ENUM,
      customMode: z.enum(['duration', 'until']),
      durationSecInput: z.string(),
      untilInput: z.string(),
      reason: z.string(),
    })
    .check(
      z.superRefine((values, ctx) => {
        const parsedRuleId = values.ruleId ? Number.parseInt(values.ruleId, 10) : null;
        const parsedNodeId = values.nodeId ? Number.parseInt(values.nodeId, 10) : null;

        if (!parsedRuleId && !parsedNodeId) {
          ctx.addIssue({
            code: 'custom',
            path: [],
            message: 'valTargetRequired' satisfies AlertMuteFormErrorCode,
          });
        }

        const trimmedReason = values.reason.trim();
        if (trimmedReason.length > 256) {
          ctx.addIssue({
            code: 'custom',
            path: ['reason'],
            message: 'valReasonLength' satisfies AlertMuteFormErrorCode,
          });
        } else if (hasControlChars(trimmedReason)) {
          ctx.addIssue({
            code: 'custom',
            path: ['reason'],
            message: 'valReasonControl' satisfies AlertMuteFormErrorCode,
          });
        }

        if (values.preset === 'custom') {
          if (values.customMode === 'duration') {
            const parsedSec = Number(values.durationSecInput.trim());
            if (!Number.isInteger(parsedSec) || parsedSec < 1 || parsedSec > MAX_MUTE_DURATION_SEC) {
              ctx.addIssue({
                code: 'custom',
                path: ['durationSecInput'],
                message: 'valDurationRange' satisfies AlertMuteFormErrorCode,
              });
            }
          } else {
            const rawUntil = values.untilInput.trim();
            const parsedTs = parseUtcUntilTimestamp(rawUntil);
            if (!rawUntil || Number.isNaN(parsedTs)) {
              ctx.addIssue({
                code: 'custom',
                path: ['untilInput'],
                message: 'valUntilFormat' satisfies AlertMuteFormErrorCode,
              });
            } else if (parsedTs <= nowMs) {
              ctx.addIssue({
                code: 'custom',
                path: ['untilInput'],
                message: 'valUntilFuture' satisfies AlertMuteFormErrorCode,
              });
            } else if (parsedTs - nowMs > MAX_MUTE_DURATION_SEC * 1000) {
              ctx.addIssue({
                code: 'custom',
                path: ['untilInput'],
                message: 'valUntilMax' satisfies AlertMuteFormErrorCode,
              });
            }
          }
        }
      }),
    );
}

export function buildCreateAlertMutePayload(values: AlertMuteFormValues): CreateAlertMuteRequest {
  const parsedRuleId = values.ruleId ? Number.parseInt(values.ruleId, 10) : null;
  const parsedNodeId = values.nodeId ? Number.parseInt(values.nodeId, 10) : null;
  const trimmedReason = values.reason.trim();

  const payload: CreateAlertMuteRequest = { preset: values.preset };
  if (parsedRuleId && parsedRuleId > 0) payload.rule_id = parsedRuleId;
  if (parsedNodeId && parsedNodeId > 0) payload.node_id = parsedNodeId;
  if (trimmedReason) payload.reason = trimmedReason;

  if (values.preset === 'custom') {
    if (values.customMode === 'duration') {
      payload.duration_sec = Number(values.durationSecInput.trim());
    } else {
      const parsedTs = parseUtcUntilTimestamp(values.untilInput.trim());
      payload.until = new Date(parsedTs).toISOString();
    }
  }

  return payload;
}
