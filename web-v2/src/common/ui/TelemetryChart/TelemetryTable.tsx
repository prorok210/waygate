import { cn } from '@/common/cn';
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
}: TelemetryTableProps) {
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
            const delta =
              primaryFinite && averageValue > 0 ? ((pt.primary - averageValue) / averageValue) * 100 : null;

            return (
              <tr key={`${pt.ts}-${idx}`} className="border-t border-line-divider">
                <td className="type-mono-sm px-3 py-2 text-fg-secondary">
                  {formatChartTooltipTimestamp(pt.ts, range)}
                </td>
                <td className="type-mono-sm px-3 py-2 text-right text-fg">
                  {primaryFinite ? formatValue(pt.primary) : '—'}
                </td>
                {secondaryLabel ? (
                  <td className="type-mono-sm px-3 py-2 text-right text-series-teal">
                    {secondaryFinite ? formatValue(pt.secondary!) : '—'}
                  </td>
                ) : null}
                <td
                  className={cn(
                    'type-mono-sm px-3 py-2 text-right',
                    delta === null ? 'text-fg-muted' : delta >= 0 ? 'text-ok' : 'text-crit',
                  )}
                >
                  {delta === null ? '—' : `${delta >= 0 ? '+' : ''}${delta.toFixed(1)}%`}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
