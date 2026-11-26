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
import {
  buildAlertRulePayload,
  emptyRuleForm,
  refreshDashboardWithSeries,
  resolveRefreshedTimeseries,
  ruleToFormState,
  type RuleFormState
} from "./dashboardHelpers";
import {
  AlertEventsCard,
  AlertRuleModal,
  AlertRulesCard,
  ClusterKpiGrid,
  MetricsChartsSection,
  NodeStatusGrid
} from "./DashboardSections";

interface DashboardPageProps {
  api: WaygateApiClient;
  initialSummary?: MetricsSummaryDTO | null;
  initialTimeseries?: MetricsTimeseriesDTO | null;
  initialRules?: AlertRuleDTO[];
  initialEvents?: AlertEventDTO[];
  initialRuleModalOpen?: boolean;
  onAlertCountChange?: (count: number) => void;
}

function useDashboardData(props: DashboardPageProps) {
  const {
    api,
    initialSummary = null,
    initialTimeseries = null,
    initialRules = [],
    initialEvents = [],
    onAlertCountChange
  } = props;

  const [summary, setSummary] = useState<MetricsSummaryDTO | null>(initialSummary);
  const [selectedNodeId, setSelectedNodeId] = useState<number | null>(
    initialTimeseries?.node_id ?? initialSummary?.nodes[0]?.node_id ?? null
  );
  const [range, setRange] = useState<TimeseriesRange>(initialTimeseries?.range ?? "1h");
  const [timeseries, setTimeseries] = useState<MetricsTimeseriesDTO | null>(initialTimeseries);
  const [rules, setRules] = useState<AlertRuleDTO[]>(initialRules);
  const [events, setEvents] = useState<AlertEventDTO[]>(initialEvents);
  const [eventStateFilter, setEventStateFilter] = useState<string>("all");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const skipSeriesEffectKeyRef = useRef<string | null>(
    initialTimeseries ? `${initialTimeseries.node_id}:${initialTimeseries.range}` : null
  );

  const applySnapshot = useCallback(
    (sumRes: MetricsSummaryDTO, nextRules: AlertRuleDTO[], nextEvents: AlertEventDTO[]) => {
      setSummary(sumRes);
      onAlertCountChange?.(sumRes.active_alerts_count);
      setRules(nextRules);
      setEvents(nextEvents);
      setSelectedNodeId((prev) =>
        prev !== null && sumRes.nodes.some((n) => n.node_id === prev)
          ? prev
          : (sumRes.nodes[0]?.node_id ?? null)
      );
    },
    [onAlertCountChange]
  );

  const loadDashboard = useCallback(async () => {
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
      setError(err instanceof Error ? err.message : "Не удалось загрузить мониторинг");
    } finally {
      setLoading(false);
    }
  }, [api, applySnapshot, eventStateFilter]);

  const handleRefresh = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const result = await refreshDashboardWithSeries(api, {
        eventStateFilter,
        selectedNodeId,
        range
      });
      setSummary(result.summary);
      onAlertCountChange?.(result.summary.active_alerts_count);
      setRules(result.rules);
      setEvents(result.events);
      if (result.nextNodeId !== selectedNodeId) {
        skipSeriesEffectKeyRef.current =
          result.nextNodeId !== null ? `${result.nextNodeId}:${range}` : null;
      }
      setSelectedNodeId(result.nextNodeId);
      setTimeseries((prev) => resolveRefreshedTimeseries(prev, selectedNodeId, result));
      if (result.timeseriesError) {
        setError(result.timeseriesError);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось загрузить мониторинг");
    } finally {
      setLoading(false);
    }
  }, [api, eventStateFilter, onAlertCountChange, range, selectedNodeId]);

  return {
    summary,
    selectedNodeId,
    setSelectedNodeId,
    range,
    setRange,
    timeseries,
    setTimeseries,
    rules,
    events,
    eventStateFilter,
    setEventStateFilter,
    loading,
    error,
    setError,
    skipSeriesEffectKeyRef,
    applySnapshot,
    loadDashboard,
    handleRefresh
  };
}

function useDashboardEffects(
  api: WaygateApiClient,
  initialSummary: MetricsSummaryDTO | null | undefined,
  state: ReturnType<typeof useDashboardData>
) {
  const {
    applySnapshot,
    eventStateFilter,
    range,
    selectedNodeId,
    setError,
    setTimeseries,
    skipSeriesEffectKeyRef
  } = state;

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
          setError(err instanceof Error ? err.message : "Не удалось загрузить мониторинг");
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, applySnapshot, eventStateFilter, initialSummary, setError]);

  useEffect(() => {
    if (selectedNodeId === null) {
      return;
    }
    const key = `${selectedNodeId}:${range}`;
    if (skipSeriesEffectKeyRef.current === key) {
      skipSeriesEffectKeyRef.current = null;
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const tsRes = await api.getMetricsTimeseries(selectedNodeId, range);
        if (!cancelled) {
          setError(null);
          setTimeseries(tsRes);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : "Не удалось загрузить временные ряды");
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, range, selectedNodeId, setError, setTimeseries, skipSeriesEffectKeyRef]);
}

function useAlertRuleActions(
  api: WaygateApiClient,
  loadDashboard: () => Promise<void>,
  setError: (msg: string | null) => void,
  setNotice: (msg: string | null) => void,
  initialRuleModalOpen: boolean
) {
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
        setNotice(`Правило «${payload.name}» создано.`);
      } else {
        await api.updateAlertRule(ruleForm.id, payload);
        setNotice(`Правило «${payload.name}» обновлено.`);
      }
      setRuleModalOpen(false);
      await loadDashboard();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка сохранения правила алерта");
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
          ? `Правило «${rule.name}» приглушено на ${hours} ч.`
          : `Приглушение «${rule.name}» снято.`
      );
      await loadDashboard();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось обновить mute");
    }
  }

  async function handleToggleRuleEnabled(rule: AlertRuleDTO) {
    setError(null);
    try {
      await api.updateAlertRule(rule.id, { enabled: !rule.enabled });
      await loadDashboard();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось переключить правило");
    }
  }

  async function handleDeleteRule(rule: AlertRuleDTO) {
    setError(null);
    try {
      await api.deleteAlertRule(rule.id);
      setNotice(`Правило «${rule.name}» удалено.`);
      await loadDashboard();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось удалить правило");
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

export function DashboardPage(props: DashboardPageProps) {
  const { api, initialSummary = null, initialRuleModalOpen = false } = props;
  const [notice, setNotice] = useState<string | null>(null);
  const state = useDashboardData(props);
  useDashboardEffects(api, initialSummary, state);
  const ruleActions = useAlertRuleActions(
    api,
    state.loadDashboard,
    state.setError,
    setNotice,
    initialRuleModalOpen
  );

  const nodes = state.summary?.nodes ?? [];
  const effectiveTimeseries = state.selectedNodeId === null ? null : state.timeseries;

  return (
    <>
      <StatusBanners
        error={state.error}
        notice={notice}
        onDismissError={() => state.setError(null)}
        onDismissNotice={() => setNotice(null)}
      />
      <ClusterKpiGrid summary={state.summary} rulesCount={state.rules.length} />
      <NodeStatusGrid
        nodes={nodes}
        loading={state.loading}
        onRefresh={() => void state.handleRefresh()}
      />
      <MetricsChartsSection
        nodes={nodes}
        selectedNodeId={state.selectedNodeId}
        range={state.range}
        timeseries={effectiveTimeseries}
        onSelectNode={state.setSelectedNodeId}
        onSelectRange={state.setRange}
      />
      <section className="wg-grid-2" aria-label="Алерты и правила">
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
