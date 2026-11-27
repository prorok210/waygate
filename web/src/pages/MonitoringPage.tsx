import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  AlertEventDTO,
  AlertRuleDTO,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  TimeseriesRange
} from "../api/types";
import { StatusBanners } from "../components/StatusBanners";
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

function useMonitoringData(props: MonitoringPageProps) {
  const { t } = useI18n();
  const {
    api,
    initialSummary = null,
    initialTimeseries = null,
    initialClusterTimeseries = null,
    initialRules = [],
    initialEvents = [],
    onAlertCountChange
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
  const [error, setError] = useState<string | null>(null);
  const initialClusterIdsKey = selectClusterTimeseriesNodeIds(
    initialSummary?.nodes ?? []
  ).join(",");
  const skipSeriesEffectKeyRef = useRef<string | null>(
    initialClusterTimeseries
      ? `all:${initialClusterTimeseries.range}:${initialClusterIdsKey}`
      : initialTimeseries
        ? `${initialTimeseries.node_id}:${initialTimeseries.range}`
        : null
  );

  const applySnapshot = useCallback(
    (sumRes: MetricsSummaryDTO, nextRules: AlertRuleDTO[], nextEvents: AlertEventDTO[]) => {
      setSummary(sumRes);
      onAlertCountChange?.(sumRes.active_alerts_count);
      setRules(nextRules);
      setEvents(nextEvents);
      setSelectedNodeId((prev) => resolveNextMonitoringSelection(prev, sumRes.nodes));
    },
    [onAlertCountChange]
  );

  const loadMonitoring = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [sumRes, rulesRes, eventsRes] = await Promise.all([
        api.getMetricsSummary(),
        api.listAlertRules(),
        api.listAlertEvents({
          state: eventStateFilter === "all" ? undefined : eventStateFilter,
          limit: 50
        })
      ]);
      applySnapshot(sumRes, rulesRes.items, eventsRes.items);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("monitoring.loadError"));
    } finally {
      setLoading(false);
    }
  }, [api, applySnapshot, eventStateFilter, t]);

  const handleRefresh = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const currentClusterKey = selectClusterTimeseriesNodeIds(summary?.nodes ?? []).join(",");
      const result = await refreshDashboardWithSeries(api, {
        eventStateFilter,
        selectedNodeId,
        range,
        formatPartialError: (failed, total) =>
          t("monitoring.partialTimeseriesError", { failed, total })
      });
      const nextClusterKey = selectClusterTimeseriesNodeIds(result.summary.nodes).join(",");
      const selectionChanged = result.nextNodeId !== selectedNodeId;
      const clusterChanged =
        result.nextNodeId === "all" && nextClusterKey !== currentClusterKey;
      if (selectionChanged || clusterChanged) {
        skipSeriesEffectKeyRef.current =
          result.nextNodeId === "all"
            ? `all:${range}:${nextClusterKey}`
            : result.nextNodeId !== null
              ? `${result.nextNodeId}:${range}`
              : null;
      } else {
        skipSeriesEffectKeyRef.current = null;
      }
      setSummary(result.summary);
      onAlertCountChange?.(result.summary.active_alerts_count);
      setRules(result.rules);
      setEvents(result.events);
      setSelectedNodeId(result.nextNodeId);
      setTimeseries((prev) => resolveRefreshedTimeseries(prev, selectedNodeId, result));
      if (result.nextNodeId === "all") {
        setClusterTimeseries(result.clusterTimeseries);
      }
      if (result.timeseriesError) {
        setError(result.timeseriesError);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : t("monitoring.loadError"));
    } finally {
      setLoading(false);
    }
  }, [api, eventStateFilter, onAlertCountChange, range, selectedNodeId, summary, t]);

  return {
    summary,
    selectedNodeId,
    setSelectedNodeId,
    range,
    setRange,
    timeseries,
    setTimeseries,
    clusterTimeseries,
    setClusterTimeseries,
    rules,
    events,
    eventStateFilter,
    setEventStateFilter,
    loading,
    error,
    setError,
    skipSeriesEffectKeyRef,
    applySnapshot,
    loadMonitoring,
    handleRefresh
  };
}

function useMonitoringEffects(
  api: WaygateApiClient,
  initialSummary: MetricsSummaryDTO | null | undefined,
  state: ReturnType<typeof useMonitoringData>
) {
  const { t } = useI18n();
  const {
    applySnapshot,
    eventStateFilter,
    range,
    selectedNodeId,
    setClusterTimeseries,
    setError,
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
          setError(null);
          applySnapshot(sumRes, rulesRes.items, eventsRes.items);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : t("monitoring.loadError"));
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, applySnapshot, eventStateFilter, initialSummary, setError, t]);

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
            setError(res.error);
          }
          return;
        }
        const tsRes = await api.getMetricsTimeseries(selectedNodeId, range);
        if (!cancelled) {
          setError(null);
          setTimeseries(tsRes);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : t("monitoring.timeseriesError"));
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
    setError,
    setTimeseries,
    skipSeriesEffectKeyRef,
    t
  ]);
}

function useAlertRuleActions(
  api: WaygateApiClient,
  loadMonitoring: () => Promise<void>,
  setError: (msg: string | null) => void,
  setNotice: (msg: string | null) => void,
  initialRuleModalOpen: boolean
) {
  const { t } = useI18n();
  const [ruleModalOpen, setRuleModalOpen] = useState(initialRuleModalOpen);
  const [ruleForm, setRuleForm] = useState<RuleFormState>(emptyRuleForm());
  const [savingRule, setSavingRule] = useState(false);

  async function handleSaveRule(event: FormEvent) {
    event.preventDefault();
    setSavingRule(true);
    setError(null);
    const payload = buildAlertRulePayload(ruleForm);
    try {
      if (ruleForm.id === null) {
        await api.createAlertRule(payload);
        setNotice(t("monitoring.ruleCreated", { name: payload.name }));
      } else {
        await api.updateAlertRule(ruleForm.id, payload);
        setNotice(t("monitoring.ruleUpdated", { name: payload.name }));
      }
      setRuleModalOpen(false);
      await loadMonitoring();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("monitoring.ruleSaveError"));
    } finally {
      setSavingRule(false);
    }
  }

  async function handleQuickMute(rule: AlertRuleDTO, hours: number) {
    setError(null);
    const mutedUntil =
      hours > 0 ? new Date(Date.now() + hours * 3600 * 1000).toISOString() : null;
    try {
      await api.updateAlertRule(rule.id, { muted_until: mutedUntil });
      setNotice(
        hours > 0
          ? t("monitoring.ruleMutedNotice", { name: rule.name, hours })
          : t("monitoring.ruleUnmutedNotice", { name: rule.name })
      );
      await loadMonitoring();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("monitoring.ruleMuteError"));
    }
  }

  async function handleToggleRuleEnabled(rule: AlertRuleDTO) {
    setError(null);
    try {
      await api.updateAlertRule(rule.id, { enabled: !rule.enabled });
      await loadMonitoring();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("monitoring.ruleToggleError"));
    }
  }

  async function handleDeleteRule(rule: AlertRuleDTO) {
    setError(null);
    try {
      await api.deleteAlertRule(rule.id);
      setNotice(t("monitoring.ruleDeleted", { name: rule.name }));
      await loadMonitoring();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("monitoring.ruleDeleteError"));
    }
  }

  return {
    ruleModalOpen,
    setRuleModalOpen,
    ruleForm,
    setRuleForm,
    savingRule,
    handleSaveRule,
    handleQuickMute,
    handleToggleRuleEnabled,
    handleDeleteRule
  };
}

export function MonitoringPage(props: MonitoringPageProps) {
  const { t } = useI18n();
  const { api, initialSummary = null, initialRuleModalOpen = false } = props;
  const [notice, setNotice] = useState<string | null>(null);
  const state = useMonitoringData(props);
  useMonitoringEffects(api, initialSummary, state);
  const ruleActions = useAlertRuleActions(
    api,
    state.loadMonitoring,
    state.setError,
    setNotice,
    initialRuleModalOpen
  );

  const nodes = state.summary?.nodes ?? [];
  const effectiveTimeseries =
    typeof state.selectedNodeId === "number" ? state.timeseries : null;
  const effectiveClusterTimeseries =
    state.selectedNodeId === "all" ? state.clusterTimeseries : null;

  return (
    <>
      <StatusBanners
        error={state.error}
        notice={notice}
        onDismissError={() => state.setError(null)}
        onDismissNotice={() => setNotice(null)}
      />

      <ClusterLoadOverviewCard
        nodes={nodes}
        selectedNodeId={state.selectedNodeId}
        loading={state.loading}
        onRefresh={() => void state.handleRefresh()}
        onSelectNode={state.setSelectedNodeId}
      />

      <MonitoringChartsSection
        nodes={nodes}
        selectedNodeId={state.selectedNodeId}
        range={state.range}
        timeseries={effectiveTimeseries}
        clusterTimeseries={effectiveClusterTimeseries}
        loading={state.loading}
        onRefresh={() => void state.handleRefresh()}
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
            ruleActions.setRuleModalOpen(true);
          }}
          onEdit={(rule) => {
            ruleActions.setRuleForm(ruleToFormState(rule));
            ruleActions.setRuleModalOpen(true);
          }}
          onQuickMute={(rule, hours) => void ruleActions.handleQuickMute(rule, hours)}
          onToggleEnabled={(rule) => void ruleActions.handleToggleRuleEnabled(rule)}
          onDelete={(rule) => void ruleActions.handleDeleteRule(rule)}
        />
      </section>

      <AlertRuleModal
        open={ruleActions.ruleModalOpen}
        ruleForm={ruleActions.ruleForm}
        saving={ruleActions.savingRule}
        onChange={ruleActions.setRuleForm}
        onClose={() => ruleActions.setRuleModalOpen(false)}
        onSubmit={(event) => void ruleActions.handleSaveRule(event)}
      />
    </>
  );
}
