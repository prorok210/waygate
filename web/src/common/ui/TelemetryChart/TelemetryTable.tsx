import { cn } from '@/common/cn';
import { classifySignedDelta, formatSignedUnitDelta } from '@/common/format';
import { finiteOrNull } from '@/common/numbers';
import { formatChartTooltipTimestamp } from './telemetryMath';
import type { TelemetryRange, TelemetrySeriesPoint } from './telemetryMath';

export interface TelemetryTableProps {
  points: readonly TelemetrySeriesPoint[];
  range: TelemetryRange;
  primaryLabel: string;
  secondaryLabel?: string | null;
  averageValue: number;
  averageLabel: string;
  timestampLabel?: string;
  vsPrefix?: string;
  formatValue: (value: number) => string;
  formatTotal?: (total: number) => string;
  formatDelta?: (delta: number) => string;
}

export function TelemetryTable({
  points,
  range,
  primaryLabel,
  secondaryLabel,
  averageValue,
  averageLabel,
  timestampLabel = 'Timestamp (UTC)',
  vsPrefix = 'vs',
  formatValue,
  formatTotal,
  formatDelta,
}: TelemetryTableProps) {
  const deltaFormatter =
    formatDelta ?? ((delta: number) => formatSignedUnitDelta(delta, (absVal) => formatValue(absVal)));
  const totalFormatter = formatTotal ?? formatValue;

  return (
    <div
      tabIndex={0}
      className="max-h-[260px] overflow-auto rounded-md border border-line-hairline bg-input focus-visible:outline-2 focus-visible:outline-focus-ring"
    >
      <table className="w-full border-collapse text-left">
        <thead className="sticky top-0 bg-elevated">
          <tr className="type-header border-b border-line-hairline text-fg-secondary">
            <th scope="col" className="px-3 py-2">
              {timestampLabel}
            </th>
            <th scope="col" className="px-3 py-2 text-right">
              {primaryLabel}
            </th>
            {secondaryLabel ? (
              <th scope="col" className="px-3 py-2 text-right">
                {secondaryLabel}
              </th>
            ) : null}
            <th scope="col" className="px-3 py-2 text-right">
              {vsPrefix} {averageLabel}
            </th>
          </tr>
        </thead>
        <tbody>
          {points.map((pt, idx) => {
            const primaryVal = finiteOrNull(pt.primary);
            const secondaryVal = finiteOrNull(pt.secondary);
            const rawTotal = finiteOrNull(pt.total);
            const totalVal = rawTotal !== null && rawTotal > 0 ? rawTotal : null;
            const delta =
              primaryVal !== null && Number.isFinite(averageValue) ? primaryVal - averageValue : null;
            const deltaSummary = classifySignedDelta(delta, deltaFormatter);

            return (
              <tr key={`${pt.ts}-${idx}`} className="border-t border-line-divider">
                <td className="type-mono-sm px-3 py-2 text-fg-secondary">
                  {formatChartTooltipTimestamp(pt.ts, range)}
                </td>
                <td className="type-mono-sm px-3 py-2 text-right text-fg">
                  {primaryVal !== null ? (
                    totalVal !== null && formatTotal ? (
                      <>
                        {formatValue(primaryVal)}{' '}
                        <span className="text-fg-secondary">/ {totalFormatter(totalVal)}</span>
                      </>
                    ) : (
                      formatValue(primaryVal)
                    )
                  ) : (
                    '—'
                  )}
                </td>
                {secondaryLabel ? (
                  <td className="type-mono-sm px-3 py-2 text-right text-series-teal">
                    {secondaryVal !== null ? formatValue(secondaryVal) : '—'}
                  </td>
                ) : null}
                <td
                  className={cn(
                    'type-mono-sm px-3 py-2 text-right',
                    deltaSummary === null
                      ? 'text-fg-muted'
                      : deltaSummary.direction === 'down'
                        ? 'text-crit'
                        : 'text-ok',
                  )}
                >
                  {deltaSummary?.text ?? '—'}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
