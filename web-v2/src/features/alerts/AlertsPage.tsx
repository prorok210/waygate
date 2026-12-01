import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { KeyboardEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import { ApiError, apiClient } from '../../api/client';
import { alertsApi, nodesApi, queryKeys } from '../../api/queries';
import { useSSE } from '../../api/sse';
import type {
  AlertEventDTO,
  AlertEventSource,
  AlertEventState,
  AlertMuteDTO,
  AlertRuleDTO,
  SecurityWebhookStatusDTO,
} from '../../api/types';
import { ArrowUpRight, Lock, Plus, StatusMuted, StatusOk, StatusWarn } from '../../components/icons';
import {
  BentoDrillButton,
  Button,
  ConfirmDialog,
  DataTable,
  EmptyState,
  InsetMiniTile,
  ProportionalBar,
  Select,
  SlideOverInspector,
  StatusBadge,
  SubHeaderStrip,
  TwoLineEntityCell,
  useToast,
} from '../../components/ui';
import type { DataTableColumn, StatusVariant } from '../../components/ui';
import { useSyncedSearchParams } from '../../hooks/useSyncedSearchParams';
import type { SearchParamUpdates } from '../../hooks/useSyncedSearchParams';
import { cn } from '../../lib/cn';
import { MuteModal } from './MuteModal';
import { RuleBuilderModal } from './RuleBuilderModal';
import { WebhookStatusPanel } from './WebhookStatusPanel';
import { extractApiError, formatUtcTimestamp } from './alertMetadata';

type AlertsTab = 'events' | 'rules' | 'mutes' | 'webhook';

const VALID_TABS = new Set<AlertsTab>(['events', 'rules', 'mutes', 'webhook']);
const EVENT_LIMIT_OPTIONS = [50, 100, 250, 500] as const;

function parseAlertsTab(raw: string | null): AlertsTab {
  if (raw && VALID_TABS.has(raw as AlertsTab)) {
    return raw as AlertsTab;
  }
  return 'events';
}

function parseEventStateFilter(raw: string | null): 'all' | AlertEventState {
  if (raw === 'firing' || raw === 'resolved') return raw;
  return 'all';
}

function parseEventSourceFilter(raw: string | null): 'all' | AlertEventSource {
  if (raw === 'rule' || raw === 'webhook') return raw;
  return 'all';
}

function parseEventLimit(raw: string | null): 50 | 100 | 250 | 500 {
  const num = raw ? Number.parseInt(raw, 10) : 100;
  if (num === 50 || num === 100 || num === 250 || num === 500) return num;
  return 100;
}

function severityToBadgeVariant(
  severity: AlertEventDTO['severity'] | AlertRuleDTO['severity'],
): StatusVariant {
  switch (severity) {
    case 'critical':
      return 'critical';
    case 'warning':
      return 'warning';
    case 'info':
      return 'info';
  }
}

export function AlertsPage() {
  const [searchParams, updateParams] = useSyncedSearchParams();
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const sse = useSSE();

  const activeTab = parseAlertsTab(searchParams.get('tab'));
  const eventStateFilter = parseEventStateFilter(searchParams.get('state'));
  const eventSourceFilter = parseEventSourceFilter(searchParams.get('source'));
  const eventLimit = parseEventLimit(searchParams.get('limit'));
  const focusedEventParam = searchParams.get('event');
  const focusedEventId = focusedEventParam ? Number.parseInt(focusedEventParam, 10) : null;

  // Client-side sub-filters (backend /alerts/events ignores node_id / rule_id)
  const [clientNodeFilter, setClientNodeFilter] = useState<string>('');
  const [clientRuleFilter, setClientRuleFilter] = useState<string>('');

  // Modals & Drawers
  const [muteModalState, setMuteModalState] = useState<{
    open: boolean;
    ruleId: number | null;
    nodeId: number | null;
  }>({ open: false, ruleId: null, nodeId: null });
  const [ruleModalState, setRuleModalState] = useState<{
    open: boolean;
    rule: AlertRuleDTO | null;
  }>({ open: false, rule: null });
  const [inspectedEventOverride, setInspectedEventOverride] = useState<AlertEventDTO | null>(null);
  const [deleteRuleTarget, setDeleteRuleTarget] = useState<AlertRuleDTO | null>(null);
  const [conflict409Rule, setConflict409Rule] = useState<{ rule: AlertRuleDTO; message: string } | null>(
    null,
  );
  const [unmuteTarget, setUnmuteTarget] = useState<AlertMuteDTO | null>(null);

  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);

  useEffect(() => {
    const unsubscribe = sse.subscribe('alert_transition', () => {
      void queryClient.invalidateQueries({ queryKey: ['alerts', 'events'] });
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.rules() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.mutes() });
    });
    return unsubscribe;
  }, [sse, queryClient]);

  const eventsParams = useMemo(
    () => ({
      state: eventStateFilter === 'all' ? undefined : eventStateFilter,
      source: eventSourceFilter === 'all' ? undefined : eventSourceFilter,
      limit: eventLimit,
    }),
    [eventStateFilter, eventSourceFilter, eventLimit],
  );

  const eventsQuery = useQuery({
    queryKey: queryKeys.alerts.events(eventsParams),
    queryFn: () => alertsApi.listEvents(eventsParams),
  });

  const rulesQuery = useQuery({
    queryKey: queryKeys.alerts.rules(),
    queryFn: () => alertsApi.listRules(),
  });

  const mutesQuery = useQuery({
    queryKey: queryKeys.alerts.mutes(),
    queryFn: () => alertsApi.listMutes(),
  });

  const nodesQuery = useQuery({
    queryKey: queryKeys.nodes.list(),
    queryFn: () => nodesApi.list(),
  });

  const webhookQuery = useQuery({
    queryKey: queryKeys.alerts.webhookStatus(),
    queryFn: () => apiClient.get<SecurityWebhookStatusDTO>('/api/v1/alerts/webhook/security/status'),
    enabled: activeTab === 'webhook',
  });

  const allEvents = useMemo(() => eventsQuery.data?.items ?? [], [eventsQuery.data?.items]);
  const allRules = useMemo(() => rulesQuery.data?.items ?? [], [rulesQuery.data?.items]);
  const allMutes = useMemo(() => mutesQuery.data?.items ?? [], [mutesQuery.data?.items]);
  const allNodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data?.items]);

  const filteredEvents = useMemo(() => {
    return allEvents.filter((ev) => {
      if (clientNodeFilter && String(ev.node_id ?? '') !== clientNodeFilter) {
        return false;
      }
      if (clientRuleFilter && String(ev.rule_id ?? '') !== clientRuleFilter) {
        return false;
      }
      return true;
    });
  }, [allEvents, clientNodeFilter, clientRuleFilter]);

  const focusedEventFromUrl = useMemo(() => {
    if (!focusedEventId || !Number.isFinite(focusedEventId)) return null;
    return allEvents.find((ev) => ev.id === focusedEventId) ?? null;
  }, [allEvents, focusedEventId]);

  const inspectedEvent = inspectedEventOverride ?? focusedEventFromUrl;

  const firingCount = useMemo(() => allEvents.filter((ev) => ev.state === 'firing').length, [allEvents]);
  const criticalFiringCount = useMemo(
    () => allEvents.filter((ev) => ev.state === 'firing' && ev.severity === 'critical').length,
    [allEvents],
  );
  const builtinRulesCount = useMemo(() => allRules.filter((r) => r.is_builtin).length, [allRules]);
  const customRulesCount = allRules.length - builtinRulesCount;
  const firingPercent = allEvents.length > 0 ? Math.round((firingCount / allEvents.length) * 100) : 0;

  const updateSearchParam = useCallback(
    (updates: SearchParamUpdates) => {
      updateParams(updates, { replace: true });
    },
    [updateParams],
  );

  const toggleRuleMutation = useMutation({
    mutationFn: (rule: AlertRuleDTO) => alertsApi.patchRule(rule.id, { enabled: !rule.enabled }),
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.rules() });
      toast({
        severity: 'success',
        title: updated.enabled ? 'Alert rule enabled' : 'Alert rule disabled',
        description: updated.name,
      });
    },
    onError: (err) => {
      const parsed = extractApiError(err);
      toast({ severity: 'error', title: 'Failed to update rule', description: parsed.message });
    },
  });

  const clearRuleMuteMutation = useMutation({
    mutationFn: (rule: AlertRuleDTO) => alertsApi.patchRule(rule.id, { muted_until: null }),
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.rules() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.mutes() });
      toast({
        severity: 'success',
        title: 'Rule mute cleared',
        description: `${updated.name} can now fire alerts immediately.`,
      });
    },
    onError: (err) => {
      const parsed = extractApiError(err);
      toast({ severity: 'error', title: 'Failed to clear rule mute', description: parsed.message });
    },
  });

  const deleteRuleMutation = useMutation({
    mutationFn: (rule: AlertRuleDTO) => alertsApi.removeRule(rule.id),
    onSuccess: (_res, rule) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.rules() });
      setDeleteRuleTarget(null);
      toast({
        severity: 'success',
        title: 'Custom alert rule deleted',
        description: rule.name,
      });
    },
    onError: (err, rule) => {
      setDeleteRuleTarget(null);
      if (err instanceof ApiError && err.status === 409) {
        setConflict409Rule({ rule, message: err.error });
        return;
      }
      const parsed = extractApiError(err);
      toast({ severity: 'error', title: 'Failed to delete rule', description: parsed.message });
    },
  });

  const unmuteMutation = useMutation({
    mutationFn: (mute: AlertMuteDTO) => alertsApi.removeMute(mute.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.mutes() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.alerts.rules() });
      setUnmuteTarget(null);
      toast({
        severity: 'success',
        title: 'Alert mute removed',
      });
    },
    onError: (err) => {
      setUnmuteTarget(null);
      const parsed = extractApiError(err);
      toast({ severity: 'error', title: 'Failed to remove mute', description: parsed.message });
    },
  });

  const tabs: Array<{ id: AlertsTab; label: string; badge?: number }> = [
    { id: 'events', label: 'Events', badge: firingCount },
    { id: 'rules', label: 'Alert Rules' },
    { id: 'mutes', label: 'Active Mutes' },
    { id: 'webhook', label: 'Security Webhook' },
  ];

  const handleTabKeyDown = (idx: number, event: KeyboardEvent<HTMLButtonElement>) => {
    let targetIdx: number | null = null;
    if (event.key === 'ArrowRight') {
      targetIdx = (idx + 1) % tabs.length;
    } else if (event.key === 'ArrowLeft') {
      targetIdx = (idx - 1 + tabs.length) % tabs.length;
    } else if (event.key === 'Home') {
      targetIdx = 0;
    } else if (event.key === 'End') {
      targetIdx = tabs.length - 1;
    }
    if (targetIdx !== null) {
      event.preventDefault();
      const targetTab = tabs[targetIdx];
      if (targetTab) {
        updateSearchParam({ tab: targetTab.id });
        tabRefs.current[targetIdx]?.focus();
      }
    }
  };

  const eventColumns: DataTableColumn<AlertEventDTO>[] = [
    {
      key: 'fired_at',
      header: 'Fired At',
      renderCell: (ev) => (
        <div className="flex flex-col gap-0.5">
          <span className="type-mono-sm text-[#F8FAFC]">{formatUtcTimestamp(ev.fired_at)}</span>
          {ev.resolved_at ? (
            <span className="type-mono-sm text-[#34D399]">Resolved {formatUtcTimestamp(ev.resolved_at)}</span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'rule',
      header: 'Rule & Message',
      renderCell: (ev) => (
        <div
          onClick={(e) => {
            if ((e.target as HTMLElement).closest('a,button,input,select,textarea')) {
              e.stopPropagation();
            }
          }}
        >
          <TwoLineEntityCell
            title={ev.rule_name || (ev.source === 'webhook' ? 'Security Webhook Event' : `Event #${ev.id}`)}
            subtitle={ev.node_name ? `${ev.node_name} · ${ev.message}` : ev.message}
            to={ev.node_id ? `/nodes/${ev.node_id}` : undefined}
          />
        </div>
      ),
    },
    {
      key: 'severity',
      header: 'Severity',
      renderCell: (ev) => <StatusBadge variant={severityToBadgeVariant(ev.severity)} size="sm" />,
    },
    {
      key: 'state',
      header: 'State',
      renderCell: (ev) => (
        <StatusBadge
          variant={ev.state === 'firing' ? severityToBadgeVariant(ev.severity) : 'resolved'}
          label={ev.state === 'firing' ? 'Firing' : 'Resolved'}
          size="sm"
        />
      ),
    },
    {
      key: 'value',
      header: 'Value',
      align: 'right',
      renderCell: (ev) => <span className="type-mono-sm text-[#F8FAFC]">{ev.value}</span>,
    },
    {
      key: 'actions',
      header: 'Actions',
      align: 'right',
      renderCell: (ev) => (
        <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
          <Button
            variant="secondary"
            size="sm"
            onClick={(e) => {
              e.stopPropagation();
              setMuteModalState({
                open: true,
                ruleId: ev.rule_id,
                nodeId: ev.node_id,
              });
            }}
          >
            Mute
          </Button>
          {ev.node_id ? (
            <Link
              to={`/nodes/${ev.node_id}`}
              onClick={(e) => e.stopPropagation()}
              className="inline-flex h-8 items-center gap-1 rounded-full border border-white/12 bg-[#171721] px-3 text-[0.75rem] font-medium text-[#A0A4B8] hover:border-[#9D86FF] hover:text-[#F8FAFC]"
            >
              <span>Inspect Node</span>
              <ArrowUpRight size={12} />
            </Link>
          ) : null}
          <Button
            variant="ghost"
            size="sm"
            onClick={(e) => {
              e.stopPropagation();
              setInspectedEventOverride(ev);
              updateSearchParam({ event: String(ev.id) });
            }}
          >
            Details
          </Button>
        </div>
      ),
    },
  ];

  const ruleColumns: DataTableColumn<AlertRuleDTO>[] = [
    {
      key: 'name',
      header: 'Rule',
      renderCell: (rule) => (
        <div className="flex flex-wrap items-center gap-2">
          <span translate="no" className="type-table text-[#F8FAFC]">
            {rule.name}
          </span>
          {rule.is_builtin ? (
            <span className="inline-flex items-center gap-1 rounded-full border border-[#9D86FF]/35 bg-[#211C38] px-2 py-0.5 text-[0.6875rem] font-medium text-[#9D86FF]">
              <Lock size={11} />
              <span>Built-in</span>
            </span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'condition',
      header: 'Condition',
      renderCell: (rule) => (
        <span translate="no" className="type-mono-sm text-[#A5B4FC]">
          {rule.metric} {rule.operator} {rule.threshold}
        </span>
      ),
    },
    {
      key: 'duration_sec',
      header: 'For',
      align: 'right',
      renderCell: (rule) => <span className="type-mono-sm text-[#A0A4B8]">{rule.duration_sec}s</span>,
    },
    {
      key: 'severity',
      header: 'Severity',
      renderCell: (rule) => <StatusBadge variant={severityToBadgeVariant(rule.severity)} size="sm" />,
    },
    {
      key: 'status',
      header: 'Status',
      renderCell: (rule) => (
        <div className="flex flex-wrap items-center gap-1.5">
          <StatusBadge
            variant={rule.enabled ? 'active' : 'disabled'}
            label={rule.enabled ? 'Enabled' : 'Disabled'}
            size="sm"
          />
          {rule.muted_until ? (
            <StatusBadge
              variant="muted"
              label={`Muted · ${formatUtcTimestamp(rule.muted_until)}`}
              size="sm"
            />
          ) : null}
        </div>
      ),
    },
    {
      key: 'actions',
      header: 'Actions',
      align: 'right',
      renderCell: (rule) => (
        <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
          <Button variant="secondary" size="sm" onClick={() => setRuleModalState({ open: true, rule })}>
            Edit
          </Button>
          <Button
            variant="ghost"
            size="sm"
            loading={toggleRuleMutation.isPending && toggleRuleMutation.variables?.id === rule.id}
            onClick={() => toggleRuleMutation.mutate(rule)}
          >
            {rule.enabled ? 'Disable' : 'Enable'}
          </Button>
          {rule.muted_until ? (
            <Button
              variant="secondary"
              size="sm"
              loading={clearRuleMuteMutation.isPending && clearRuleMuteMutation.variables?.id === rule.id}
              onClick={() => clearRuleMuteMutation.mutate(rule)}
            >
              Clear Mute
            </Button>
          ) : null}
          <Button
            variant="danger-outline"
            size="sm"
            disabled={rule.is_builtin}
            title={
              rule.is_builtin
                ? 'Built-in alert rules cannot be deleted; disable them instead'
                : 'Delete custom alert rule'
            }
            onClick={() => setDeleteRuleTarget(rule)}
          >
            Delete
          </Button>
        </div>
      ),
    },
  ];

  const muteColumns: DataTableColumn<AlertMuteDTO>[] = [
    {
      key: 'target',
      header: 'Target Scope',
      renderCell: (mute) => (
        <TwoLineEntityCell
          title={mute.rule_name || 'All rules (node-wide)'}
          subtitle={mute.node_name || 'All nodes (rule-wide)'}
          to={mute.node_id ? `/nodes/${mute.node_id}` : undefined}
        />
      ),
    },
    {
      key: 'mode',
      header: 'Mode',
      renderCell: (mute) => (
        <StatusBadge
          variant={mute.mode === 'until_resolved' ? 'info' : 'muted'}
          label={mute.mode === 'until_resolved' ? 'Until Resolved' : 'Timed Duration'}
          size="sm"
        />
      ),
    },
    {
      key: 'muted_until',
      header: 'Muted Until',
      renderCell: (mute) => (
        <span className="type-mono-sm text-[#F8FAFC]">
          {mute.mode === 'until_resolved' ? 'Until resolved' : formatUtcTimestamp(mute.muted_until)}
        </span>
      ),
    },
    {
      key: 'reason',
      header: 'Reason',
      renderCell: (mute) => (
        <span className="type-body text-[#A0A4B8]">{mute.reason || 'No reason provided'}</span>
      ),
    },
    {
      key: 'created_by',
      header: 'Created By',
      renderCell: (mute) => (
        <div className="flex flex-col gap-0.5">
          <span translate="no" className="type-mono-sm text-[#F8FAFC]">
            {mute.created_by}
          </span>
          <span className="type-mono-sm text-[#8B8FA3]">{formatUtcTimestamp(mute.created_at)}</span>
        </div>
      ),
    },
    {
      key: 'actions',
      header: 'Actions',
      align: 'right',
      renderCell: (mute) => (
        <Button variant="danger-outline" size="sm" onClick={() => setUnmuteTarget(mute)}>
          Unmute Now
        </Button>
      ),
    },
  ];

  const isEventsFiltered =
    eventStateFilter !== 'all' ||
    eventSourceFilter !== 'all' ||
    clientNodeFilter !== '' ||
    clientRuleFilter !== '';

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[{ label: 'Operations' }, { label: 'Alerts & Incident Triage' }]}
        title="Alerts & Incident Triage"
        freshness={`Live SSE ${sse.state} · ${firingCount} firing in window · ${allMutes.length} active mutes`}
        actions={
          <>
            <Button
              variant="secondary"
              leftIcon={<StatusMuted size={14} />}
              onClick={() => setMuteModalState({ open: true, ruleId: null, nodeId: null })}
            >
              + Create Mute
            </Button>
            <Button
              variant="primary"
              leftIcon={<Plus size={14} />}
              onClick={() => setRuleModalState({ open: true, rule: null })}
            >
              + New Custom Rule
            </Button>
          </>
        }
      />

      {/* Summary Bento Strip */}
      <section
        aria-label="Alert triage summary"
        className="waygate-card relative flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-4"
      >
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <ProportionalBar
              label="Active Incident Ratio (Loaded Window)"
              percent={firingPercent}
              countLabel={`${firingCount} firing / ${allEvents.length} events`}
              color={criticalFiringCount > 0 ? 'orchid' : firingCount > 0 ? 'warn' : 'teal'}
              icon={<StatusWarn size={14} />}
            />
          </div>
          <BentoDrillButton
            to="/audit?target_kind=alert_mute"
            aria-label="Open alert mute history in Audit Log"
          />
        </div>

        <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <InsetMiniTile
            label="Firing Events"
            value={String(firingCount)}
            secondary={`window ${eventLimit}`}
            tone={firingCount > 0 ? 'warn' : 'ok'}
          />
          <InsetMiniTile
            label="Critical Firing"
            value={String(criticalFiringCount)}
            tone={criticalFiringCount > 0 ? 'crit' : 'ok'}
          />
          <InsetMiniTile label="Active Mutes" value={String(allMutes.length)} tone="default" />
          <InsetMiniTile
            label="Alert Rules"
            value={String(allRules.length)}
            secondary={`${builtinRulesCount} built-in · ${customRulesCount} custom`}
          />
        </div>
      </section>

      {/* Pill Tab Bar */}
      <div
        role="tablist"
        aria-label="Alerts sections"
        className="inline-flex w-full flex-wrap items-center gap-1 rounded-[16px] border border-white/8 bg-[#0E0E15] p-1 md:w-fit md:rounded-full"
      >
        {tabs.map((tab, idx) => {
          const selected = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              ref={(el) => {
                tabRefs.current[idx] = el;
              }}
              type="button"
              role="tab"
              id={`alerts-tab-${tab.id}`}
              aria-selected={selected}
              aria-controls={`alerts-panel-${tab.id}`}
              tabIndex={selected ? 0 : -1}
              onClick={() => updateSearchParam({ tab: tab.id })}
              onKeyDown={(e) => handleTabKeyDown(idx, e)}
              className={cn(
                'waygate-touch-target inline-flex h-9 items-center gap-2 rounded-full border px-4 text-[0.8125rem] font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out',
                selected
                  ? 'waygate-pill-active border-[#9D86FF]/45 text-[#F8FAFC]'
                  : 'border-transparent text-[#A0A4B8] hover:text-[#F8FAFC]',
              )}
            >
              <span>{tab.label}</span>
              {typeof tab.badge === 'number' && tab.badge > 0 ? (
                <span className="type-mono-sm inline-flex h-5 min-w-5 items-center justify-center rounded-full border border-[#F87171]/40 bg-[#311B22] px-1.5 text-[#F87171]">
                  {tab.badge}
                </span>
              ) : null}
            </button>
          );
        })}
      </div>

      {/* Tab 1: Events */}
      {activeTab === 'events' ? (
        <div role="tabpanel" id="alerts-panel-events" aria-labelledby="alerts-tab-events">
          <DataTable
            title="Alert Events"
            rows={filteredEvents}
            columns={eventColumns}
            getRowKey={(ev) => ev.id}
            loading={eventsQuery.isLoading}
            error={eventsQuery.isError ? extractApiError(eventsQuery.error).message : null}
            onRetry={() => void eventsQuery.refetch()}
            isFiltered={isEventsFiltered}
            onRowClick={(ev) => {
              setInspectedEventOverride(ev);
              updateSearchParam({ event: String(ev.id) });
            }}
            toolbar={
              <div className="flex flex-wrap items-center gap-2">
                <label className="sr-only" htmlFor="events-state-filter">
                  Event state
                </label>
                <Select
                  id="events-state-filter"
                  aria-label="Event state"
                  value={eventStateFilter}
                  onChange={(e) =>
                    updateSearchParam({
                      state: e.target.value === 'all' ? null : e.target.value,
                    })
                  }
                  className="w-auto min-w-[125px]"
                >
                  <option value="all">All states</option>
                  <option value="firing">Firing</option>
                  <option value="resolved">Resolved</option>
                </Select>

                <label className="sr-only" htmlFor="events-source-filter">
                  Event source
                </label>
                <Select
                  id="events-source-filter"
                  aria-label="Event source"
                  value={eventSourceFilter}
                  onChange={(e) =>
                    updateSearchParam({
                      source: e.target.value === 'all' ? null : e.target.value,
                    })
                  }
                  className="w-auto min-w-[130px]"
                >
                  <option value="all">All sources</option>
                  <option value="rule">Rule</option>
                  <option value="webhook">Webhook</option>
                </Select>

                <label className="sr-only" htmlFor="events-node-filter">
                  Filter by node
                </label>
                <Select
                  id="events-node-filter"
                  aria-label="Filter by node"
                  value={clientNodeFilter}
                  onChange={(e) => setClientNodeFilter(e.target.value)}
                  className="w-auto min-w-[140px]"
                >
                  <option value="">All nodes</option>
                  {allNodes.map((node) => (
                    <option key={node.id} value={String(node.id)}>
                      {node.name}
                    </option>
                  ))}
                </Select>

                <label className="sr-only" htmlFor="events-rule-filter">
                  Filter by rule
                </label>
                <Select
                  id="events-rule-filter"
                  aria-label="Filter by rule"
                  value={clientRuleFilter}
                  onChange={(e) => setClientRuleFilter(e.target.value)}
                  className="w-auto min-w-[150px]"
                >
                  <option value="">All rules</option>
                  {allRules.map((rule) => (
                    <option key={rule.id} value={String(rule.id)}>
                      {rule.name}
                    </option>
                  ))}
                </Select>

                <label className="sr-only" htmlFor="events-limit-select">
                  Window size
                </label>
                <Select
                  id="events-limit-select"
                  aria-label="Window size"
                  value={String(eventLimit)}
                  onChange={(e) => updateSearchParam({ limit: e.target.value })}
                  className="w-auto min-w-[125px]"
                >
                  {EVENT_LIMIT_OPTIONS.map((cap) => (
                    <option key={cap} value={String(cap)}>
                      Window: {cap}
                    </option>
                  ))}
                </Select>
              </div>
            }
            emptyState={
              <EmptyState
                icon={<StatusOk size={20} />}
                title="All clear — no alert events recorded"
                description="No alert transitions have fired in the selected window."
              />
            }
            filteredEmptyState={
              <EmptyState
                icon={<StatusOk size={20} />}
                title="No matching alert events"
                description="Adjust or clear your state, source, node, or rule filters."
                primaryAction={{
                  label: 'Clear Filters',
                  onClick: () => {
                    setClientNodeFilter('');
                    setClientRuleFilter('');
                    updateSearchParam({ state: null, source: null });
                  },
                }}
              />
            }
            pagination={{
              mode: 'window-cap',
              showingCount: filteredEvents.length,
              cap: eventLimit,
              label: 'alert events',
            }}
          />
        </div>
      ) : null}

      {/* Tab 2: Alert Rules */}
      {activeTab === 'rules' ? (
        <div role="tabpanel" id="alerts-panel-rules" aria-labelledby="alerts-tab-rules">
          <DataTable
            title="Alert Rules"
            rows={allRules}
            columns={ruleColumns}
            getRowKey={(rule) => rule.id}
            loading={rulesQuery.isLoading}
            error={rulesQuery.isError ? extractApiError(rulesQuery.error).message : null}
            onRetry={() => void rulesQuery.refetch()}
            toolbar={
              <Button
                variant="primary"
                size="sm"
                leftIcon={<Plus size={14} />}
                onClick={() => setRuleModalState({ open: true, rule: null })}
              >
                + New Custom Rule
              </Button>
            }
            emptyState={
              <EmptyState
                icon={<StatusWarn size={20} />}
                title="No alert rules configured"
                description="Create a custom alert rule to monitor fleet CPU, memory, disk, or transit health."
                primaryAction={{
                  label: '+ New Custom Rule',
                  onClick: () => setRuleModalState({ open: true, rule: null }),
                }}
              />
            }
          />
        </div>
      ) : null}

      {/* Tab 3: Active Mutes */}
      {activeTab === 'mutes' ? (
        <div
          role="tabpanel"
          id="alerts-panel-mutes"
          aria-labelledby="alerts-tab-mutes"
          className="flex flex-col gap-3"
        >
          <div
            role="status"
            className="flex flex-wrap items-center justify-between gap-3 rounded-[12px] border border-[#60A5FA]/35 bg-[#18263D] px-3.5 py-2.5"
          >
            <span className="type-table text-[#F8FAFC]">
              Active Mutes only — expired or removed mutes are recorded in Audit Log.
            </span>
            <Link
              to="/audit?target_kind=alert_mute"
              className="inline-flex h-8 items-center gap-1 rounded-full border border-[#60A5FA]/40 bg-[#171721] px-3 text-[0.75rem] font-medium text-[#60A5FA] hover:border-[#9D86FF] hover:text-[#F8FAFC]"
            >
              <span>Open Audit Log</span>
              <ArrowUpRight size={13} />
            </Link>
          </div>

          <DataTable
            title="Active Mutes"
            rows={allMutes}
            columns={muteColumns}
            getRowKey={(mute) => mute.id}
            loading={mutesQuery.isLoading}
            error={mutesQuery.isError ? extractApiError(mutesQuery.error).message : null}
            onRetry={() => void mutesQuery.refetch()}
            toolbar={
              <Button
                variant="primary"
                size="sm"
                leftIcon={<Plus size={14} />}
                onClick={() => setMuteModalState({ open: true, ruleId: null, nodeId: null })}
              >
                + Create Mute
              </Button>
            }
            emptyState={
              <EmptyState
                icon={<StatusMuted size={20} />}
                title="No active mutes"
                description="All enabled alert rules are actively notifying. Create a mute during planned maintenance."
                primaryAction={{
                  label: '+ Create Mute',
                  onClick: () => setMuteModalState({ open: true, ruleId: null, nodeId: null }),
                }}
              />
            }
          />
        </div>
      ) : null}

      {/* Tab 4: Security Webhook */}
      {activeTab === 'webhook' ? (
        <div role="tabpanel" id="alerts-panel-webhook" aria-labelledby="alerts-tab-webhook">
          <WebhookStatusPanel
            status={webhookQuery.data}
            loading={webhookQuery.isLoading}
            error={webhookQuery.isError ? extractApiError(webhookQuery.error).message : null}
            onRetry={() => void webhookQuery.refetch()}
          />
        </div>
      ) : null}

      {/* Event Details Drawer */}
      <SlideOverInspector
        open={Boolean(inspectedEvent)}
        onOpenChange={(next) => {
          if (!next) {
            setInspectedEventOverride(null);
            if (focusedEventParam) {
              updateSearchParam({ event: null });
            }
          }
        }}
        width={480}
        title={inspectedEvent ? `Alert Event #${inspectedEvent.id}` : 'Alert Event'}
        subtitle={inspectedEvent?.rule_name || 'Security Webhook Event'}
        footer={
          inspectedEvent ? (
            <>
              <Button
                variant="secondary"
                onClick={() => {
                  setMuteModalState({
                    open: true,
                    ruleId: inspectedEvent.rule_id,
                    nodeId: inspectedEvent.node_id,
                  });
                }}
              >
                Mute Target
              </Button>
              <Button
                variant="primary"
                onClick={() => {
                  setInspectedEventOverride(null);
                  if (focusedEventParam) {
                    updateSearchParam({ event: null });
                  }
                }}
              >
                Done
              </Button>
            </>
          ) : undefined
        }
      >
        {inspectedEvent ? (
          <div className="flex flex-col gap-4">
            <div className="flex flex-wrap items-center gap-2">
              <StatusBadge variant={severityToBadgeVariant(inspectedEvent.severity)} />
              <StatusBadge
                variant={
                  inspectedEvent.state === 'firing'
                    ? severityToBadgeVariant(inspectedEvent.severity)
                    : 'resolved'
                }
                label={inspectedEvent.state === 'firing' ? 'Firing' : 'Resolved'}
              />
            </div>

            <div className="grid grid-cols-2 gap-3">
              <InsetMiniTile label="Fired At" value={formatUtcTimestamp(inspectedEvent.fired_at)} />
              <InsetMiniTile
                label="Resolved At"
                value={inspectedEvent.resolved_at ? formatUtcTimestamp(inspectedEvent.resolved_at) : 'Active'}
              />
              <InsetMiniTile label="Source" value={inspectedEvent.source} />
              <InsetMiniTile label="Observed Value" value={String(inspectedEvent.value)} />
            </div>

            <div className="flex flex-col gap-1.5 rounded-[12px] border border-white/8 bg-[#111118] p-3.5">
              <span className="type-header text-[#A0A4B8]">Message</span>
              <p className="type-body text-[#F8FAFC]">{inspectedEvent.message}</p>
            </div>

            <div className="flex flex-col gap-1.5">
              <span className="type-header text-[#A0A4B8]">Event Metadata JSON</span>
              <pre
                translate="no"
                className="type-mono overflow-x-auto rounded-[12px] border border-white/8 bg-[#0D0D14] p-3.5 text-[#A5B4FC]"
              >
                <code>{JSON.stringify(inspectedEvent.meta ?? {}, null, 2)}</code>
              </pre>
            </div>
          </div>
        ) : null}
      </SlideOverInspector>

      {/* Modals */}
      <MuteModal
        open={muteModalState.open}
        onOpenChange={(open) => setMuteModalState((prev) => ({ ...prev, open }))}
        rules={allRules}
        nodes={allNodes}
        initialRuleId={muteModalState.ruleId}
        initialNodeId={muteModalState.nodeId}
      />

      <RuleBuilderModal
        open={ruleModalState.open}
        onOpenChange={(open) => setRuleModalState((prev) => ({ ...prev, open }))}
        rule={ruleModalState.rule}
      />

      <ConfirmDialog
        open={Boolean(deleteRuleTarget)}
        onOpenChange={(open) => {
          if (!open) setDeleteRuleTarget(null);
        }}
        variant="destructive"
        title={deleteRuleTarget ? `Delete Rule "${deleteRuleTarget.name}"?` : 'Delete Rule?'}
        description="This permanently removes the custom alert rule from the evaluator. Existing historical events remain in the event log."
        confirmLabel="Delete Rule"
        loading={deleteRuleMutation.isPending}
        onConfirm={() => {
          if (deleteRuleTarget) {
            deleteRuleMutation.mutate(deleteRuleTarget);
          }
        }}
      />

      <ConfirmDialog
        open={Boolean(conflict409Rule)}
        onOpenChange={(open) => {
          if (!open) setConflict409Rule(null);
        }}
        variant="conflict-409"
        title="Cannot Delete Built-in Alert Rule"
        description={
          conflict409Rule?.message || 'Built-in alert rules cannot be deleted; disable them instead.'
        }
        confirmLabel="Close"
      />

      <ConfirmDialog
        open={Boolean(unmuteTarget)}
        onOpenChange={(open) => {
          if (!open) setUnmuteTarget(null);
        }}
        variant="destructive"
        title="Remove Active Alert Mute?"
        description="Notifications for this target will resume immediately. This removal is recorded in the Audit Log."
        confirmLabel="Unmute Now"
        loading={unmuteMutation.isPending}
        onConfirm={() => {
          if (unmuteTarget) {
            unmuteMutation.mutate(unmuteTarget);
          }
        }}
      />
    </div>
  );
}
