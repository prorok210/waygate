import type { ReactNode } from 'react';
import { cn } from '@/common/cn';
import { BentoDrillButton } from '../BentoDrillButton';
import { Pill } from '../Pill';
import { SegmentedControl } from '../SegmentedControl';
import { Tabs, type TabItem } from '../Tabs';
import { TelemetryCleanReadout } from './TelemetryPlotParts';
import type { SeriesStats, TelemetryRange } from './telemetryMath';
import type {
  TelemetryChartHeadlineDelta,
  TelemetryChartLabels,
  TelemetryChartVariant,
} from './telemetryTypes';

export interface TelemetryChartHeaderProps {
  title: string;
  headingLevel: 'h2' | 'h3';
  badge?: string;
  headerExtra?: ReactNode;
  variant: TelemetryChartVariant;
  primaryLabel: string;
  secondaryLabel: string | null;
  hasSecondaryData: boolean;
  effectiveShowPrimary: boolean;
  effectiveShowSecondary: boolean;
  range: TelemetryRange;
  onRangeChange?: (next: TelemetryRange) => void;
  rangeOptions: readonly TelemetryRange[];
  tabs?: readonly TabItem<string>[];
  activeTab?: string;
  onTabChange?: (next: string) => void;
  headlineValue?: string;
  headlineUnit?: string;
  resolvedHeadlineDelta: TelemetryChartHeadlineDelta | null;
  resolvedLabels: Required<TelemetryChartLabels>;
  drillTo?: string;
  drillLabel: string;
  hasData: boolean;
  loading: boolean;
  error: string | null;
  stats: SeriesStats | null;
  secondaryStats: SeriesStats | null;
  valueFormatter: (val: number) => string;
}

export function TelemetryChartHeader({
  title,
  headingLevel,
  badge,
  headerExtra,
  variant,
  primaryLabel,
  secondaryLabel,
  hasSecondaryData,
  effectiveShowPrimary,
  effectiveShowSecondary,
  range,
  onRangeChange,
  rangeOptions,
  tabs,
  activeTab,
  onTabChange,
  headlineValue,
  headlineUnit,
  resolvedHeadlineDelta,
  resolvedLabels,
  drillTo,
  drillLabel,
  hasData,
  loading,
  error,
  stats,
  secondaryStats,
  valueFormatter,
}: TelemetryChartHeaderProps) {
  const HeadingTag = headingLevel;
  const isClean = variant === 'clean';
  const showCleanSummary = isClean && !loading && !error && hasData;
  const hasTabs = Boolean(tabs && tabs.length > 1 && onTabChange);

  return (
    <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
      <div className="flex min-w-0 flex-wrap items-baseline gap-x-2.5 gap-y-1">
        <HeadingTag className="type-heading text-fg">{title}</HeadingTag>
        {headlineValue ? (
          <div className="flex items-baseline gap-1.5">
            <span className="type-mono-sm num text-[0.9375rem] font-semibold text-fg">{headlineValue}</span>
            {headlineUnit ? <span className="type-meta text-fg-muted">{headlineUnit}</span> : null}
            {!isClean && resolvedHeadlineDelta ? (
              <Pill
                size="sm"
                className={cn(
                  'mono px-1.5',
                  resolvedHeadlineDelta.value >= 0
                    ? 'border-transparent bg-ok-tint text-ok'
                    : 'border-transparent bg-info-tint text-info',
                )}
              >
                {`${resolvedHeadlineDelta.formatted} ${resolvedLabels.vsAvg}`}
              </Pill>
            ) : null}
          </div>
        ) : null}
        {badge ? (
          <Pill size="sm" translate="no" className="mono border-line-hairline bg-input text-fg-secondary">
            {badge}
          </Pill>
        ) : null}
        {headerExtra}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {hasTabs && tabs && onTabChange ? (
          <Tabs
            aria-label={`${title} ${resolvedLabels.metric}`}
            size="sm"
            value={activeTab}
            onValueChange={onTabChange}
            items={tabs}
          />
        ) : null}

        {isClean && showCleanSummary ? (
          <TelemetryCleanReadout
            primaryLabel={primaryLabel}
            secondaryLabel={secondaryLabel}
            hasSecondaryData={hasSecondaryData}
            effectiveShowPrimary={effectiveShowPrimary}
            effectiveShowSecondary={effectiveShowSecondary}
            stats={stats}
            secondaryStats={secondaryStats}
            avgShortLabel={resolvedLabels.avgShort}
            peakLabel={resolvedLabels.peak}
            valueFormatter={valueFormatter}
          />
        ) : null}

        {onRangeChange ? (
          <SegmentedControl
            aria-label={`${title} ${resolvedLabels.timeRange}`}
            value={range}
            onValueChange={onRangeChange}
            options={rangeOptions.map((opt) => ({ value: opt, label: opt }))}
            size="sm"
          />
        ) : null}

        {drillTo ? <BentoDrillButton to={drillTo} aria-label={drillLabel} /> : null}
      </div>
    </div>
  );
}
