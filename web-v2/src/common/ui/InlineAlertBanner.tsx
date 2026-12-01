import type { ReactNode } from 'react';
import { cn } from '@/common/cn';
import { Button } from './Button';
import { StatusCrit, StatusInfo, StatusOk, StatusWarn } from './icons';

export type InlineAlertSeverity = 'success' | 'info' | 'warning' | 'error';

export interface InlineAlertBannerProps {
  severity: InlineAlertSeverity;
  code?: string;
  message: string;
  retryAfterSec?: number | null;
  action?: {
    label: string;
    onClick: () => void;
    loading?: boolean;
  };
  className?: string;
}

const SEVERITY_STYLES: Record<InlineAlertSeverity, { container: string; codePill: string; icon: ReactNode }> =
  {
    success: {
      container: 'bg-ok-tint border-ok/35 text-fg',
      codePill: 'border-ok/40 bg-ok-tint text-ok',
      icon: <StatusOk size={16} className="text-ok" />,
    },
    info: {
      container: 'bg-info-tint border-info/35 text-fg',
      codePill: 'border-info/40 bg-info-tint text-info',
      icon: <StatusInfo size={16} className="text-info" />,
    },
    warning: {
      container: 'bg-warn-tint border-warn/35 text-fg',
      codePill: 'border-warn/40 bg-warn-tint text-warn',
      icon: <StatusWarn size={16} className="text-warn" />,
    },
    error: {
      container: 'bg-crit-tint border-crit/35 text-fg',
      codePill: 'border-crit/40 bg-crit-tint text-crit',
      icon: <StatusCrit size={16} className="text-crit" />,
    },
  };

export function InlineAlertBanner({
  severity,
  code,
  message,
  retryAfterSec,
  action,
  className,
}: InlineAlertBannerProps) {
  const styles = SEVERITY_STYLES[severity];
  const isUrgent = severity === 'error' || severity === 'warning';

  return (
    <div
      role={isUrgent ? 'alert' : 'status'}
      className={cn(
        'flex flex-wrap items-center justify-between gap-3 rounded-md border px-3.5 py-2.5',
        styles.container,
        className,
      )}
    >
      <div className="flex min-w-0 flex-1 items-center gap-2.5">
        <span className="inline-flex shrink-0 items-center" aria-hidden="true">
          {styles.icon}
        </span>
        {code ? (
          <span
            translate="no"
            className={cn(
              'type-mono-sm inline-flex shrink-0 items-center rounded-sm border px-2 py-0.5 uppercase',
              styles.codePill,
            )}
          >
            {code}
          </span>
        ) : null}
        <span className="type-table min-w-0 flex-1 break-words text-fg">{message}</span>
        {retryAfterSec !== null && retryAfterSec !== undefined && retryAfterSec > 0 ? (
          <span aria-live="off" className="type-mono-sm shrink-0 text-warn">
            Retry in {retryAfterSec}s
          </span>
        ) : null}
      </div>

      {action ? (
        <Button variant="secondary" size="sm" loading={action.loading} onClick={action.onClick}>
          {action.label}
        </Button>
      ) : null}
    </div>
  );
}
