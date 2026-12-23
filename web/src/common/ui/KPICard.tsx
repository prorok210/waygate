import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { parseRouterTarget } from '@/common/router';
import { BentoDrillButton } from './BentoDrillButton';
import { LiveDot } from './LiveDot';
import type { LiveDotTone } from './LiveDot';
import { LiveMeterBar } from './LiveMeterBar';
import type { LiveMeterTone } from './LiveMeterBar';
import { Pill } from './Pill';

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
  inChartLabel?: string;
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
  ok: 'bg-ok-tint text-ok border-transparent',
  warn: 'bg-warn-tint text-warn border-transparent',
  crit: 'bg-crit-tint text-crit border-transparent',
  muted: 'bg-muted-tint text-fg-secondary border-transparent',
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
  inChartLabel = 'IN CHART',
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
    <div className="flex h-full flex-col gap-3 text-left">
      <div className={cn('flex items-start justify-between gap-2', showDrillButton && 'pr-10')}>
        <span className="inline-flex min-w-0 items-center gap-2">
          {dot ? <LiveDot tone={dot.tone} live={dot.live} size="sm" /> : null}
          <span
            title={title}
            className={cn(
              'line-clamp-2 leading-snug text-[0.8125rem] font-medium',
              inChart ? 'text-fg-on-kpi' : 'text-fg-secondary',
            )}
          >
            {title}
          </span>
        </span>
        {inChart ? (
          <Pill
            size="sm"
            className="border-accent-signal/30 bg-badge-inchart text-[0.6875rem] font-semibold text-accent-signal"
          >
            {inChartLabel}
          </Pill>
        ) : null}
      </div>

      <div className="flex min-w-0 flex-col gap-2">
        <div className="flex min-w-0 flex-wrap items-baseline gap-2">
          <span className="type-kpi num min-w-0 break-words text-fg">{valueInteger}</span>
          {valueSuffix ? (
            <span className={cn('type-kpi-unit shrink-0', inChart ? 'text-fg-on-kpi' : 'text-fg-muted')}>
              {valueSuffix}
            </span>
          ) : null}
          {delta ? (
            <Pill size="md" className={cn('px-2', DELTA_CLASSES[delta.tone ?? 'ok'])}>
              {delta.label}
            </Pill>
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
            'mt-auto flex flex-col gap-1.5 border-t pt-2.5',
            inChart ? 'border-fg-on-kpi/20' : 'border-line-divider',
          )}
        >
          {breakdownRows.map((row) => (
            <div key={row.label} className="flex items-center justify-between gap-2 text-[0.75rem]">
              <span
                title={row.label}
                className={cn('min-w-0 truncate', inChart ? 'text-fg-on-kpi/85' : 'text-fg-secondary')}
              >
                {row.label}
              </span>
              <span
                className={cn(
                  'type-mono-sm shrink-0 whitespace-nowrap',
                  inChart && (!row.tone || row.tone === 'default')
                    ? 'text-fg-on-kpi'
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
      ? 'waygate-kpi-active border-accent-signal/40'
      : isWholeCardInteractive
        ? 'cursor-pointer border-line-hairline bg-surface hover:border-accent-signal/45 hover:bg-elevated hover:shadow-card-hover'
        : 'border-line-hairline bg-surface hover:border-line-rim',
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
    <div data-active={inChart ? 'true' : undefined} className={cn(surfaceClasses, 'h-full', className)}>
      {onSelectChart ? (
        <button
          type="button"
          aria-pressed={inChart}
          onClick={onSelectChart}
          className="block h-full w-full rounded-lg p-4 text-left"
        >
          {cardSurface}
        </button>
      ) : (
        <div className="h-full p-4">{cardSurface}</div>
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
