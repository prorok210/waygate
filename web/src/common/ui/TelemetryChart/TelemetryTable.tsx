import { cn } from '@/common/cn';
import { formatSignedUnitDelta } from '@/common/format';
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
            const primaryFinite = Number.isFinite(pt.primary);
            const secondaryFinite =
              pt.secondary !== null && pt.secondary !== undefined && Number.isFinite(pt.secondary);
            const totalFinite =
              pt.total !== null && pt.total !== undefined && Number.isFinite(pt.total) && pt.total > 0;
            const delta = primaryFinite && Number.isFinite(averageValue) ? pt.primary - averageValue : null;
            const deltaText = delta !== null ? deltaFormatter(delta) : null;
            const isNegativeDelta =
              delta !== null && delta < 0 && deltaText !== null && deltaText.startsWith('-');

            return (
              <tr key={`${pt.ts}-${idx}`} className="border-t border-line-divider">
                <td className="type-mono-sm px-3 py-2 text-fg-secondary">
                  {formatChartTooltipTimestamp(pt.ts, range)}
                </td>
                <td className="type-mono-sm px-3 py-2 text-right text-fg">
                  {primaryFinite ? (
                    totalFinite && formatTotal ? (
                      <>
                        {formatValue(pt.primary)}{' '}
                        <span className="text-fg-secondary">/ {totalFormatter(pt.total!)}</span>
                      </>
                    ) : (
                      formatValue(pt.primary)
                    )
                  ) : (
                    '—'
                  )}
                </td>
                {secondaryLabel ? (
                  <td className="type-mono-sm px-3 py-2 text-right text-series-teal">
                    {secondaryFinite ? formatValue(pt.secondary!) : '—'}
                  </td>
                ) : null}
                <td
                  className={cn(
                    'type-mono-sm px-3 py-2 text-right',
                    deltaText === null ? 'text-fg-muted' : isNegativeDelta ? 'text-crit' : 'text-ok',
                  )}
                >
                  {deltaText ?? '—'}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
