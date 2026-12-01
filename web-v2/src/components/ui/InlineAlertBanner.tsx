import type { ReactNode } from 'react';
import { cn } from '../../lib/cn';
import { StatusCrit, StatusInfo, StatusOk, StatusWarn } from '../icons';
import { Button } from './Button';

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
      container: 'bg-[#102C26] border-[#34D399]/35 text-[#F8FAFC]',
      codePill: 'border-[#34D399]/40 bg-[#102C26] text-[#34D399]',
      icon: <StatusOk size={16} className="text-[#34D399]" />,
    },
    info: {
      container: 'bg-[#18263D] border-[#60A5FA]/35 text-[#F8FAFC]',
      codePill: 'border-[#60A5FA]/40 bg-[#18263D] text-[#60A5FA]',
      icon: <StatusInfo size={16} className="text-[#60A5FA]" />,
    },
    warning: {
      container: 'bg-[#2D2514] border-[#FBBF24]/35 text-[#F8FAFC]',
      codePill: 'border-[#FBBF24]/40 bg-[#2D2514] text-[#FBBF24]',
      icon: <StatusWarn size={16} className="text-[#FBBF24]" />,
    },
    error: {
      container: 'bg-[#311B22] border-[#F87171]/35 text-[#F8FAFC]',
      codePill: 'border-[#F87171]/40 bg-[#311B22] text-[#F87171]',
      icon: <StatusCrit size={16} className="text-[#F87171]" />,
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
        'flex flex-wrap items-center justify-between gap-3 rounded-[12px] border px-3.5 py-2.5',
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
              'type-mono-sm inline-flex shrink-0 items-center rounded-[8px] border px-2 py-0.5 uppercase',
              styles.codePill,
            )}
          >
            {code}
          </span>
        ) : null}
        <span className="type-table min-w-0 flex-1 break-words text-[#F8FAFC]">{message}</span>
        {retryAfterSec !== null && retryAfterSec !== undefined && retryAfterSec > 0 ? (
          <span aria-live="off" className="type-mono-sm shrink-0 text-[#FBBF24]">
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
