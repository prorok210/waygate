import type { ReactNode } from 'react';
import { cn } from '@/common/cn';
import { BentoDrillButton } from '../BentoDrillButton';
import { Button } from '../Button';
import { Pill, PillLabel } from '../Pill';
import { SegmentedControl } from '../SegmentedControl';
import { Tabs, type TabItem } from '../Tabs';
import { type ActiveTelemetryPoint, TelemetryCleanReadout } from './TelemetryPlotParts';
import type { SeriesStats, TelemetryRange } from './telemetryMath';
import type {
  TelemetryChartHeadlineDelta,
  TelemetryChartLabels,
  TelemetryChartVariant,
  TelemetryPrimaryColor,
  TelemetrySecondaryColor,
} from './telemetryTypes';

const PRIMARY_LEGEND_DOT: Record<TelemetryPrimaryColor, string> = {
  info: 'bg-info',
  purple: 'bg-series-violet',
  ok: 'bg-ok',
  accent: 'bg-accent',
  teal: 'bg-series-teal',
};

const SECONDARY_LEGEND_DOT: Record<TelemetrySecondaryColor, string> = {
  ok: 'bg-ok',
  teal: 'bg-series-teal',
  purple: 'bg-series-violet',
};

const PRIMARY_LEGEND_STROKE: Record<TelemetryPrimaryColor, string> = {
  info: 'var(--color-info)',
  purple: 'var(--color-series-violet)',
  ok: 'var(--color-ok)',
  accent: 'var(--color-accent)',
  teal: 'var(--color-series-teal)',
};

const SECONDARY_LEGEND_STROKE: Record<TelemetrySecondaryColor, string> = {
  ok: 'var(--color-ok)',
  teal: 'var(--color-series-teal)',
  purple: 'var(--color-series-violet)',
};

export interface TelemetryChartHeaderProps {
  title: string;
  headingLevel: 'h2' | 'h3';
  badge?: string;
  headerExtra?: ReactNode;
  variant: TelemetryChartVariant;
  primaryLabel: string;
  secondaryLabel: string | null;
  primaryColor: TelemetryPrimaryColor;
  secondaryColor: TelemetrySecondaryColor;
  hasSecondaryData: boolean;
  effectiveShowPrimary: boolean;
  effectiveShowSecondary: boolean;
  onToggleSeries: (which: 'primary' | 'secondary') => void;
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
  showTable: boolean;
  onToggleTable: () => void;
  tableToggleLabels: { showTable: string; showChart: string };
  drillTo?: string;
  drillLabel: string;
  hasData: boolean;
  loading: boolean;
  error: string | null;
  stats: SeriesStats | null;
  secondaryStats: SeriesStats | null;
  displayedPoint: ActiveTelemetryPoint | null;
  isInspecting: boolean;
  valueFormatter: (val: number) => string;
  totalFormatter: (total: number) => string;
}

function TelemetryLegendControls({
  variant,
  primaryLabel,
  secondaryLabel,
  primaryColor,
  secondaryColor,
  hasSecondaryData,
  effectiveShowPrimary,
  effectiveShowSecondary,
  onToggleSeries,
}: {
  variant: TelemetryChartVariant;
  primaryLabel: string;
  secondaryLabel: string | null;
  primaryColor: TelemetryPrimaryColor;
  secondaryColor: TelemetrySecondaryColor;
  hasSecondaryData: boolean;
  effectiveShowPrimary: boolean;
  effectiveShowSecondary: boolean;
  onToggleSeries: (which: 'primary' | 'secondary') => void;
}) {
  const isClean = variant === 'clean';
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <button
        type="button"
        aria-pressed={effectiveShowPrimary}
        onClick={() => onToggleSeries('primary')}
        className={cn(
          'waygate-touch-target waygate-pill inline-flex h-7 items-center gap-1.5 rounded-sm border px-2.5 text-[0.75rem] leading-none transition-[opacity,border-color,background-color] duration-150 ease-out',
          effectiveShowPrimary
            ? 'border-line-hairline bg-elevated text-fg hover:border-line-rim'
            : 'border-transparent bg-input text-fg-muted opacity-60 hover:opacity-85',
        )}
      >
        {isClean ? (
          <svg width="14" height="4" viewBox="0 0 14 4" aria-hidden="true" className="shrink-0">
            <line
              x1="0"
              y1="2"
              x2="14"
              y2="2"
              stroke={PRIMARY_LEGEND_STROKE[primaryColor]}
              strokeWidth="2"
              strokeLinecap="round"
            />
          </svg>
        ) : (
          <span className={cn('size-2 rounded-full', PRIMARY_LEGEND_DOT[primaryColor])} aria-hidden="true" />
        )}
        <PillLabel>{primaryLabel}</PillLabel>
      </button>

      {secondaryLabel && hasSecondaryData ? (
        <button
          type="button"
          aria-pressed={effectiveShowSecondary}
          onClick={() => onToggleSeries('secondary')}
          className={cn(
            'waygate-touch-target waygate-pill inline-flex h-7 items-center gap-1.5 rounded-sm border px-2.5 text-[0.75rem] leading-none transition-[opacity,border-color,background-color] duration-150 ease-out',
            effectiveShowSecondary
              ? 'border-line-hairline bg-elevated text-fg hover:border-line-rim'
              : 'border-transparent bg-input text-fg-muted opacity-60 hover:opacity-85',
          )}
        >
          {isClean ? (
            <svg width="14" height="4" viewBox="0 0 14 4" aria-hidden="true" className="shrink-0">
              <line
                x1="0"
                y1="2"
                x2="14"
                y2="2"
                stroke={SECONDARY_LEGEND_STROKE[secondaryColor]}
                strokeWidth="2"
                strokeDasharray="3.5 2.5"
                strokeLinecap="round"
              />
            </svg>
          ) : (
            <span
              className={cn('size-2 rounded-full', SECONDARY_LEGEND_DOT[secondaryColor])}
              aria-hidden="true"
            />
          )}
          <PillLabel>{secondaryLabel}</PillLabel>
        </button>
      ) : null}
    </div>
  );
}

export function TelemetryChartHeader({
  title,
  headingLevel,
  badge,
  headerExtra,
  variant,
  primaryLabel,
  secondaryLabel,
  primaryColor,
  secondaryColor,
  hasSecondaryData,
  effectiveShowPrimary,
  effectiveShowSecondary,
  onToggleSeries,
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
  showTable,
  onToggleTable,
  tableToggleLabels,
  drillTo,
  drillLabel,
  hasData,
  loading,
  error,
  stats,
  secondaryStats,
  displayedPoint,
  isInspecting,
  valueFormatter,
  totalFormatter,
}: TelemetryChartHeaderProps) {
  const HeadingTag = headingLevel;
  const isClean = variant === 'clean';
  const showCleanSummary = isClean && !loading && !error && !showTable && hasData;
  const hasSecondHeaderRow =
    Boolean(headlineValue) || Boolean(tabs && tabs.length > 1 && onTabChange) || showCleanSummary;

  const legendControls = (
    <TelemetryLegendControls
      variant={variant}
      primaryLabel={primaryLabel}
      secondaryLabel={secondaryLabel}
      primaryColor={primaryColor}
      secondaryColor={secondaryColor}
      hasSecondaryData={hasSecondaryData}
      effectiveShowPrimary={effectiveShowPrimary}
      effectiveShowSecondary={effectiveShowSecondary}
      onToggleSeries={onToggleSeries}
    />
  );

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex min-w-0 flex-wrap items-center gap-2.5">
          <HeadingTag className="type-heading text-fg">{title}</HeadingTag>
          {badge ? (
            <Pill size="md" translate="no" className="mono border-line-hairline bg-input text-fg-secondary">
              {badge}
            </Pill>
          ) : null}
          {headerExtra}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {(isClean || !hasSecondHeaderRow) && hasSecondaryData ? legendControls : null}

          {onRangeChange ? (
            <SegmentedControl
              aria-label={`${title} ${resolvedLabels.timeRange}`}
              value={range}
              onValueChange={onRangeChange}
              options={rangeOptions.map((opt) => ({ value: opt, label: opt }))}
              size="sm"
            />
          ) : null}

          <Button variant="ghost" size="sm" aria-pressed={showTable} onClick={onToggleTable}>
            {showTable ? tableToggleLabels.showChart : tableToggleLabels.showTable}
          </Button>

          {drillTo ? <BentoDrillButton to={drillTo} aria-label={drillLabel} /> : null}
        </div>
      </div>

      {hasSecondHeaderRow ? (
        <div
          className={cn(
            'flex flex-wrap justify-between gap-x-3 gap-y-1',
            isClean ? 'min-h-[28px] items-baseline' : 'items-center',
          )}
        >
          {headlineValue ? (
            <div className="flex flex-wrap items-baseline gap-2">
              <span className="type-kpi num text-fg">{headlineValue}</span>
              {headlineUnit ? <span className="type-kpi-unit text-fg-muted">{headlineUnit}</span> : null}
              {!isClean && resolvedHeadlineDelta ? (
                <Pill
                  size="md"
                  className={cn(
                    'mono px-2',
                    resolvedHeadlineDelta.value >= 0
                      ? 'border-transparent bg-ok-tint text-ok'
                      : 'border-transparent bg-info-tint text-info',
                  )}
                >
                  {`${resolvedHeadlineDelta.formatted} ${resolvedLabels.vsAvg}`}
                </Pill>
              ) : null}
            </div>
          ) : tabs && tabs.length > 1 && onTabChange ? (
            <Tabs
              aria-label={`${title} ${resolvedLabels.metric}`}
              value={activeTab}
              onValueChange={onTabChange}
              items={tabs}
            />
          ) : (
            <span />
          )}

          {isClean ? (
            showCleanSummary ? (
              <TelemetryCleanReadout
                range={range}
                primaryLabel={primaryLabel}
                secondaryLabel={secondaryLabel}
                secondaryColor={secondaryColor}
                hasSecondaryData={hasSecondaryData}
                effectiveShowPrimary={effectiveShowPrimary}
                effectiveShowSecondary={effectiveShowSecondary}
                stats={stats}
                secondaryStats={secondaryStats}
                displayedPoint={displayedPoint}
                isInspecting={isInspecting}
                avgShortLabel={resolvedLabels.avgShort}
                peakLabel={resolvedLabels.peak}
                noSampleLabel={resolvedLabels.noSample}
                valueFormatter={valueFormatter}
                totalFormatter={totalFormatter}
              />
            ) : null
          ) : (
            legendControls
          )}
        </div>
      ) : null}
    </>
  );
}
