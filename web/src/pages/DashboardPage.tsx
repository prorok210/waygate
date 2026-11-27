import { useCallback, useEffect, useRef, useState } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  AlertEventDTO,
  AuditLogDTO,
  GeneralSettingsDTO,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeSummaryMetric,
  TimeseriesRange
} from "../api/types";
import { StatusBanners } from "../components/StatusBanners";
import { useI18n } from "../i18n";
import {
  fetchClusterTimeseries,
  resolveNextMonitoringSelection,
  selectClusterTimeseriesNodeIds,
  type ClusterTimeseriesData,
  type MonitoringNodeSelection
} from "./dashboardHelpers";
import {
  CompactNodesGrid,
  DashboardAlertsAndAudit,
  ExecutiveKpiGrid,
  PlaceholderUrlBanner,
  QuickActionsRow,
  SummaryTrafficCard
} from "./DashboardSections";

const DASHBOARD_POLL_INTERVAL_MS = 15_000;

export interface DashboardNavigateActions {
  toMonitoring: () => void;
  toUsers: () => void;
  toUpstreams: () => void;
  toNodes: () => void;
  toIp: () => void;
  toAudit: () => void;
  toSettingsGeneral: () => void;
}

interface DashboardPageProps {
  api: WaygateApiClient;
  initialSummary?: MetricsSummaryDTO | null;
  initialTimeseries?: MetricsTimeseriesDTO | null;
  initialEvents?: AlertEventDTO[];
  initialAudit?: AuditLogDTO[];
  initialGeneralSettings?: GeneralSettingsDTO | null;
  onAlertCountChange?: (count: number) => void;
  onNavigate?: Partial<DashboardNavigateActions>;
}

interface OverviewLatestRef {
  selectedNodeId: MonitoringNodeSelection;
  range: TimeseriesRange;
  nodes: NodeSummaryMetric[];
}

function initialDashboardSelection(
  initialSummary: MetricsSummaryDTO | null,
  initialTimeseries: MetricsTimeseriesDTO | null
): MonitoringNodeSelection {
  if (initialTimeseries) {
    return initialTimeseries.node_id;
  }
  const nodes = initialSummary?.nodes ?? [];
  if (nodes.length > 1) {
    return "all";
  }
  return nodes[0]?.node_id ?? null;
}

function useOverviewState(props: DashboardPageProps) {
  const {
    initialSummary = null,
    initialTimeseries = null,
    initialEvents = [],
    initialAudit = [],
    initialGeneralSettings = null
  } = props;

  const [summary, setSummary] = useState<MetricsSummaryDTO | null>(initialSummary);
  const [selectedNodeId, setSelectedNodeId] = useState<MonitoringNodeSelection>(() =>
    initialDashboardSelection(initialSummary, initialTimeseries)
  );
  const [range, setRange] = useState<TimeseriesRange>(initialTimeseries?.range ?? "1h");
  const [timeseries, setTimeseries] = useState<MetricsTimeseriesDTO | null>(initialTimeseries);
  const [clusterTimeseries, setClusterTimeseries] = useState<ClusterTimeseriesData | null>(
    null
  );
  const [events, setEvents] = useState<AlertEventDTO[]>(initialEvents);
  const [audit, setAudit] = useState<AuditLogDTO[]>(initialAudit);
  const [generalSettings, setGeneralSettings] = useState<GeneralSettingsDTO | null>(
    initialGeneralSettings
  );
  const [loading, setLoading] = useState(false);
  const initialKey = initialTimeseries
    ? `${initialTimeseries.node_id}:${initialTimeseries.range}`
    : null;
  const [loadedSeriesKey, setLoadedSeriesKey] = useState<string | null>(initialKey);
  const [liveEnabled, setLiveEnabled] = useState(true);
  const [lastUpdatedAt, setLastUpdatedAt] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);

  const mountedRef = useRef(true);
  const refreshSeqRef = useRef(0);
  const inFlightRef = useRef(false);
  const skipSeriesEffectKeyRef = useRef<string | null>(initialKey);
  const latestRef = useRef<OverviewLatestRef>({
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
    events,
    setEvents,
    audit,
    setAudit,
    generalSettings,
    setGeneralSettings,
    loading,
    setLoading,
    loadedSeriesKey,
    setLoadedSeriesKey,
    liveEnabled,
    setLiveEnabled,
    lastUpdatedAt,
    setLastUpdatedAt,
    error,
    setError,
    mountedRef,
    refreshSeqRef,
    inFlightRef,
    skipSeriesEffectKeyRef,
    latestRef
  };
}

function useOverviewEffects(
  props: DashboardPageProps,
  st: ReturnType<typeof useOverviewState>,
  loadOverview: (options?: { silent?: boolean }) => Promise<void>,
  applyOverviewResults: (
    results: [
      PromiseSettledResult<MetricsSummaryDTO>,
      PromiseSettledResult<{ items: AlertEventDTO[] }>,
      PromiseSettledResult<{ items: AuditLogDTO[] }>,
      PromiseSettledResult<GeneralSettingsDTO>
    ],
    silent?: boolean
  ) => void
) {
  const { api, initialSummary = null, initialTimeseries = null } = props;
  const {
    liveEnabled,
    range,
    selectedNodeId,
    setClusterTimeseries,
    setLoadedSeriesKey,
    setTimeseries,
    skipSeriesEffectKeyRef,
    summary
  } = st;

  const nodeIdsKey = selectClusterTimeseriesNodeIds(summary?.nodes ?? []).join(",");
  const desiredSeriesKey =
    selectedNodeId === null
      ? null
      : selectedNodeId === "all"
        ? `all:${range}:${nodeIdsKey}`
        : `${selectedNodeId}:${range}`;

  useEffect(() => {
    if (initialSummary) {
      return;
    }
    let cancelled = false;
    void (async () => {
      const results = await Promise.allSettled([
        api.getMetricsSummary(),
        api.listAlertEvents({ limit: 15 }),
        api.listAudit({ limit: 5 }),
        api.getGeneralSettings()
      ]);
      if (!cancelled) {
        applyOverviewResults(results);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, applyOverviewResults, initialSummary]);

  useEffect(() => {
    if (desiredSeriesKey === null) {
      skipSeriesEffectKeyRef.current = null;
      return;
    }
    const skipKey = skipSeriesEffectKeyRef.current;
    skipSeriesEffectKeyRef.current = null;
    if (
      skipKey === desiredSeriesKey ||
      (initialTimeseries &&
        selectedNodeId === initialTimeseries.node_id &&
        range === initialTimeseries.range)
    ) {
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
          const res = await fetchClusterTimeseries(api, ids, range);
          if (!cancelled) {
            setClusterTimeseries(res.data);
            setLoadedSeriesKey(desiredSeriesKey);
          }
          return;
        }
        if (typeof selectedNodeId === "number") {
          const res = await api.getMetricsTimeseries(selectedNodeId, range);
          if (!cancelled) {
            setTimeseries(res);
            setLoadedSeriesKey(desiredSeriesKey);
          }
        }
      } catch {
        if (!cancelled) {
          setLoadedSeriesKey(desiredSeriesKey);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [
    api,
    desiredSeriesKey,
    initialTimeseries,
    nodeIdsKey,
    range,
    selectedNodeId,
    setClusterTimeseries,
    setLoadedSeriesKey,
    setTimeseries,
    skipSeriesEffectKeyRef
  ]);

  useEffect(() => {
    if (initialSummary || !liveEnabled || typeof window === "undefined") {
      return;
    }
    const timer = window.setInterval(() => {
      if (typeof document !== "undefined" && document.visibilityState !== "visible") {
        return;
      }
      void loadOverview({ silent: true });
    }, DASHBOARD_POLL_INTERVAL_MS);

    if (typeof document === "undefined") {
      return () => window.clearInterval(timer);
    }
    const onVisibility = () => {
      if (document.visibilityState === "visible") {
        void loadOverview({ silent: true });
      }
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [initialSummary, liveEnabled, loadOverview]);

  return desiredSeriesKey !== null && st.loadedSeriesKey !== desiredSeriesKey;
}

interface FetchedOverviewSeries {
  nextSel: MonitoringNodeSelection;
  nextKey: string | null;
  nextClusterKey: string;
  timeseries: MetricsTimeseriesDTO | null;
  clusterTimeseries: ClusterTimeseriesData | null;
}

async function fetchOverviewSeries(
  api: WaygateApiClient,
  reqSnap: OverviewLatestRef,
  nodes: NodeSummaryMetric[]
): Promise<FetchedOverviewSeries> {
  const nextSel = resolveNextMonitoringSelection(reqSnap.selectedNodeId, nodes);
  const nextIds = selectClusterTimeseriesNodeIds(nodes);
  const nextClusterKey = nextIds.join(",");
  const nextKey =
    nextSel === null
      ? null
      : nextSel === "all"
        ? `all:${reqSnap.range}:${nextClusterKey}`
        : `${nextSel}:${reqSnap.range}`;

  if (nextSel === null) {
    return { nextSel, nextKey, nextClusterKey, timeseries: null, clusterTimeseries: null };
  }
  try {
    if (nextSel === "all") {
      const res = await fetchClusterTimeseries(api, nextIds, reqSnap.range);
      return {
        nextSel,
        nextKey,
        nextClusterKey,
        timeseries: null,
        clusterTimeseries: res.data
      };
    }
    const res = await api.getMetricsTimeseries(nextSel, reqSnap.range);
    return { nextSel, nextKey, nextClusterKey, timeseries: res, clusterTimeseries: null };
  } catch {
    return { nextSel, nextKey, nextClusterKey, timeseries: null, clusterTimeseries: null };
  }
}

function applyOverviewSeriesBatch(
  st: ReturnType<typeof useOverviewState>,
  reqSnap: OverviewLatestRef,
  fetched: FetchedOverviewSeries
) {
  const prevClusterKey = selectClusterTimeseriesNodeIds(reqSnap.nodes).join(",");
  const selectionChanged = fetched.nextSel !== reqSnap.selectedNodeId;
  const clusterChanged =
    fetched.nextSel === "all" && fetched.nextClusterKey !== prevClusterKey;
  st.skipSeriesEffectKeyRef.current =
    selectionChanged || clusterChanged ? fetched.nextKey : null;
  st.setSelectedNodeId(fetched.nextSel);
  if (fetched.nextSel === "all" && fetched.clusterTimeseries) {
    st.setClusterTimeseries(fetched.clusterTimeseries);
  } else if (typeof fetched.nextSel === "number" && fetched.timeseries) {
    st.setTimeseries(fetched.timeseries);
  }
  if (fetched.nextKey !== null) {
    st.setLoadedSeriesKey(fetched.nextKey);
  }
}

function useOverviewData(props: DashboardPageProps) {
  const { t } = useI18n();
  const { api, onAlertCountChange } = props;
  const st = useOverviewState(props);
  const stRef = useRef(st);
  useEffect(() => {
    stRef.current = st;
  }, [st]);

  const applyOverviewResults = useCallback(
    (
      results: [
        PromiseSettledResult<MetricsSummaryDTO>,
        PromiseSettledResult<{ items: AlertEventDTO[] }>,
        PromiseSettledResult<{ items: AuditLogDTO[] }>,
        PromiseSettledResult<GeneralSettingsDTO>
      ],
      silent = false,
      updateSelection = true
    ) => {
      const cur = stRef.current;
      if (!cur.mountedRef.current) {
        return;
      }
      const [sumRes, eventsRes, auditRes, generalRes] = results;
      if (sumRes.status === "fulfilled") {
        cur.setSummary(sumRes.value);
        onAlertCountChange?.(sumRes.value.active_alerts_count);
        if (updateSelection) {
          cur.setSelectedNodeId((prev) =>
            resolveNextMonitoringSelection(prev, sumRes.value.nodes)
          );
        }
        cur.setLastUpdatedAt(Date.now());
      } else if (!silent) {
        cur.setError(
          sumRes.reason instanceof Error ? sumRes.reason.message : t("dashboard.loadError")
        );
      }
      if (eventsRes.status === "fulfilled") {
        cur.setEvents(eventsRes.value.items);
      }
      if (auditRes.status === "fulfilled") {
        cur.setAudit(auditRes.value.items);
      }
      if (generalRes.status === "fulfilled") {
        cur.setGeneralSettings(generalRes.value);
      }
    },
    [onAlertCountChange, t]
  );

  const loadOverview = useCallback(
    async (options?: { silent?: boolean }) => {
      const cur = stRef.current;
      const silent = options?.silent ?? false;
      if (silent && cur.inFlightRef.current) {
        return;
      }
      const reqSeq = ++cur.refreshSeqRef.current;
      const reqSnap = { ...cur.latestRef.current };
      cur.inFlightRef.current = true;
      if (!silent) {
        cur.setLoading(true);
        cur.setError(null);
      }
      try {
        const results = await Promise.allSettled([
          api.getMetricsSummary(),
          api.listAlertEvents({ limit: 15 }),
          api.listAudit({ limit: 5 }),
          api.getGeneralSettings()
        ]);
        if (!cur.mountedRef.current || cur.refreshSeqRef.current !== reqSeq) {
          return;
        }
        const sumRes = results[0];
        const fetchedSeries =
          sumRes.status === "fulfilled"
            ? await fetchOverviewSeries(api, reqSnap, sumRes.value.nodes)
            : null;
        if (!cur.mountedRef.current || cur.refreshSeqRef.current !== reqSeq) {
          return;
        }
        const selectionStillMatches =
          cur.latestRef.current.selectedNodeId === reqSnap.selectedNodeId &&
          cur.latestRef.current.range === reqSnap.range;
        applyOverviewResults(results, silent, false);
        if (fetchedSeries && selectionStillMatches) {
          applyOverviewSeriesBatch(cur, reqSnap, fetchedSeries);
        }
      } finally {
        if (cur.refreshSeqRef.current === reqSeq) {
          cur.inFlightRef.current = false;
        }
        if (cur.mountedRef.current && !silent) {
          cur.setLoading(false);
        }
      }
    },
    [api, applyOverviewResults]
  );

  const seriesLoading = useOverviewEffects(props, st, loadOverview, applyOverviewResults);
  return { ...st, seriesLoading, loadOverview };
}

export function DashboardPage(props: DashboardPageProps) {
  const [notice, setNotice] = useState<string | null>(null);
  const data = useOverviewData(props);
  const nav = props.onNavigate;
  const nodes = data.summary?.nodes ?? [];

  return (
    <>
      <StatusBanners
        error={data.error}
        notice={notice}
        onDismissError={() => data.setError(null)}
        onDismissNotice={() => setNotice(null)}
      />

      {data.generalSettings?.sub_base_url_placeholder &&
      data.generalSettings.sub_base_url.trim() !== "" ? (
        <PlaceholderUrlBanner onOpenGeneralSettings={() => nav?.toSettingsGeneral?.()} />
      ) : null}

      <ExecutiveKpiGrid summary={data.summary} />

      <CompactNodesGrid
        nodes={nodes}
        loading={data.loading}
        liveEnabled={data.liveEnabled}
        lastUpdatedAt={data.lastUpdatedAt}
        onToggleLive={() => data.setLiveEnabled((prev) => !prev)}
        onRefresh={() => void data.loadOverview()}
      />

      <SummaryTrafficCard
        nodes={nodes}
        selectedNodeId={data.selectedNodeId}
        range={data.range}
        loading={data.loading || data.seriesLoading}
        timeseries={typeof data.selectedNodeId === "number" ? data.timeseries : null}
        clusterTimeseries={data.selectedNodeId === "all" ? data.clusterTimeseries : null}
        onSelectNode={data.setSelectedNodeId}
        onSelectRange={data.setRange}
      />

      <DashboardAlertsAndAudit
        events={data.events}
        audit={data.audit}
        onOpenMonitoring={() => nav?.toMonitoring?.()}
        onOpenAudit={() => nav?.toAudit?.()}
      />

      <QuickActionsRow
        onOpenUsers={() => nav?.toUsers?.()}
        onOpenNodes={() => nav?.toNodes?.()}
        onOpenUpstreams={() => nav?.toUpstreams?.()}
        onOpenIp={() => nav?.toIp?.()}
        onOpenSettings={() => nav?.toSettingsGeneral?.()}
      />
    </>
  );
}
