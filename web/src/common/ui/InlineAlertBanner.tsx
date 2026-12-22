import type { ReactNode } from 'react';
import { cn } from '@/common/cn';
import { Button } from './Button';
import { StatusCrit, StatusInfo, StatusOk, StatusWarn } from './icons/StatusCoreIcons';

export type InlineAlertSeverity = 'success' | 'info' | 'warning' | 'error';

export interface InlineAlertBannerProps {
  severity: InlineAlertSeverity;
  title?: string;
  code?: string;
  message: string;
  details?: readonly string[];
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
      container: 'bg-ok-tint border-line-hairline border-l-ok text-fg',
      codePill: 'border-transparent bg-input/80 text-fg-secondary',
      icon: <StatusOk size={16} className="text-ok" />,
    },
    info: {
      container: 'bg-info-tint border-line-hairline border-l-info text-fg',
      codePill: 'border-transparent bg-input/80 text-fg-secondary',
      icon: <StatusInfo size={16} className="text-info" />,
    },
    warning: {
      container: 'bg-warn-tint border-line-hairline border-l-warn text-fg',
      codePill: 'border-transparent bg-input/80 text-fg-secondary',
      icon: <StatusWarn size={16} className="text-warn" />,
    },
    error: {
      container: 'bg-crit-tint border-line-hairline border-l-crit text-fg',
      codePill: 'border-transparent bg-input/80 text-fg-secondary',
      icon: <StatusCrit size={16} className="text-crit" />,
    },
  };

export function InlineAlertBanner({
  severity,
  title,
  code,
  message,
  details,
  retryAfterSec,
  action,
  className,
}: InlineAlertBannerProps) {
  const styles = SEVERITY_STYLES[severity];
  const isUrgent = severity === 'error' || severity === 'warning';
  const hasHeader = Boolean(title || code);

  return (
    <div
      role={isUrgent ? 'alert' : 'status'}
      className={cn(
        'flex flex-wrap items-start justify-between gap-3 rounded-md border border-l-[3px] px-4 py-3',
        styles.container,
        className,
      )}
    >
      <div className="flex min-w-0 flex-1 items-start gap-2.5">
        <span className="mt-0.5 inline-flex shrink-0 items-center" aria-hidden="true">
          {styles.icon}
        </span>

        <div className="flex min-w-0 flex-1 flex-col gap-1">
          {hasHeader ? (
            <div className="flex flex-wrap items-center gap-2">
              {title ? <span className="type-table font-semibold text-fg">{title}</span> : null}
              {code ? (
                <span
                  translate="no"
                  className={cn(
                    'type-mono-sm inline-flex shrink-0 items-center rounded-sm border px-1.5 py-0.5 text-[0.6875rem] leading-none',
                    styles.codePill,
                  )}
                >
                  {code}
                </span>
              ) : null}
            </div>
          ) : null}

          <div className="flex flex-wrap items-baseline gap-2">
            <span
              className={cn(
                'type-table min-w-0 flex-1 break-words',
                hasHeader ? 'text-fg-secondary' : 'text-fg',
              )}
            >
              {message}
            </span>
            {retryAfterSec !== null && retryAfterSec !== undefined && retryAfterSec > 0 ? (
              <span aria-live="off" className="type-mono-sm shrink-0 text-warn">
                Retry in {retryAfterSec}s
              </span>
            ) : null}
          </div>

          {details && details.length > 0 ? (
            <ul className="mt-1 list-disc space-y-1 pl-4 text-[0.8125rem] leading-snug text-fg-secondary">
              {details.map((item, idx) => (
                <li key={`${idx}-${item}`} className="break-words">
                  {item}
                </li>
              ))}
            </ul>
          ) : null}
        </div>
      </div>

      {action ? (
        <Button
          variant="secondary"
          size="sm"
          loading={action.loading}
          onClick={action.onClick}
          className="shrink-0 self-center"
        >
          {action.label}
        </Button>
      ) : null}
    </div>
  );
}
