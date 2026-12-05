import type { ReactNode } from 'react';
import { cn } from '@/common/cn';
import {
  CoreHaproxy,
  CoreXray,
  Refresh,
  Rollback,
  StatusCrit,
  StatusInfo,
  StatusMuted,
  StatusOk,
  StatusWarn,
} from './icons';
import { getPillLabelClass } from './pillTypography';

export type StatusTone = 'ok' | 'warn' | 'crit' | 'info' | 'violet' | 'teal' | 'orchid' | 'muted';

export type StatusVariant =
  | 'up'
  | 'degraded'
  | 'unreachable'
  | 'disabled'
  | 'in_sync'
  | 'drifted'
  | 'apply_error'
  | 'unknown'
  | 'active'
  | 'limited'
  | 'expired'
  | 'critical'
  | 'warning'
  | 'info'
  | 'resolved'
  | 'muted'
  | 'planned'
  | 'gated'
  | 'cutting_over'
  | 'verifying'
  | 'rolling_back'
  | 'completed'
  | 'rolled_back'
  | 'failed'
  | 'xray'
  | 'haproxy';

interface VariantSpec {
  tone: StatusTone;
  label: string;
  icon: ReactNode;
}

const VARIANT_MAP: Record<StatusVariant, VariantSpec> = {
  up: { tone: 'ok', label: 'Up', icon: <StatusOk size={14} /> },
  degraded: { tone: 'warn', label: 'Degraded', icon: <StatusWarn size={14} /> },
  unreachable: { tone: 'crit', label: 'Unreachable', icon: <StatusCrit size={14} /> },
  disabled: { tone: 'muted', label: 'Disabled', icon: <StatusMuted size={14} /> },
  in_sync: { tone: 'ok', label: 'In Sync', icon: <StatusOk size={14} /> },
  drifted: { tone: 'warn', label: 'Drifted', icon: <StatusWarn size={14} /> },
  apply_error: { tone: 'crit', label: 'Apply Error', icon: <StatusCrit size={14} /> },
  unknown: { tone: 'muted', label: 'Unknown', icon: <StatusInfo size={14} /> },
  active: { tone: 'ok', label: 'Active', icon: <StatusOk size={14} /> },
  limited: { tone: 'warn', label: 'Limited', icon: <StatusWarn size={14} /> },
  expired: { tone: 'crit', label: 'Expired', icon: <StatusCrit size={14} /> },
  critical: { tone: 'crit', label: 'Critical', icon: <StatusCrit size={14} /> },
  warning: { tone: 'warn', label: 'Warning', icon: <StatusWarn size={14} /> },
  info: { tone: 'info', label: 'Info', icon: <StatusInfo size={14} /> },
  resolved: { tone: 'ok', label: 'Resolved', icon: <StatusOk size={14} /> },
  muted: { tone: 'muted', label: 'Muted', icon: <StatusMuted size={14} /> },
  planned: { tone: 'info', label: 'Planned', icon: <StatusInfo size={14} /> },
  gated: { tone: 'violet', label: 'Gated', icon: <StatusInfo size={14} /> },
  cutting_over: { tone: 'warn', label: 'Cutting Over', icon: <Refresh size={14} /> },
  verifying: { tone: 'violet', label: 'Verifying', icon: <StatusInfo size={14} /> },
  rolling_back: { tone: 'warn', label: 'Rolling Back', icon: <Rollback size={14} /> },
  completed: { tone: 'ok', label: 'Completed', icon: <StatusOk size={14} /> },
  rolled_back: { tone: 'muted', label: 'Rolled Back', icon: <Rollback size={14} /> },
  failed: { tone: 'crit', label: 'Failed', icon: <StatusCrit size={14} /> },
  xray: { tone: 'teal', label: 'Xray (VLESS)', icon: <CoreXray size={14} /> },
  haproxy: { tone: 'orchid', label: 'HAProxy', icon: <CoreHaproxy size={14} /> },
};

const TONE_CLASSES: Record<StatusTone, string> = {
  ok: 'bg-ok-tint text-ok border-ok/35',
  warn: 'bg-warn-tint text-warn border-warn/35',
  crit: 'bg-crit-tint text-crit border-crit/35',
  info: 'bg-info-tint text-info border-info/35',
  violet: 'bg-violet-tint text-accent-signal border-accent-signal/40',
  teal: 'bg-teal-tint text-series-teal border-series-teal/35',
  orchid: 'bg-orchid-tint text-series-orchid border-series-orchid/35',
  muted: 'bg-muted-tint text-fg-secondary border-fg-secondary/30',
};

function defaultIconForTone(tone: StatusTone): ReactNode {
  switch (tone) {
    case 'ok':
      return <StatusOk size={14} />;
    case 'warn':
      return <StatusWarn size={14} />;
    case 'crit':
      return <StatusCrit size={14} />;
    case 'muted':
      return <StatusMuted size={14} />;
    default:
      return <StatusInfo size={14} />;
  }
}

export interface StatusBadgeProps {
  variant?: StatusVariant;
  tone?: StatusTone;
  icon?: ReactNode;
  label?: string;
  size?: 'sm' | 'md';
  className?: string;
}

export function StatusBadge({ variant, tone, icon, label, size = 'md', className }: StatusBadgeProps) {
  const spec = variant ? VARIANT_MAP[variant] : undefined;
  const resolvedTone = tone ?? spec?.tone ?? 'muted';
  const resolvedLabel = label ?? spec?.label ?? 'Unknown';
  const resolvedIcon = icon ?? spec?.icon ?? defaultIconForTone(resolvedTone);

  return (
    <span
      className={cn(
        'waygate-pill inline-flex shrink-0 items-center gap-1.5 rounded-full border font-medium whitespace-nowrap',
        size === 'sm' ? 'h-5 px-2 text-[0.75rem]' : 'h-6 px-2.5 text-[0.75rem]',
        'leading-none',
        TONE_CLASSES[resolvedTone],
        className,
      )}
    >
      <span className="inline-flex shrink-0 items-center justify-center" aria-hidden="true">
        {resolvedIcon}
      </span>
      <span className={getPillLabelClass(resolvedLabel)}>{resolvedLabel}</span>
    </span>
  );
}
