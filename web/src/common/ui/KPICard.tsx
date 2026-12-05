import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { parseRouterTarget } from '@/common/router';
import { BentoDrillButton } from './BentoDrillButton';
import { LiveDot } from './LiveDot';
import type { LiveDotTone } from './LiveDot';
import { LiveMeterBar } from './LiveMeterBar';
import type { LiveMeterTone } from './LiveMeterBar';
import { getPillLabelClass } from './pillTypography';

export interface KPIBreakdownRow {
  label: string;
  value: string;
  tone?: 'default' | 'ok' | 'warn' | 'crit';
}

export interface KPICardProps {
  title: string;
  valueInteger: string | number;
  valueSuffix?: string;
  delta?: {
    label: string;
    tone?: 'ok' | 'warn' | 'crit' | 'muted';
  };
  dot?: {
    tone: LiveDotTone;
    live?: boolean;
  };
  meter?: {
    percent: number;
    tone?: LiveMeterTone;
    live?: boolean;
    autoEscalate?: boolean;
  };
  breakdownRows?: KPIBreakdownRow[];
  footerExtra?: ReactNode;
  inChart?: boolean;
  onSelectChart?: () => void;
  to?: string;
  onClick?: () => void;
  ariaLabel?: string;
  drillTo?: string;
  onDrill?: () => void;
  drillLabel?: string;
  className?: string;
}

const DELTA_CLASSES: Record<'ok' | 'warn' | 'crit' | 'muted', string> = {
  ok: 'bg-ok-tint text-ok border-ok/35',
  warn: 'bg-warn-tint text-warn border-warn/35',
  crit: 'bg-crit-tint text-crit border-crit/35',
  muted: 'bg-muted-tint text-fg-secondary border-fg-secondary/30',
};

const ROW_TONE_CLASSES: Record<'default' | 'ok' | 'warn' | 'crit', string> = {
  default: 'text-fg',
  ok: 'text-ok',
  warn: 'text-warn',
  crit: 'text-crit',
};

export function KPICard({
  title,
  valueInteger,
  valueSuffix,
  delta,
  dot,
  meter,
  breakdownRows = [],
  footerExtra,
  inChart = false,
  onSelectChart,
  to,
  onClick,
  ariaLabel,
  drillTo,
  onDrill,
  drillLabel,
  className,
}: KPICardProps) {
  const isWholeCardInteractive = !onSelectChart && Boolean(to || onClick);
  const showDrillButton = !isWholeCardInteractive && Boolean(drillTo || onDrill);

  const cardSurface = (
    <div className="flex h-full flex-col justify-between gap-3 text-left">
      <div className={cn('flex items-start justify-between gap-2', showDrillButton && 'pr-10')}>
        <span className="inline-flex min-w-0 items-center gap-2">
          {dot ? <LiveDot tone={dot.tone} live={dot.live} size="sm" /> : null}
          <span
            className={cn(
              'truncate text-[0.8125rem] font-medium',
              inChart ? 'text-fg-on-kpi' : 'text-fg-secondary',
            )}
          >
            {title}
          </span>
        </span>
        {inChart ? (
          <span className="waygate-pill inline-flex h-6 shrink-0 items-center rounded-full border border-white/25 bg-badge-inchart px-2.5 text-[0.6875rem] leading-none font-semibold tracking-[0.04em] text-btn-primary-text uppercase">
            <span className="waygate-pill-label">IN CHART</span>
          </span>
        ) : null}
      </div>

      <div className="flex flex-col gap-2">
        <div className="flex flex-wrap items-baseline gap-2">
          <span className="type-kpi num text-fg">{valueInteger}</span>
          {valueSuffix ? (
            <span className={cn('type-kpi-unit', inChart ? 'text-fg-on-kpi' : 'text-fg-muted')}>
              {valueSuffix}
            </span>
          ) : null}
          {delta ? (
            <span
              className={cn(
                'waygate-pill inline-flex h-6 items-center rounded-full border px-2 text-[0.75rem] leading-none font-medium whitespace-nowrap',
                DELTA_CLASSES[delta.tone ?? 'ok'],
              )}
            >
              <span className={getPillLabelClass(delta.label)}>{delta.label}</span>
            </span>
          ) : null}
        </div>
        {meter ? (
          <LiveMeterBar
            percent={meter.percent}
            tone={meter.tone}
            live={meter.live}
            autoEscalate={meter.autoEscalate}
          />
        ) : null}
      </div>

      {breakdownRows.length > 0 || footerExtra ? (
        <div
          className={cn(
            'flex flex-col gap-1.5 border-t pt-2.5',
            inChart ? 'border-white/15' : 'border-line-divider',
          )}
        >
          {breakdownRows.map((row) => (
            <div key={row.label} className="flex items-center justify-between gap-2 text-[0.75rem]">
              <span className={inChart ? 'text-fg-on-kpi/85' : 'text-fg-secondary'}>{row.label}</span>
              <span
                className={cn(
                  'type-mono-sm',
                  inChart && (!row.tone || row.tone === 'default')
                    ? 'text-btn-primary-text'
                    : ROW_TONE_CLASSES[row.tone ?? 'default'],
                )}
              >
                {row.value}
              </span>
            </div>
          ))}
          {footerExtra}
        </div>
      ) : null}
    </div>
  );

  const surfaceClasses = cn(
    'waygate-card relative rounded-lg border transition-[border-color,background-color,box-shadow] duration-150 ease-out',
    inChart
      ? 'waygate-kpi-active border-white/25'
      : isWholeCardInteractive
        ? 'cursor-pointer border-line-hairline bg-surface hover:border-accent-signal/55 hover:bg-elevated'
        : 'border-line-hairline bg-surface hover:border-accent-signal/35',
  );

  const focusClasses =
    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring';

  if (to && !onSelectChart) {
    return (
      <Link
        {...parseRouterTarget(to)}
        aria-label={ariaLabel}
        data-active={inChart ? 'true' : undefined}
        className={cn(surfaceClasses, focusClasses, 'block h-full p-4 text-left', className)}
      >
        {cardSurface}
      </Link>
    );
  }

  if (onClick && !onSelectChart) {
    return (
      <button
        type="button"
        onClick={onClick}
        aria-label={ariaLabel}
        data-active={inChart ? 'true' : undefined}
        className={cn(surfaceClasses, focusClasses, 'block h-full w-full p-4 text-left', className)}
      >
        {cardSurface}
      </button>
    );
  }

  return (
    <div data-active={inChart ? 'true' : undefined} className={cn(surfaceClasses, className)}>
      {onSelectChart ? (
        <button
          type="button"
          aria-pressed={inChart}
          onClick={onSelectChart}
          className="block w-full rounded-lg p-4 text-left"
        >
          {cardSurface}
        </button>
      ) : (
        <div className="p-4">{cardSurface}</div>
      )}

      {showDrillButton ? (
        <BentoDrillButton
          to={drillTo}
          onClick={onDrill}
          aria-label={drillLabel ?? title}
          inActiveChart={inChart}
          className="absolute top-4 right-4 z-10"
        />
      ) : null}
    </div>
  );
}
