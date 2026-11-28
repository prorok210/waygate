import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  AlertEventDTO,
  AlertRuleDTO,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeSummaryMetric,
  TimeseriesRange
} from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { executeConfirmedDelete } from "../components/confirmHelpers";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import {
  buildAlertRulePayload,
  emptyRuleForm,
  fetchClusterTimeseries,
  refreshDashboardWithSeries,
  resolveNextMonitoringSelection,
  resolveRefreshedTimeseries,
  ruleToFormState,
  selectClusterTimeseriesNodeIds,
  type ClusterTimeseriesData,
  type MonitoringNodeSelection,
  type RuleFormState
} from "./dashboardHelpers";
import {
  AlertEventsCard,
  AlertRuleModal,
  AlertRulesCard,
  ClusterLoadOverviewCard,
  MonitoringChartsSection
} from "./MonitoringSections";

const LIVE_POLL_INTERVAL_MS = 15_000;

interface MonitoringPageProps {
  api: WaygateApiClient;
  initialSummary?: MetricsSummaryDTO | null;
  initialTimeseries?: MetricsTimeseriesDTO | null;
  initialClusterTimeseries?: ClusterTimeseriesData | null;
  initialRules?: AlertRuleDTO[];
  initialEvents?: AlertEventDTO[];
  initialRuleModalOpen?: boolean;
  onAlertCountChange?: (count: number) => void;
}

interface MonitoringLatestRef {
  selectedNodeId: MonitoringNodeSelection;
  range: TimeseriesRange;
  eventStateFilter: string;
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
    initialClusterTimeseries = null,
    initialRules = [],
    initialEvents = []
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
  const [rules, setRules] = useState<AlertRuleDTO[]>(initialRules);
  const [events, setEvents] = useState<AlertEventDTO[]>(initialEvents);
  const [eventStateFilter, setEventStateFilter] = useState<string>("all");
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
    eventStateFilter,
    nodes: summary?.nodes ?? []
  });

  useEffect(() => {
    latestRef.current = {
      selectedNodeId,
      range,
      eventStateFilter,
      nodes: summary?.nodes ?? []
    };
  }, [selectedNodeId, range, eventStateFilter, summary]);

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
    rules,
    setRules,
    events,
    setEvents,
    eventStateFilter,
    setEventStateFilter,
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
  const { t } = useI18n();
  const toast = useToast();
  const { api, onAlertCountChange } = props;
  const st = useMonitoringState(props);
  const stRef = useRef(st);
  useEffect(() => {
    stRef.current = st;
  }, [st]);

  const applySnapshot = useCallback(
    (sumRes: MetricsSummaryDTO, nextRules: AlertRuleDTO[], nextEvents: AlertEventDTO[]) => {
      const cur = stRef.current;
      if (!cur.mountedRef.current) {
        return;
      }
      cur.setSummary(sumRes);
      onAlertCountChange?.(sumRes.active_alerts_count);
      cur.setRules(nextRules);
      cur.setEvents(nextEvents);
      cur.setSelectedNodeId((prev) => resolveNextMonitoringSelection(prev, sumRes.nodes));
      cur.setLastUpdatedAt(Date.now());
    },
    [onAlertCountChange]
  );

  const loadMonitoring = useCallback(async () => {
    const cur = stRef.current;
    const reqFilter = cur.latestRef.current.eventStateFilter;
    cur.setLoading(true);
    toast.dismiss("monitoring-load");
    try {
      const [sumRes, rulesRes, eventsRes] = await Promise.all([
        api.getMetricsSummary(),
        api.listAlertRules(),
        api.listAlertEvents({
          state: reqFilter === "all" ? undefined : reqFilter,
          limit: 50
        })
      ]);
      if (!cur.mountedRef.current) {
        return;
      }
      cur.setSummary(sumRes);
      onAlertCountChange?.(sumRes.active_alerts_count);
      cur.setRules(rulesRes.items);
      if (cur.latestRef.current.eventStateFilter === reqFilter) {
        cur.setEvents(eventsRes.items);
      }
      cur.setSelectedNodeId((prev) => resolveNextMonitoringSelection(prev, sumRes.nodes));
      cur.setLastUpdatedAt(Date.now());
    } catch (err) {
      if (cur.mountedRef.current) {
        toast.error(err instanceof Error ? err.message : t("monitoring.loadError"), {
          id: "monitoring-load"
        });
      }
    } finally {
      if (cur.mountedRef.current) {
        cur.setLoading(false);
      }
    }
  }, [api, onAlertCountChange, t, toast]);

  return { ...st, applySnapshot, loadMonitoring };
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
  result: Awaited<ReturnType<typeof refreshDashboardWithSeries>>,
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
        const result = await refreshDashboardWithSeries(api, {
          eventStateFilter: reqSnap.eventStateFilter,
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
        st.setRules(result.rules);
        if (liveSnap.eventStateFilter === reqSnap.eventStateFilter) {
          st.setEvents(result.events);
        }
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
    eventStateFilter,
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
        const [sumRes, rulesRes, eventsRes] = await Promise.all([
          api.getMetricsSummary(),
          api.listAlertRules(),
          api.listAlertEvents({
            state: eventStateFilter === "all" ? undefined : eventStateFilter,
            limit: 50
          })
        ]);
        if (!cancelled) {
          toast.dismiss("monitoring-load");
          applySnapshot(sumRes, rulesRes.items, eventsRes.items);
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
  }, [api, applySnapshot, eventStateFilter, initialSummary, t, toast]);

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

function useAlertRuleActions(
  api: WaygateApiClient,
  loadMonitoring: () => Promise<void>,
  initialRuleModalOpen: boolean
) {
  const { t } = useI18n();
  const toast = useToast();
  const [ruleModalOpen, setRuleModalOpen] = useState(initialRuleModalOpen);
  const [ruleForm, setRuleForm] = useState<RuleFormState>(emptyRuleForm());
  const [ruleModalError, setRuleModalError] = useState<string | null>(null);
  const [savingRule, setSavingRule] = useState(false);
  const [deletingRule, setDeletingRule] = useState(false);

  async function handleSaveRule(event: FormEvent) {
    event.preventDefault();
    setSavingRule(true);
    setRuleModalError(null);
    const payload = buildAlertRulePayload(ruleForm);
    try {
      if (ruleForm.id === null) {
        await api.createAlertRule(payload);
        toast.success(t("monitoring.ruleCreated", { name: payload.name }));
      } else {
        await api.updateAlertRule(ruleForm.id, payload);
        toast.success(t("monitoring.ruleUpdated", { name: payload.name }));
      }
      setRuleModalOpen(false);
      await loadMonitoring();
    } catch (err) {
      setRuleModalError(err instanceof Error ? err.message : t("monitoring.ruleSaveError"));
    } finally {
      setSavingRule(false);
    }
  }

  async function handleQuickMute(rule: AlertRuleDTO, hours: number) {
    const mutedUntil =
      hours > 0 ? new Date(Date.now() + hours * 3600 * 1000).toISOString() : null;
    try {
      await api.updateAlertRule(rule.id, { muted_until: mutedUntil });
      toast.success(
        hours > 0
          ? t("monitoring.ruleMutedNotice", { name: rule.name, hours })
          : t("monitoring.ruleUnmutedNotice", { name: rule.name })
      );
      await loadMonitoring();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("monitoring.ruleMuteError"));
    }
  }

  async function handleToggleRuleEnabled(rule: AlertRuleDTO) {
    try {
      await api.updateAlertRule(rule.id, { enabled: !rule.enabled });
      await loadMonitoring();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("monitoring.ruleToggleError"));
    }
  }

  async function handleDeleteRule(rule: AlertRuleDTO) {
    setDeletingRule(true);
    try {
      await api.deleteAlertRule(rule.id);
      toast.success(t("monitoring.ruleDeleted", { name: rule.name }));
      await loadMonitoring();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("monitoring.ruleDeleteError"));
    } finally {
      setDeletingRule(false);
    }
  }

  return {
    ruleModalOpen,
    setRuleModalOpen,
    ruleForm,
    setRuleForm,
    ruleModalError,
    setRuleModalError,
    savingRule,
    deletingRule,
    handleSaveRule,
    handleQuickMute,
    handleToggleRuleEnabled,
    handleDeleteRule
  };
}

export function MonitoringPage(props: MonitoringPageProps) {
  const { t } = useI18n();
  const { api, initialSummary = null, initialRuleModalOpen = false } = props;
  const [pendingDeleteRule, setPendingDeleteRule] = useState<AlertRuleDTO | null>(null);
  const state = useMonitoringData(props);
  const handleRefresh = useMonitoringRefresh(api, state, props.onAlertCountChange);
  useMonitoringEffects(api, initialSummary, state, handleRefresh);
  const ruleActions = useAlertRuleActions(api, state.loadMonitoring, initialRuleModalOpen);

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

      <section className="wg-grid-2" aria-label={t("monitoring.alertEventsTitle")}>
        <AlertEventsCard
          events={state.events}
          eventStateFilter={state.eventStateFilter}
          onFilterChange={state.setEventStateFilter}
        />
        <AlertRulesCard
          rules={state.rules}
          onCreate={() => {
            ruleActions.setRuleForm(emptyRuleForm());
            ruleActions.setRuleModalError(null);
            ruleActions.setRuleModalOpen(true);
          }}
          onEdit={(rule) => {
            ruleActions.setRuleForm(ruleToFormState(rule));
            ruleActions.setRuleModalError(null);
            ruleActions.setRuleModalOpen(true);
          }}
          onQuickMute={(rule, hours) => void ruleActions.handleQuickMute(rule, hours)}
          onToggleEnabled={(rule) => void ruleActions.handleToggleRuleEnabled(rule)}
          onDelete={setPendingDeleteRule}
        />
      </section>

      <AlertRuleModal
        open={ruleActions.ruleModalOpen}
        ruleForm={ruleActions.ruleForm}
        saving={ruleActions.savingRule}
        modalError={ruleActions.ruleModalError}
        onChange={ruleActions.setRuleForm}
        onClose={() => {
          ruleActions.setRuleModalError(null);
          ruleActions.setRuleModalOpen(false);
        }}
        onSubmit={(event) => void ruleActions.handleSaveRule(event)}
      />

      <ConfirmModal
        open={pendingDeleteRule !== null}
        title={t("monitoring.deleteRuleConfirmTitle")}
        message={
          pendingDeleteRule
            ? t("monitoring.deleteRuleConfirmMessage", { name: pendingDeleteRule.name })
            : ""
        }
        busy={ruleActions.deletingRule}
        onClose={() => setPendingDeleteRule(null)}
        onConfirm={() =>
          void executeConfirmedDelete(
            pendingDeleteRule,
            () => setPendingDeleteRule(null),
            ruleActions.handleDeleteRule
          )
        }
      />
    </>
  );
}
