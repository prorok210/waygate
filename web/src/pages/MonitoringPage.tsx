import { useCallback, useEffect, useRef, useState } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeSummaryMetric,
  TimeseriesRange
} from "../api/types";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import {
  fetchClusterTimeseries,
  refreshMonitoringWithSeries,
  resolveNextMonitoringSelection,
  resolveRefreshedTimeseries,
  selectClusterTimeseriesNodeIds,
  type ClusterTimeseriesData,
  type MonitoringNodeSelection
} from "./dashboardHelpers";
import { ClusterLoadOverviewCard, MonitoringChartsSection } from "./MonitoringSections";

const LIVE_POLL_INTERVAL_MS = 15_000;

interface MonitoringPageProps {
  api: WaygateApiClient;
  initialSummary?: MetricsSummaryDTO | null;
  initialTimeseries?: MetricsTimeseriesDTO | null;
  initialClusterTimeseries?: ClusterTimeseriesData | null;
  onAlertCountChange?: (count: number) => void;
}

interface MonitoringLatestRef {
  selectedNodeId: MonitoringNodeSelection;
  range: TimeseriesRange;
  nodes: NodeSummaryMetric[];
}

function initialNodeSelection(
  initialSummary: MetricsSummaryDTO | null,
  initialTimeseries: MetricsTimeseriesDTO | null,
  initialClusterTimeseries: ClusterTimeseriesData | null
): MonitoringNodeSelection {
  if (initialClusterTimeseries) {
    return "all";
  }
  if (initialTimeseries) {
    return initialTimeseries.node_id;
  }
  const nodes = initialSummary?.nodes ?? [];
  if (nodes.length > 1) {
    return "all";
  }
  return nodes[0]?.node_id ?? null;
}

function useMonitoringState(props: MonitoringPageProps) {
  const {
    initialSummary = null,
    initialTimeseries = null,
    initialClusterTimeseries = null
  } = props;

  const [summary, setSummary] = useState<MetricsSummaryDTO | null>(initialSummary);
  const [selectedNodeId, setSelectedNodeId] = useState<MonitoringNodeSelection>(() =>
    initialNodeSelection(initialSummary, initialTimeseries, initialClusterTimeseries)
  );
  const [range, setRange] = useState<TimeseriesRange>(
    initialClusterTimeseries?.range ?? initialTimeseries?.range ?? "1h"
  );
  const [timeseries, setTimeseries] = useState<MetricsTimeseriesDTO | null>(initialTimeseries);
  const [clusterTimeseries, setClusterTimeseries] = useState<ClusterTimeseriesData | null>(
    initialClusterTimeseries
  );
  const [loading, setLoading] = useState(false);
  const [liveEnabled, setLiveEnabled] = useState(true);
  const [lastUpdatedAt, setLastUpdatedAt] = useState<number | null>(null);
  const initialClusterIdsKey = selectClusterTimeseriesNodeIds(
    initialSummary?.nodes ?? []
  ).join(",");
  const initialSeriesKey = initialClusterTimeseries
    ? `all:${initialClusterTimeseries.range}:${initialClusterIdsKey}`
    : initialTimeseries
      ? `${initialTimeseries.node_id}:${initialTimeseries.range}`
      : null;
  const [loadedSeriesKey, setLoadedSeriesKey] = useState<string | null>(initialSeriesKey);
  const skipSeriesEffectKeyRef = useRef<string | null>(initialSeriesKey);
  const mountedRef = useRef(true);
  const refreshSeqRef = useRef(0);
  const inFlightRef = useRef(false);
  const latestRef = useRef<MonitoringLatestRef>({
    selectedNodeId,
    range,
    nodes: summary?.nodes ?? []
  });

  useEffect(() => {
    latestRef.current = {
      selectedNodeId,
      range,
      nodes: summary?.nodes ?? []
    };
  }, [selectedNodeId, range, summary]);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  return {
    summary,
    setSummary,
    selectedNodeId,
    setSelectedNodeId,
    range,
    setRange,
    timeseries,
    setTimeseries,
    clusterTimeseries,
    setClusterTimeseries,
    loading,
    setLoading,
    loadedSeriesKey,
    setLoadedSeriesKey,
    liveEnabled,
    setLiveEnabled,
    lastUpdatedAt,
    setLastUpdatedAt,
    skipSeriesEffectKeyRef,
    mountedRef,
    refreshSeqRef,
    inFlightRef,
    latestRef
  };
}

function useMonitoringData(props: MonitoringPageProps) {
  const { onAlertCountChange } = props;
  const st = useMonitoringState(props);
  const stRef = useRef(st);
  useEffect(() => {
    stRef.current = st;
  }, [st]);

  const applySnapshot = useCallback(
    (sumRes: MetricsSummaryDTO) => {
      const cur = stRef.current;
      if (!cur.mountedRef.current) {
        return;
      }
      cur.setSummary(sumRes);
      onAlertCountChange?.(sumRes.active_alerts_count);
      cur.setSelectedNodeId((prev) => resolveNextMonitoringSelection(prev, sumRes.nodes));
      cur.setLastUpdatedAt(Date.now());
    },
    [onAlertCountChange]
  );

  return { ...st, applySnapshot };
}

function buildMonitoringSeriesKey(
  selection: MonitoringNodeSelection,
  range: TimeseriesRange,
  clusterKey: string
): string | null {
  if (selection === "all") {
    return `all:${range}:${clusterKey}`;
  }
  return selection !== null ? `${selection}:${range}` : null;
}

function applyMonitoringSeriesResult(
  st: ReturnType<typeof useMonitoringData>,
  reqSnap: MonitoringLatestRef,
  result: Awaited<ReturnType<typeof refreshMonitoringWithSeries>>,
  silent: boolean,
  onSeriesError: (msg: string) => void,
  onClearSeriesError: () => void
) {
  const currentClusterKey = selectClusterTimeseriesNodeIds(reqSnap.nodes).join(",");
  const nextClusterKey = selectClusterTimeseriesNodeIds(result.summary.nodes).join(",");
  const selectionChanged = result.nextNodeId !== reqSnap.selectedNodeId;
  const clusterChanged = result.nextNodeId === "all" && nextClusterKey !== currentClusterKey;
  const nextKey = buildMonitoringSeriesKey(result.nextNodeId, reqSnap.range, nextClusterKey);
  st.skipSeriesEffectKeyRef.current = selectionChanged || clusterChanged ? nextKey : null;
  st.setSelectedNodeId(result.nextNodeId);
  st.setTimeseries((prev) => resolveRefreshedTimeseries(prev, reqSnap.selectedNodeId, result));
  if (result.nextNodeId === "all") {
    st.setClusterTimeseries(result.clusterTimeseries);
  }
  if (nextKey !== null) {
    st.setLoadedSeriesKey(nextKey);
  }
  if (result.timeseriesError && !silent) {
    onSeriesError(result.timeseriesError);
  } else if (!result.timeseriesError) {
    onClearSeriesError();
  }
}

function useMonitoringRefresh(
  api: WaygateApiClient,
  state: ReturnType<typeof useMonitoringData>,
  onAlertCountChange?: (count: number) => void
) {
  const { t } = useI18n();
  const toast = useToast();
  const stateRef = useRef(state);
  useEffect(() => {
    stateRef.current = state;
  }, [state]);

  return useCallback(
    async (options?: { silent?: boolean }) => {
      const st = stateRef.current;
      const silent = options?.silent ?? false;
      if (silent && st.inFlightRef.current) {
        return;
      }
      const reqSeq = ++st.refreshSeqRef.current;
      const reqSnap = { ...st.latestRef.current };
      st.inFlightRef.current = true;
      if (!silent) {
        st.setLoading(true);
        toast.dismiss("monitoring-load");
      }
      try {
        const result = await refreshMonitoringWithSeries(api, {
          selectedNodeId: reqSnap.selectedNodeId,
          range: reqSnap.range,
          formatPartialError: (failed, total) =>
            t("monitoring.partialTimeseriesError", { failed, total })
        });
        if (!st.mountedRef.current || st.refreshSeqRef.current !== reqSeq) {
          return;
        }
        const liveSnap = st.latestRef.current;
        st.setSummary(result.summary);
        onAlertCountChange?.(result.summary.active_alerts_count);
        st.setLastUpdatedAt(Date.now());
        if (
          liveSnap.selectedNodeId === reqSnap.selectedNodeId &&
          liveSnap.range === reqSnap.range
        ) {
          applyMonitoringSeriesResult(
            st,
            reqSnap,
            result,
            silent,
            (msg) => toast.error(msg, { id: "monitoring-ts" }),
            () => toast.dismiss("monitoring-ts")
          );
        }
      } catch (err) {
        if (st.mountedRef.current && st.refreshSeqRef.current === reqSeq && !silent) {
          toast.error(err instanceof Error ? err.message : t("monitoring.loadError"), {
            id: "monitoring-load"
          });
        }
      } finally {
        if (st.refreshSeqRef.current === reqSeq) {
          st.inFlightRef.current = false;
        }
        if (st.mountedRef.current && !silent) {
          st.setLoading(false);
        }
      }
    },
    [api, onAlertCountChange, t, toast]
  );
}

function useMonitoringLivePolling(
  initialSummary: MetricsSummaryDTO | null | undefined,
  liveEnabled: boolean,
  handleRefresh: (options?: { silent?: boolean }) => Promise<void>
) {
  useEffect(() => {
    if (initialSummary || !liveEnabled || typeof window === "undefined") {
      return;
    }
    const timer = window.setInterval(() => {
      if (typeof document !== "undefined" && document.visibilityState !== "visible") {
        return;
      }
      void handleRefresh({ silent: true });
    }, LIVE_POLL_INTERVAL_MS);

    if (typeof document === "undefined") {
      return () => window.clearInterval(timer);
    }
    const onVisibility = () => {
      if (document.visibilityState === "visible") {
        void handleRefresh({ silent: true });
      }
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [initialSummary, liveEnabled, handleRefresh]);
}

function useMonitoringEffects(
  api: WaygateApiClient,
  initialSummary: MetricsSummaryDTO | null | undefined,
  state: ReturnType<typeof useMonitoringData>,
  handleRefresh: (options?: { silent?: boolean }) => Promise<void>
) {
  const { t } = useI18n();
  const toast = useToast();
  const {
    applySnapshot,
    liveEnabled,
    range,
    selectedNodeId,
    setClusterTimeseries,
    setLastUpdatedAt,
    setLoadedSeriesKey,
    setTimeseries,
    skipSeriesEffectKeyRef,
    summary
  } = state;

  const nodeIdsKey = selectClusterTimeseriesNodeIds(summary?.nodes ?? []).join(",");

  useEffect(() => {
    if (initialSummary) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const sumRes = await api.getMetricsSummary();
        if (!cancelled) {
          toast.dismiss("monitoring-load");
          applySnapshot(sumRes);
        }
      } catch (err) {
        if (!cancelled) {
          toast.error(err instanceof Error ? err.message : t("monitoring.loadError"), {
            id: "monitoring-load"
          });
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, applySnapshot, initialSummary, t, toast]);

  useEffect(() => {
    if (selectedNodeId === null) {
      skipSeriesEffectKeyRef.current = null;
      return;
    }
    const key =
      selectedNodeId === "all" ? `all:${range}:${nodeIdsKey}` : `${selectedNodeId}:${range}`;
    const skipKey = skipSeriesEffectKeyRef.current;
    skipSeriesEffectKeyRef.current = null;
    if (skipKey === key) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        if (selectedNodeId === "all") {
          const ids = nodeIdsKey
            ? nodeIdsKey
                .split(",")
                .map((s) => Number(s))
                .filter((n) => Number.isFinite(n))
            : [];
          const res = await fetchClusterTimeseries(api, ids, range, (failed, total) =>
            t("monitoring.partialTimeseriesError", { failed, total })
          );
          if (!cancelled) {
            setClusterTimeseries(res.data);
            if (res.error) {
              toast.error(res.error, { id: "monitoring-ts" });
            } else {
              toast.dismiss("monitoring-ts");
            }
            setLoadedSeriesKey(key);
            setLastUpdatedAt(Date.now());
          }
          return;
        }
        const tsRes = await api.getMetricsTimeseries(selectedNodeId, range);
        if (!cancelled) {
          toast.dismiss("monitoring-ts");
          setTimeseries(tsRes);
          setLoadedSeriesKey(key);
          setLastUpdatedAt(Date.now());
        }
      } catch (err) {
        if (!cancelled) {
          setLoadedSeriesKey(key);
          toast.error(err instanceof Error ? err.message : t("monitoring.timeseriesError"), {
            id: "monitoring-ts"
          });
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [
    api,
    nodeIdsKey,
    range,
    selectedNodeId,
    setClusterTimeseries,
    setLastUpdatedAt,
    setLoadedSeriesKey,
    setTimeseries,
    skipSeriesEffectKeyRef,
    t,
    toast
  ]);

  useMonitoringLivePolling(initialSummary, liveEnabled, handleRefresh);
}

export function MonitoringPage(props: MonitoringPageProps) {
  const { api, initialSummary = null } = props;
  const state = useMonitoringData(props);
  const handleRefresh = useMonitoringRefresh(api, state, props.onAlertCountChange);
  useMonitoringEffects(api, initialSummary, state, handleRefresh);

  const nodes = state.summary?.nodes ?? [];
  const effectiveTimeseries =
    typeof state.selectedNodeId === "number" ? state.timeseries : null;
  const effectiveClusterTimeseries =
    state.selectedNodeId === "all" ? state.clusterTimeseries : null;
  const currentSeriesKey =
    state.selectedNodeId === null
      ? null
      : state.selectedNodeId === "all"
        ? `all:${state.range}:${selectClusterTimeseriesNodeIds(nodes).join(",")}`
        : `${state.selectedNodeId}:${state.range}`;
  const seriesLoading =
    currentSeriesKey !== null && state.loadedSeriesKey !== currentSeriesKey;

  return (
    <>
      <ClusterLoadOverviewCard
        nodes={nodes}
        selectedNodeId={state.selectedNodeId}
        loading={state.loading}
        liveEnabled={state.liveEnabled}
        lastUpdatedAt={state.lastUpdatedAt}
        onToggleLive={() => state.setLiveEnabled((prev) => !prev)}
        onRefresh={() => void handleRefresh()}
        onSelectNode={state.setSelectedNodeId}
      />

      <MonitoringChartsSection
        nodes={nodes}
        selectedNodeId={state.selectedNodeId}
        range={state.range}
        timeseries={effectiveTimeseries}
        clusterTimeseries={effectiveClusterTimeseries}
        loading={state.loading}
        seriesLoading={seriesLoading}
        onRefresh={() => void handleRefresh()}
        onSelectNode={state.setSelectedNodeId}
        onSelectRange={state.setRange}
      />
    </>
  );
}
