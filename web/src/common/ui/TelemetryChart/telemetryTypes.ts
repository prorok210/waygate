import type { ReactNode } from 'react';
import type { TabItem } from '../Tabs';
import type { TelemetryRange, TelemetrySeriesPoint } from './telemetryMath';

export type TelemetryPrimaryColor = 'info' | 'purple' | 'ok' | 'accent';
export type TelemetrySecondaryColor = 'ok' | 'teal' | 'purple';

export interface TelemetryChartLabels {
  peak?: string;
  vsAvg?: string;
  vsPrefix?: string;
  noSample?: string;
  timestampUtc?: string;
  telemetryError?: string;
  retry?: string;
  windowAvg?: string;
  timeRange?: string;
  metric?: string;
}

export const DEFAULT_TELEMETRY_CHART_LABELS: Required<TelemetryChartLabels> = {
  peak: 'Peak',
  vsAvg: 'vs avg',
  vsPrefix: 'vs',
  noSample: 'No sample',
  timestampUtc: 'Timestamp (UTC)',
  telemetryError: 'TELEMETRY ERROR',
  retry: 'Retry',
  windowAvg: 'Window avg',
  timeRange: 'time range',
  metric: 'metric',
};

export interface TelemetryChartHeadlineDelta {
  value: number;
  formatted: string;
}

export interface TelemetryChartProps {
  title: string;
  headingLevel?: 'h2' | 'h3';
  badge?: string;
  headerExtra?: ReactNode;
  points: readonly TelemetrySeriesPoint[];
  primaryLabel: string;
  secondaryLabel?: string | null;
  primaryColor?: TelemetryPrimaryColor;
  secondaryColor?: TelemetrySecondaryColor;
  unit?: string;
  formatValue?: (val: number) => string;
  formatAxisTick?: (val: number) => string;
  formatDelta?: (delta: number) => string;
  formatTotal?: (total: number) => string;
  yAxisMax?: number;
  range?: TelemetryRange;
  onRangeChange?: (next: TelemetryRange) => void;
  rangeOptions?: readonly TelemetryRange[];
  tabs?: readonly TabItem<string>[];
  activeTab?: string;
  onTabChange?: (next: string) => void;
  headlineValue?: string;
  headlineUnit?: string;
  headlineDelta?: TelemetryChartHeadlineDelta | null;
  averageLabel?: string;
  labels?: TelemetryChartLabels;
  drillTo?: string;
  drillLabel?: string;
  height?: number;
  loading?: boolean;
  error?: string | null;
  onRetry?: () => void;
  emptyTitle?: string;
  emptyDescription?: string;
  tableToggleLabels?: {
    showTable: string;
    showChart: string;
  };
  className?: string;
}
