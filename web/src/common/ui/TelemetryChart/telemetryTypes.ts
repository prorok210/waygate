import type { ReactNode } from 'react';
import type { TabItem } from '../Tabs';
import type { TelemetryRange, TelemetrySeriesPoint } from './telemetryMath';

export type TelemetryPrimaryColor = 'info' | 'purple' | 'ok' | 'accent' | 'teal';
export type TelemetrySecondaryColor = 'ok' | 'teal' | 'purple';
export type TelemetryChartVariant = 'default' | 'clean';

export interface TelemetryChartLabels {
  peak?: string;
  avgShort?: string;
  vsAvg?: string;
  vsPrefix?: string;
  noSample?: string;
  timestampUtc?: string;
  telemetryError?: string;
  retry?: string;
  windowAvg?: string;
  timeRange?: string;
  metric?: string;
  summaryAria?: string;
}

export const DEFAULT_TELEMETRY_CHART_LABELS: Required<TelemetryChartLabels> = {
  peak: 'Peak',
  avgShort: 'Avg',
  vsAvg: 'vs avg',
  vsPrefix: 'vs',
  noSample: 'No sample',
  timestampUtc: 'Timestamp (UTC)',
  telemetryError: 'TELEMETRY ERROR',
  retry: 'Retry',
  windowAvg: 'Window avg',
  timeRange: 'time range',
  metric: 'metric',
  summaryAria:
    '{{title}} ({{primary}}): latest {{latest}}, minimum {{min}}, maximum {{max}}, {{avgLabel}} {{avg}}. Use Left and Right arrow keys to inspect samples.',
};

export interface TelemetryChartHeadlineDelta {
  value: number;
  formatted: string;
}

export interface TelemetryChartReferenceLine {
  value: number;
  label: string;
  tone?: 'muted' | 'warn' | 'info';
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
  formatTotal?: (total: number) => string;
  yAxisMax?: number;
  referenceLine?: TelemetryChartReferenceLine;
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
  compact?: boolean;
  variant?: TelemetryChartVariant;
  loading?: boolean;
  error?: string | null;
  onRetry?: () => void;
  emptyTitle?: string;
  emptyDescription?: string;
  className?: string;
}
