import { cn } from '@/common/cn';
import { classifySignedDelta } from '@/common/format';
import { formatChartTooltipTimestamp } from './telemetryMath';
import type { TelemetryRange } from './telemetryMath';
import type { TelemetryPrimaryColor, TelemetrySecondaryColor } from './telemetryTypes';
import type { ActiveTelemetryPoint } from './TelemetryPlotParts';

const PRIMARY_DOT_CLASS: Record<TelemetryPrimaryColor, string> = {
  info: 'bg-info',
  purple: 'bg-series-violet',
  ok: 'bg-ok',
  accent: 'bg-accent',
  teal: 'bg-series-teal',
};

const SECONDARY_DOT_CLASS: Record<TelemetrySecondaryColor, string> = {
  ok: 'bg-ok',
  teal: 'bg-series-teal',
  purple: 'bg-series-violet',
};

export interface FloatingChartTooltipProps {
  point: ActiveTelemetryPoint;
  range: TelemetryRange;
  x: number;
  y: number;
  yAnchorPct: number;
  alignLeft: boolean;
  primaryLabel: string;
  secondaryLabel: string | null;
  primaryColor: TelemetryPrimaryColor;
  secondaryColor: TelemetrySecondaryColor;
  hasSecondaryData: boolean;
  effectiveShowPrimary: boolean;
  effectiveShowSecondary: boolean;
  showDelta: boolean;
  peakLabel: string;
  vsAvgLabel: string;
  noSampleLabel: string;
  valueFormatter: (val: number) => string;
  totalFormatter: (total: number) => string;
  deltaFormatter: (delta: number) => string;
}

export function FloatingChartTooltip({
  point,
  range,
  x,
  y,
  yAnchorPct,
  alignLeft,
  primaryLabel,
  secondaryLabel,
  primaryColor,
  secondaryColor,
  hasSecondaryData,
  effectiveShowPrimary,
  effectiveShowSecondary,
  showDelta,
  peakLabel,
  vsAvgLabel,
  noSampleLabel,
  valueFormatter,
  totalFormatter,
  deltaFormatter,
}: FloatingChartTooltipProps) {
  const { ts, val, secVal, total, delta, isPeak, inGap } = point;
  const showGap =
    inGap || ((!effectiveShowPrimary || val === null) && (!effectiveShowSecondary || secVal === null));
  const showPrimaryVal = effectiveShowPrimary && val !== null;
  const showSecondaryVal = hasSecondaryData && effectiveShowSecondary && secVal !== null;
  const deltaSummary = showDelta ? classifySignedDelta(delta, deltaFormatter) : null;

  return (
    <div
      data-testid="telemetry-chart-tooltip"
      aria-live="polite"
      style={{
        left: `${Math.round(alignLeft ? x - 12 : x + 12)}px`,
        top: `${Math.round(y)}px`,
        transform: `translate(${alignLeft ? '-100%' : '0%'}, -${Math.round(yAnchorPct)}%)`,
      }}
      className="pointer-events-none absolute z-20 flex min-w-[144px] flex-col gap-1 rounded-md border border-line-rim bg-elevated/95 px-2.5 py-2 shadow-overlay backdrop-blur-sm"
    >
      <div className="type-mono-sm flex items-center justify-between gap-2 whitespace-nowrap text-fg-muted">
        <span>{formatChartTooltipTimestamp(ts, range)}</span>
        {!showGap && isPeak ? <span className="text-accent-signal">{peakLabel}</span> : null}
      </div>

      {showGap ? (
        <span className="type-mono-sm text-fg-muted">{noSampleLabel}</span>
      ) : (
        <div className="flex flex-col gap-0.5">
          {showPrimaryVal ? (
            <div className="type-mono-sm num flex items-center justify-between gap-3 whitespace-nowrap">
              <span className="inline-flex items-center gap-1.5 text-fg-secondary">
                <span className={cn('size-1.5 rounded-full', PRIMARY_DOT_CLASS[primaryColor])} />
                <span>{primaryLabel}</span>
              </span>
              <span className="font-semibold text-fg">
                {valueFormatter(val)}
                {total !== null && Number.isFinite(total) && total > 0 ? (
                  <span className="font-normal text-fg-muted">{` / ${totalFormatter(total)}`}</span>
                ) : null}
              </span>
            </div>
          ) : null}

          {showSecondaryVal ? (
            <div className="type-mono-sm num flex items-center justify-between gap-3 whitespace-nowrap">
              <span className="inline-flex items-center gap-1.5 text-fg-secondary">
                <span className={cn('size-1.5 rounded-full', SECONDARY_DOT_CLASS[secondaryColor])} />
                <span>{secondaryLabel}</span>
              </span>
              <span className="font-semibold text-fg">{valueFormatter(secVal)}</span>
            </div>
          ) : null}

          {deltaSummary !== null ? (
            <div
              className={cn(
                'type-mono-sm num mt-0.5 border-t border-line-divider pt-1 whitespace-nowrap',
                deltaSummary.direction === 'down' ? 'text-crit' : 'text-ok',
              )}
            >
              {`${deltaSummary.direction === 'up' ? '↑ ' : deltaSummary.direction === 'down' ? '↓ ' : ''}${deltaSummary.text} ${vsAvgLabel}`}
            </div>
          ) : null}
        </div>
      )}
    </div>
  );
}
