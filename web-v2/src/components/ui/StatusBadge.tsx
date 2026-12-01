import type { ReactNode } from 'react';
import { cn } from '../../lib/cn';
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
} from '../icons';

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
  ok: 'bg-[#102C26] text-[#34D399] border-[#34D399]/35',
  warn: 'bg-[#2D2514] text-[#FBBF24] border-[#FBBF24]/35',
  crit: 'bg-[#311B22] text-[#F87171] border-[#F87171]/35',
  info: 'bg-[#18263D] text-[#60A5FA] border-[#60A5FA]/35',
  violet: 'bg-[#211C38] text-[#9D86FF] border-[#9D86FF]/40',
  teal: 'bg-[#122C2D] text-[#4FD1C5] border-[#4FD1C5]/35',
  orchid: 'bg-[#2B1B36] text-[#D67BE8] border-[#D67BE8]/35',
  muted: 'bg-[#1B1C26] text-[#A0A4B8] border-[#A0A4B8]/30',
};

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
  const resolvedIcon = icon ?? spec?.icon ?? <StatusInfo size={14} />;

  return (
    <span
      className={cn(
        'waygate-pill inline-flex shrink-0 items-center gap-1.5 rounded-full border whitespace-nowrap font-medium',
        size === 'sm' ? 'h-5 px-2 text-[0.75rem]' : 'h-6 px-2.5 text-[0.75rem]',
        TONE_CLASSES[resolvedTone],
        className,
      )}
    >
      <span className="inline-flex shrink-0 items-center" aria-hidden="true">
        {resolvedIcon}
      </span>
      <span>{resolvedLabel}</span>
    </span>
  );
}
