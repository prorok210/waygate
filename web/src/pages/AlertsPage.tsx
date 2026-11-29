import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import "../styles-ops.css";
import { ApiError, type WaygateApiClient } from "../api/client";
import type {
  AlertEventDTO,
  AlertEventSource,
  AlertEventState,
  AlertMuteDTO,
  AlertRuleDTO,
  SecurityWebhookStatusDTO
} from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { executeConfirmedDelete } from "../components/confirmHelpers";
import { useToast } from "../components/toastContext";
import { useEventStreamContext } from "../hooks/eventStreamContext";
import { useStreamFallbackSync } from "../hooks/useStreamFallbackSync";
import { useI18n } from "../i18n";
import { copyTextToClipboard } from "../utils/format";
import {
  ActiveIncidentsCard,
  ActiveMutesCard,
  AlertHistoryCard,
  AlertMuteModal,
  AlertRuleModal,
  AlertRulesCard,
  SecurityWebhookStatusCard
} from "./AlertsSections";
import {
  buildAlertRulePayload,
  buildCreateAlertMutePayload,
  emptyMuteForm,
  emptyRuleForm,
  mergeAlertTransitionIntoActiveEvents,
  mergeAlertTransitionIntoHistoryEvents,
  ruleToFormState,
  type MuteFormState,
  type RuleFormState
} from "./alertsHelpers";

function normalizeEventStateFilter(value: string): AlertEventState | undefined {
  return value === "firing" || value === "resolved" ? value : undefined;
}

function normalizeEventSourceFilter(value: string): AlertEventSource | undefined {
  return value === "rule" || value === "webhook" ? value : undefined;
}

async function deleteMuteIgnoreNotFound(api: WaygateApiClient, muteId: number): Promise<void> {
  try {
    await api.deleteAlertMute(muteId);
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) {
      return;
    }
    throw err;
  }
}

function fetchAlertsBundle(api: WaygateApiClient, stateFilter: string, sourceFilter: string) {
  return Promise.all([
    api.listAlertRules(),
    api.listAlertEvents({ state: "firing", source: "rule", limit: 100 }),
    api.listAlertEvents({
      state: normalizeEventStateFilter(stateFilter),
      source: normalizeEventSourceFilter(sourceFilter),
      limit: 100
    }),
    api.listAlertMutes(),
    api.getSecurityWebhookStatus(),
    api.getMetricsSummary()
  ]);
}

function resolveAlertsLoadFilters(
  cur: ReturnType<typeof useAlertsState>,
  options?: { stateFilter?: string; sourceFilter?: string }
): [string, string] {
  return [
    options?.stateFilter ?? cur.stateFilterRef.current,
    options?.sourceFilter ?? cur.sourceFilterRef.current
  ];
}

interface AlertsPageProps {
  api: WaygateApiClient;
  initialRules?: AlertRuleDTO[];
  initialActiveEvents?: AlertEventDTO[];
  initialHistoryEvents?: AlertEventDTO[];
  initialMutes?: AlertMuteDTO[];
  initialWebhookStatus?: SecurityWebhookStatusDTO | null;
  initialRuleModalOpen?: boolean;
  initialMuteModalOpen?: boolean;
  onAlertCountChange?: (count: number) => void;
}

function useAlertsState(props: AlertsPageProps) {
  const [rules, setRules] = useState<AlertRuleDTO[]>(props.initialRules ?? []);
  const [activeEvents, setActiveEvents] = useState<AlertEventDTO[]>(
    props.initialActiveEvents ?? []
  );
  const [historyEvents, setHistoryEvents] = useState<AlertEventDTO[]>(
    props.initialHistoryEvents ?? []
  );
  const [mutes, setMutes] = useState<AlertMuteDTO[]>(props.initialMutes ?? []);
  const [webhookStatus, setWebhookStatus] = useState<SecurityWebhookStatusDTO | null>(
    props.initialWebhookStatus ?? null
  );
  const [stateFilter, setStateFilterState] = useState("all");
  const [sourceFilter, setSourceFilterState] = useState("all");
  const stateFilterRef = useRef("all");
  const sourceFilterRef = useRef("all");
  const setStateFilter = useCallback((next: string) => {
    stateFilterRef.current = next;
    setStateFilterState(next);
  }, []);
  const setSourceFilter = useCallback((next: string) => {
    sourceFilterRef.current = next;
    setSourceFilterState(next);
  }, []);
  const [loading, setLoading] = useState(false);
  const mountedRef = useRef(true);
  const inFlightRef = useRef(false);
  const seqRef = useRef(0);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  return {
    rules,
    setRules,
    activeEvents,
    setActiveEvents,
    historyEvents,
    setHistoryEvents,
    mutes,
    setMutes,
    webhookStatus,
    setWebhookStatus,
    stateFilter,
    setStateFilter,
    sourceFilter,
    setSourceFilter,
    stateFilterRef,
    sourceFilterRef,
    loading,
    setLoading,
    mountedRef,
    inFlightRef,
    seqRef
  };
}

function useAlertsStreamSync(
  api: WaygateApiClient,
  hasInitialSnapshot: boolean,
  stRef: { current: ReturnType<typeof useAlertsState> },
  loadAlerts: (options?: { silent?: boolean }) => Promise<void>,
  onAlertCountChange?: (count: number) => void
) {
  const eventStream = useEventStreamContext();

  useEffect(() => {
    if (hasInitialSnapshot) {
      return;
    }
    return eventStream.subscribe({
      onMetricTick: (tick) => {
        onAlertCountChange?.(tick.active_alerts_count);
      },
      onAlertTransition: (alertEvent) => {
        const cur = stRef.current;
        if (!cur.mountedRef.current) {
          return;
        }
        onAlertCountChange?.(alertEvent.active_alerts_count);
        cur.setActiveEvents((prev) =>
          mergeAlertTransitionIntoActiveEvents(prev, alertEvent.event, 100)
        );
        cur.setHistoryEvents((prev) =>
          mergeAlertTransitionIntoHistoryEvents(
            prev,
            alertEvent.event,
            cur.stateFilterRef.current,
            cur.sourceFilterRef.current,
            100
          )
        );
        if (alertEvent.event.source === "rule" && alertEvent.event.state === "resolved") {
          void api
            .listAlertMutes()
            .then((res) => {
              if (cur.mountedRef.current) {
                cur.setMutes(res.items);
              }
            })
            .catch(() => undefined);
        } else if (alertEvent.event.source === "webhook") {
          void api
            .getSecurityWebhookStatus()
            .then((res) => {
              if (cur.mountedRef.current) {
                cur.setWebhookStatus(res);
              }
            })
            .catch(() => undefined);
        }
      }
    });
  }, [api, eventStream, hasInitialSnapshot, onAlertCountChange, stRef]);

  useStreamFallbackSync({
    active: !hasInitialSnapshot,
    status: eventStream.status,
    liveEnabled: eventStream.liveEnabled,
    onSync: () => void loadAlerts({ silent: true })
  });
}

function useAlertsData(props: AlertsPageProps) {
  const { t } = useI18n();
  const toast = useToast();
  const { api, onAlertCountChange } = props;
  const st = useAlertsState(props);
  const stRef = useRef(st);
  useEffect(() => {
    stRef.current = st;
  }, [st]);

  const loadAlerts = useCallback(
    async (options?: { silent?: boolean; stateFilter?: string; sourceFilter?: string }) => {
      const cur = stRef.current;
      const silent = options?.silent ?? false;
      if (silent && cur.inFlightRef.current) {
        return;
      }
      const seq = ++cur.seqRef.current;
      cur.inFlightRef.current = true;
      if (!silent) {
        cur.setLoading(true);
        toast.dismiss("alerts-load");
      }
      const [nextStateFilter, nextSourceFilter] = resolveAlertsLoadFilters(cur, options);
      try {
        const [rulesRes, activeRes, historyRes, mutesRes, webhookRes, summaryRes] =
          await fetchAlertsBundle(api, nextStateFilter, nextSourceFilter);
        if (!cur.mountedRef.current || cur.seqRef.current !== seq) {
          return;
        }
        cur.setRules(rulesRes.items);
        cur.setActiveEvents(activeRes.items);
        cur.setHistoryEvents(historyRes.items);
        cur.setMutes(mutesRes.items);
        cur.setWebhookStatus(webhookRes);
        onAlertCountChange?.(summaryRes.active_alerts_count);
      } catch (err) {
        if (cur.mountedRef.current && cur.seqRef.current === seq && !silent) {
          toast.error(err instanceof Error ? err.message : t("alerts.loadError"), {
            id: "alerts-load"
          });
        }
      } finally {
        if (cur.seqRef.current === seq) {
          cur.inFlightRef.current = false;
        }
        if (cur.mountedRef.current && !silent) {
          cur.setLoading(false);
        }
      }
    },
    [api, onAlertCountChange, t, toast]
  );

  const hasInitialSnapshot =
    props.initialRules !== undefined ||
    props.initialActiveEvents !== undefined ||
    props.initialHistoryEvents !== undefined ||
    props.initialMutes !== undefined ||
    props.initialWebhookStatus !== undefined;

  useEffect(() => {
    if (hasInitialSnapshot) {
      return;
    }
    void loadAlerts();
  }, [hasInitialSnapshot, loadAlerts]);

  useAlertsStreamSync(api, hasInitialSnapshot, stRef, loadAlerts, onAlertCountChange);

  const handleStateFilterChange = useCallback(
    (nextState: string) => {
      st.setStateFilter(nextState);
      if (!hasInitialSnapshot) {
        void loadAlerts({ stateFilter: nextState, sourceFilter: st.sourceFilterRef.current });
      }
    },
    [hasInitialSnapshot, loadAlerts, st]
  );

  const handleSourceFilterChange = useCallback(
    (nextSource: string) => {
      st.setSourceFilter(nextSource);
      if (!hasInitialSnapshot) {
        void loadAlerts({ stateFilter: st.stateFilterRef.current, sourceFilter: nextSource });
      }
    },
    [hasInitialSnapshot, loadAlerts, st]
  );

  return {
    ...st,
    hasInitialSnapshot,
    loadAlerts,
    handleStateFilterChange,
    handleSourceFilterChange
  };
}

type LoadAlertsFn = (options?: {
  silent?: boolean;
  stateFilter?: string;
  sourceFilter?: string;
}) => Promise<void>;

function useAlertRuleActions(
  api: WaygateApiClient,
  loadAlerts: LoadAlertsFn,
  initialRuleModalOpen: boolean
) {
  const { t } = useI18n();
  const toast = useToast();
  const [ruleModalOpen, setRuleModalOpen] = useState(initialRuleModalOpen);
  const [ruleForm, setRuleForm] = useState<RuleFormState>(emptyRuleForm());
  const [ruleModalError, setRuleModalError] = useState<string | null>(null);
  const [savingRule, setSavingRule] = useState(false);
  const [deletingRule, setDeletingRule] = useState(false);
  const [togglingRuleIds, setTogglingRuleIds] = useState<Set<number>>(() => new Set());

  async function handleSaveRule(event: FormEvent) {
    event.preventDefault();
    const payload = buildAlertRulePayload(ruleForm);
    if (!payload) {
      setRuleModalError(t("alerts.ruleValidationError"));
      return;
    }
    setSavingRule(true);
    setRuleModalError(null);
    try {
      if (ruleForm.id === null) {
        await api.createAlertRule(payload);
        toast.success(t("alerts.ruleCreated", { name: payload.name }));
      } else {
        await api.updateAlertRule(ruleForm.id, payload);
        toast.success(t("alerts.ruleUpdated", { name: payload.name }));
      }
      setRuleModalOpen(false);
      await loadAlerts();
    } catch (err) {
      setRuleModalError(err instanceof Error ? err.message : t("alerts.ruleSaveError"));
    } finally {
      setSavingRule(false);
    }
  }

  async function handleToggleRuleEnabled(rule: AlertRuleDTO) {
    const nextEnabled = !rule.enabled;
    setTogglingRuleIds((prev) => {
      const next = new Set(prev);
      next.add(rule.id);
      return next;
    });
    try {
      await api.updateAlertRule(rule.id, { enabled: nextEnabled });
      toast.success(
        nextEnabled
          ? t("alerts.ruleEnabledNotice", { name: rule.name })
          : t("alerts.ruleDisabledNotice", { name: rule.name })
      );
      await loadAlerts();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("alerts.ruleToggleError"));
    } finally {
      setTogglingRuleIds((prev) => {
        const next = new Set(prev);
        next.delete(rule.id);
        return next;
      });
    }
  }

  async function handleDeleteRule(rule: AlertRuleDTO) {
    setDeletingRule(true);
    try {
      await api.deleteAlertRule(rule.id);
      toast.success(t("alerts.ruleDeleted", { name: rule.name }));
      await loadAlerts();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("alerts.ruleDeleteError"));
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
    togglingRuleIds,
    handleSaveRule,
    handleToggleRuleEnabled,
    handleDeleteRule
  };
}

function useAlertMuteActions(
  api: WaygateApiClient,
  rules: AlertRuleDTO[],
  loadAlerts: LoadAlertsFn,
  initialMuteModalOpen: boolean
) {
  const { t } = useI18n();
  const toast = useToast();
  const [muteModalOpen, setMuteModalOpen] = useState(initialMuteModalOpen);
  const [muteForm, setMuteForm] = useState<MuteFormState>(() => emptyMuteForm());
  const [muteModalError, setMuteModalError] = useState<string | null>(null);
  const [savingMute, setSavingMute] = useState(false);

  function openMuteModal(opts: {
    rule_id?: number | null;
    node_id?: number | null;
    targetLabel?: string;
  }) {
    setMuteForm(emptyMuteForm(opts));
    setMuteModalError(null);
    setMuteModalOpen(true);
  }

  async function handleCreateMute(event: FormEvent) {
    event.preventDefault();
    const payload = buildCreateAlertMutePayload(muteForm);
    if (!payload) {
      setMuteModalError(t("alerts.muteValidationError"));
      return;
    }
    setSavingMute(true);
    setMuteModalError(null);
    try {
      await api.createAlertMute(payload);
      toast.success(t("alerts.muteCreatedNotice"));
      setMuteModalOpen(false);
      await loadAlerts();
    } catch (err) {
      setMuteModalError(err instanceof Error ? err.message : t("alerts.muteCreateError"));
    } finally {
      setSavingMute(false);
    }
  }

  async function handleDeleteMute(mute: AlertMuteDTO) {
    try {
      await api.deleteAlertMute(mute.id);
      toast.success(t("alerts.muteDeletedNotice"));
      await loadAlerts();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("alerts.muteDeleteError"));
    }
  }

  async function handleUnmuteRule(rule: AlertRuleDTO, ruleMutes: AlertMuteDTO[]) {
    try {
      if (rule.muted_until !== null) {
        await api.updateAlertRule(rule.id, { muted_until: null });
        const nonRuleWide = ruleMutes.filter((m) => m.node_id !== null);
        if (nonRuleWide.length > 0) {
          await Promise.all(nonRuleWide.map((m) => deleteMuteIgnoreNotFound(api, m.id)));
        }
      } else {
        await Promise.all(ruleMutes.map((m) => deleteMuteIgnoreNotFound(api, m.id)));
      }
      toast.success(t("alerts.ruleUnmutedNotice", { name: rule.name }));
      await loadAlerts();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("alerts.ruleMuteError"));
    }
  }

  async function handleUnmuteEvent(ev: AlertEventDTO, matchingMutes: AlertMuteDTO[]) {
    try {
      const matchedRule =
        ev.rule_id !== null ? rules.find((r) => r.id === ev.rule_id) : undefined;
      if (ev.rule_id !== null && matchedRule && matchedRule.muted_until !== null) {
        await api.updateAlertRule(ev.rule_id, { muted_until: null });
        const remaining = matchingMutes.filter(
          (m) => !(m.rule_id === ev.rule_id && m.node_id === null)
        );
        if (remaining.length > 0) {
          await Promise.all(remaining.map((m) => deleteMuteIgnoreNotFound(api, m.id)));
        }
      } else {
        await Promise.all(matchingMutes.map((m) => deleteMuteIgnoreNotFound(api, m.id)));
        if (matchingMutes.length === 0 && ev.rule_id !== null) {
          await api.updateAlertRule(ev.rule_id, { muted_until: null });
        }
      }
      toast.success(t("alerts.muteDeletedNotice"));
      await loadAlerts();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("alerts.muteDeleteError"));
    }
  }

  return {
    muteModalOpen,
    setMuteModalOpen,
    muteForm,
    setMuteForm,
    muteModalError,
    setMuteModalError,
    savingMute,
    openMuteModal,
    handleCreateMute,
    handleDeleteMute,
    handleUnmuteRule,
    handleUnmuteEvent
  };
}

export function AlertsPage(props: AlertsPageProps) {
  const { t } = useI18n();
  const toast = useToast();
  const { api, initialRuleModalOpen = false, initialMuteModalOpen = false } = props;
  const [pendingDeleteRule, setPendingDeleteRule] = useState<AlertRuleDTO | null>(null);
  const state = useAlertsData(props);
  const ruleActions = useAlertRuleActions(api, state.loadAlerts, initialRuleModalOpen);
  const muteActions = useAlertMuteActions(
    api,
    state.rules,
    state.loadAlerts,
    initialMuteModalOpen
  );

  async function handleCopySnippet(snippet: string) {
    const ok = await copyTextToClipboard(snippet);
    if (ok) {
      toast.success(t("alerts.webhookSnippetCopied"));
    } else {
      toast.error(t("alerts.webhookCopyError"));
    }
  }

  return (
    <div className="wg-ops-stack">
      <ActiveIncidentsCard
        incidents={state.activeEvents}
        rules={state.rules}
        mutes={state.mutes}
        onMuteRule={(ev) =>
          muteActions.openMuteModal({
            rule_id: ev.rule_id,
            node_id: null,
            targetLabel: ev.rule_name
          })
        }
        onMuteNode={(ev) =>
          muteActions.openMuteModal({
            rule_id: null,
            node_id: ev.node_id,
            targetLabel: ev.node_name || (ev.node_id !== null ? `#${ev.node_id}` : "")
          })
        }
        onUnmuteEvent={(ev, matching) => void muteActions.handleUnmuteEvent(ev, matching)}
      />

      <div className="wg-ops-alerts-split">
        <AlertRulesCard
          rules={state.rules}
          mutes={state.mutes}
          togglingRuleIds={ruleActions.togglingRuleIds}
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
          onMute={(rule) =>
            muteActions.openMuteModal({
              rule_id: rule.id,
              node_id: null,
              targetLabel: rule.name
            })
          }
          onUnmute={(rule, ruleMutes) => void muteActions.handleUnmuteRule(rule, ruleMutes)}
          onToggleEnabled={(rule) => void ruleActions.handleToggleRuleEnabled(rule)}
          onDelete={setPendingDeleteRule}
        />

        <div className="wg-ops-alerts-rail">
          <ActiveMutesCard
            mutes={state.mutes}
            onUnmute={(mute) => void muteActions.handleDeleteMute(mute)}
          />

          <SecurityWebhookStatusCard
            status={state.webhookStatus}
            onCopySnippet={(snippet) => void handleCopySnippet(snippet)}
          />
        </div>
      </div>

      <AlertHistoryCard
        events={state.historyEvents}
        stateFilter={state.stateFilter}
        sourceFilter={state.sourceFilter}
        loading={state.loading}
        onStateFilterChange={state.handleStateFilterChange}
        onSourceFilterChange={state.handleSourceFilterChange}
        onRefresh={() => void state.loadAlerts()}
      />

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

      <AlertMuteModal
        open={muteActions.muteModalOpen}
        muteForm={muteActions.muteForm}
        saving={muteActions.savingMute}
        modalError={muteActions.muteModalError}
        onChange={muteActions.setMuteForm}
        onClose={() => {
          muteActions.setMuteModalError(null);
          muteActions.setMuteModalOpen(false);
        }}
        onSubmit={(event) => void muteActions.handleCreateMute(event)}
      />

      <ConfirmModal
        open={pendingDeleteRule !== null}
        title={t("alerts.deleteRuleConfirmTitle")}
        message={
          pendingDeleteRule
            ? t("alerts.deleteRuleConfirmMessage", { name: pendingDeleteRule.name })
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
    </div>
  );
}
