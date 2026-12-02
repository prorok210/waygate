import { useMemo, useState } from 'react';
import { useQueries } from '@tanstack/react-query';
import type { MetricPointDTO, NodeDTO, TimeseriesRange } from '@/api/types';
import { useI18n } from '@/i18n';
import { metricsQueries } from '../api/metrics.queries';
import { aggregateClusterTimeseries, extractOverviewTelemetrySeries } from '../model/telemetrySeries';
import type { TelemetryMetricKey } from '../model/telemetrySeries';

export type TelemetryTarget = 'all' | number;

export function useOverviewTelemetry(nodes: readonly NodeDTO[], defaultNodeId: number | null) {
  const { t } = useI18n();
  const [activeMetric, setActiveMetric] = useState<TelemetryMetricKey>('throughput');
  const [range, setRange] = useState<TimeseriesRange>('1h');
  const [selectedTarget, setSelectedTarget] = useState<TelemetryTarget>('all');

  const effectiveTarget = useMemo<TelemetryTarget | null>(() => {
    if (nodes.length === 0) return null;
    if (selectedTarget === 'all') return 'all';
    return nodes.some((n) => n.id === selectedTarget) ? selectedTarget : 'all';
  }, [nodes, selectedTarget]);

  const targetNodeIds = useMemo<readonly number[]>(() => {
    if (effectiveTarget === null) return [];
    if (effectiveTarget === 'all') return nodes.map((n) => n.id);
    return [effectiveTarget];
  }, [effectiveTarget, nodes]);

  const timeseriesQueries = useQueries({
    queries: targetNodeIds.map((nodeId) => metricsQueries.timeseries(nodeId, range)),
  });

  const rawTimeseriesPoints = useMemo<readonly MetricPointDTO[]>(() => {
    if (effectiveTarget === null) return [];
    if (effectiveTarget === 'all') {
      const series: (readonly MetricPointDTO[])[] = [];
      for (const query of timeseriesQueries) {
        if (query.data?.points && query.data.points.length > 0) {
          series.push(query.data.points);
        }
      }
      return aggregateClusterTimeseries(series);
    }
    return timeseriesQueries[0]?.data?.points ?? [];
  }, [effectiveTarget, timeseriesQueries]);

  const hasQueries = timeseriesQueries.length > 0;
  const anyPending = timeseriesQueries.some((q) => q.isPending);
  const allErrored = hasQueries && timeseriesQueries.every((q) => q.isError);
  const timeseriesLoading = hasQueries && rawTimeseriesPoints.length === 0 && anyPending;

  const firstError = allErrored ? timeseriesQueries.find((q) => q.isError)?.error : null;
  const timeseriesError = allErrored
    ? firstError instanceof Error
      ? firstError.message
      : t('overview.telemetryErrorFallback')
    : null;

  const chartSeries = useMemo(
    () => extractOverviewTelemetrySeries(rawTimeseriesPoints, activeMetric),
    [activeMetric, rawTimeseriesPoints],
  );

  const chartLabels = useMemo(() => {
    if (activeMetric === 'throughput') {
      return {
        primary: t('overview.telemetryPrimaryThroughput'),
        secondary: t('overview.telemetrySecondaryThroughput'),
      };
    }
    if (activeMetric === 'cpu') {
      return {
        primary: t('overview.telemetryPrimaryCpu'),
        secondary: chartSeries.hasSecondary ? t('overview.telemetrySecondaryRam') : null,
      };
    }
    if (activeMetric === 'ram') {
      return {
        primary: t('overview.telemetryPrimaryRam'),
        secondary: t('overview.telemetrySecondaryDisk'),
      };
    }
    return {
      primary: t('overview.telemetryPrimaryUsers'),
      secondary: null,
    };
  }, [activeMetric, chartSeries.hasSecondary, t]);

  const chartTabs = useMemo(
    () => [
      { value: 'throughput', label: t('overview.telemetryTabThroughput') },
      { value: 'cpu', label: t('overview.telemetryTabCpu') },
      { value: 'ram', label: t('overview.telemetryTabRam') },
      { value: 'users', label: t('overview.telemetryTabUsers') },
    ],
    [t],
  );

  const effectiveNodeId = typeof effectiveTarget === 'number' ? effectiveTarget : defaultNodeId;

  return {
    activeMetric,
    setActiveMetric,
    range,
    setRange,
    effectiveTarget,
    setSelectedTarget,
    effectiveNodeId,
    chartSeries,
    chartLabels,
    chartTabs,
    timeseriesLoading,
    timeseriesError,
    refetchTimeseries: () => {
      for (const query of timeseriesQueries) {
        void query.refetch();
      }
    },
  };
}
