import type { ReactNode } from 'react';
import { cn } from '../../lib/cn';
import { BentoDrillButton } from './BentoDrillButton';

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
  breakdownRows?: KPIBreakdownRow[];
  footerExtra?: ReactNode;
  inChart?: boolean;
  onSelectChart?: () => void;
  drillTo?: string;
  onDrill?: () => void;
  drillLabel: string;
  className?: string;
}

const DELTA_CLASSES: Record<'ok' | 'warn' | 'crit' | 'muted', string> = {
  ok: 'bg-[#102C26] text-[#34D399] border-[#34D399]/35',
  warn: 'bg-[#2D2514] text-[#FBBF24] border-[#FBBF24]/35',
  crit: 'bg-[#311B22] text-[#F87171] border-[#F87171]/35',
  muted: 'bg-[#1B1C26] text-[#A0A4B8] border-[#A0A4B8]/30',
};

const ROW_TONE_CLASSES: Record<'default' | 'ok' | 'warn' | 'crit', string> = {
  default: 'text-[#F8FAFC]',
  ok: 'text-[#34D399]',
  warn: 'text-[#FBBF24]',
  crit: 'text-[#F87171]',
};

export function KPICard({
  title,
  valueInteger,
  valueSuffix,
  delta,
  breakdownRows = [],
  footerExtra,
  inChart = false,
  onSelectChart,
  drillTo,
  onDrill,
  drillLabel,
  className,
}: KPICardProps) {
  const cardSurface = (
    <div className="flex h-full flex-col justify-between gap-3 text-left">
      <div className="flex items-start justify-between gap-2 pr-10">
        <span className={cn('text-[0.8125rem] font-medium', inChart ? 'text-[#EDE9FE]' : 'text-[#A0A4B8]')}>
          {title}
        </span>
        {inChart ? (
          <span className="inline-flex h-6 shrink-0 items-center rounded-full border border-white/22 bg-[#18123A] px-2.5 text-[0.6875rem] font-semibold tracking-[0.04em] text-white uppercase">
            IN CHART
          </span>
        ) : null}
      </div>

      <div className="flex flex-wrap items-baseline gap-2">
        <span className="type-kpi num text-[#F8FAFC]">{valueInteger}</span>
        {valueSuffix ? (
          <span className={cn('type-kpi-unit', inChart ? 'text-[#EDE9FE]' : 'text-[#8B8FA3]')}>
            {valueSuffix}
          </span>
        ) : null}
        {delta ? (
          <span
            className={cn(
              'inline-flex h-6 items-center rounded-full border px-2 text-[0.75rem] font-medium',
              DELTA_CLASSES[delta.tone ?? 'ok'],
            )}
          >
            {delta.label}
          </span>
        ) : null}
      </div>

      {breakdownRows.length > 0 || footerExtra ? (
        <div
          className={cn(
            'flex flex-col gap-1.5 border-t pt-2.5',
            inChart ? 'border-white/15' : 'border-white/6',
          )}
        >
          {breakdownRows.map((row) => (
            <div key={row.label} className="flex items-center justify-between gap-2 text-[0.75rem]">
              <span className={inChart ? 'text-[#EDE9FE]/85' : 'text-[#A0A4B8]'}>{row.label}</span>
              <span
                className={cn(
                  'type-mono-sm',
                  inChart && (!row.tone || row.tone === 'default')
                    ? 'text-white'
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

  return (
    <div
      data-active={inChart ? 'true' : undefined}
      className={cn(
        'waygate-card relative rounded-[16px] border transition-[border-color,background-color,box-shadow] duration-150 ease-out',
        inChart
          ? 'waygate-kpi-active border-white/22'
          : 'border-white/8 bg-[#111118] hover:border-[#9D86FF]/35',
        className,
      )}
    >
      {onSelectChart ? (
        <button
          type="button"
          aria-pressed={inChart}
          onClick={onSelectChart}
          className="block w-full rounded-[16px] p-4 text-left"
        >
          {cardSurface}
        </button>
      ) : (
        <div className="p-4">{cardSurface}</div>
      )}

      <BentoDrillButton
        to={drillTo}
        onClick={onDrill}
        aria-label={drillLabel}
        inActiveChart={inChart}
        className="absolute top-4 right-4 z-10"
      />
    </div>
  );
}
