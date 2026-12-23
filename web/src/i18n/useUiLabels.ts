import { useCallback, useMemo } from 'react';
import { useI18n } from './context';
import { formatPlural } from './plural';

export type LocalizableStatusKey =
  | 'up'
  | 'degraded'
  | 'unreachable'
  | 'disabled'
  | 'in_sync'
  | 'drifted'
  | 'apply_error'
  | 'unknown'
  | 'active'
  | 'limited'
  | 'expired'
  | 'critical'
  | 'warning'
  | 'info'
  | 'resolved'
  | 'muted'
  | 'rolled_back'
  | 'failed';

export type LocalizableSseState = 'live' | 'paused' | 'polling' | 'reconnecting' | 'connecting';

export function useDataTableLabels() {
  const { t, lang } = useI18n();
  return useMemo(
    () => ({
      showingRange: (start: number, end: number, total: number) =>
        t('common.table.showingRange', { start, end, total }),
      showingWindowCap: (count: number, label: string, cap: number) =>
        formatPlural(
          lang,
          count,
          {
            one: t('common.table.showingWindowCapOne'),
            few: t('common.table.showingWindowCapFew'),
            many: t('common.table.showingWindowCap'),
            other: t('common.table.showingWindowCap'),
          },
          { label, cap },
        ),
      records: t('common.table.records'),
      page: (pageNum: number) => t('common.table.page', { page: pageNum }),
      previous: t('common.table.previous'),
      next: t('common.table.next'),
      retry: t('common.table.retry'),
      showDetails: t('common.table.showDetails'),
      hideDetails: t('common.table.hideDetails'),
      expandRow: t('common.table.expandRow'),
      expandDetails: t('common.table.expandDetails'),
      collapseDetails: t('common.table.collapseDetails'),
      sortBy: t('common.table.sortBy'),
      sortOrderPlaceholder: t('common.table.sortOrderPlaceholder'),
      sortAscending: t('common.table.sortAscending'),
      sortDescending: t('common.table.sortDescending'),
    }),
    [lang, t],
  );
}

export function useTelemetryChartLabels() {
  const { t } = useI18n();
  return useMemo(
    () => ({
      peak: t('common.chart.peak'),
      avgShort: t('common.chart.avgShort'),
      vsAvg: t('common.chart.vsAvg'),
      vsPrefix: t('common.chart.vsPrefix'),
      noSample: t('common.chart.noSample'),
      timestampUtc: t('common.chart.timestampUtc'),
      telemetryError: t('common.chart.telemetryError'),
      retry: t('common.chart.retry'),
      windowAvg: t('common.chart.windowAvg'),
      timeRange: t('common.chart.timeRange'),
      metric: t('common.chart.metric'),
      summaryAria: t('common.chart.summaryAria'),
    }),
    [t],
  );
}

export function useStatusLabel() {
  const { t } = useI18n();
  return useCallback((status: LocalizableStatusKey): string => t(`common.statusLabels.${status}`), [t]);
}

export function useSseStateLabel() {
  const { t } = useI18n();
  return useCallback((state: LocalizableSseState): string => t(`common.sse.${state}`), [t]);
}
