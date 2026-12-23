import { useCallback, useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import type { SearchParamUpdates } from '@/common/hooks/useSyncedSearchParams';
import {
  Button,
  ConfirmDialog,
  Pill,
  PillLabel,
  Plus,
  StatusMuted,
  SubHeaderStrip,
  TabsContent,
  TabsList,
  TabsRoot,
  TabsTrigger,
} from '@/common/ui';
import { useI18n, usePlural, useSseStateLabel } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import {
  AlertEventInspectorDrawer,
  AlertEventsTab,
  AlertMutesTab,
  AlertRulesTab,
  AlertsSummaryBento,
  MuteDrawer,
  RuleBuilderDrawer,
  WebhookStatusPanel,
  alertsQueries,
  countUnmutedFiringAlerts,
  extractAlertApiError,
  isAlertEventMuted,
  isMuteActive,
  parseAlertsTab,
  parseEventLimit,
  parseEventSourceFilter,
  parseEventStateFilter,
  useAlertsLiveSync,
  useAlertsMutations,
} from '@/modules/alerts';
import type { AlertsTab } from '@/modules/alerts';
import { useSSE } from '@/modules/live';
import { nodesQueries } from '@/modules/nodes';

export function AlertsPage() {
  const { t } = useI18n();
  const plural = usePlural();
  const { canMutate } = useOptionalAuth();
  const sseStateLabel = useSseStateLabel();
  const [searchParams, updateParams] = useSyncedSearchParams();
  const sse = useSSE();

  useAlertsLiveSync(sse.subscribe);

  const activeTab = parseAlertsTab(searchParams.get('tab'));
  const eventStateFilter = parseEventStateFilter(searchParams.get('state'));
  const eventSourceFilter = parseEventSourceFilter(searchParams.get('source'));
  const eventLimit = parseEventLimit(searchParams.get('limit'));
  const focusedEventParam = searchParams.get('event');
  const focusedEventId = focusedEventParam ? Number.parseInt(focusedEventParam, 10) : null;

  const [clientSeverityFilter, setClientSeverityFilter] = useState<'all' | Schemas['AlertSeverity']>('all');
  const [clientNodeFilter, setClientNodeFilter] = useState('');
  const [clientRuleFilter, setClientRuleFilter] = useState('');
  const [clientSearch, setClientSearch] = useState('');
  const [muteDrawerState, setMuteDrawerState] = useState<{
    open: boolean;
    ruleId: number | null;
    nodeId: number | null;
  }>({ open: false, ruleId: null, nodeId: null });
  const [ruleDrawerState, setRuleDrawerState] = useState<{
    open: boolean;
    rule: Schemas['AlertRuleDTO'] | null;
  }>({ open: false, rule: null });
  const [inspectedEventOverride, setInspectedEventOverride] = useState<Schemas['AlertEventDTO'] | null>(null);
  const [deleteRuleTarget, setDeleteRuleTarget] = useState<Schemas['AlertRuleDTO'] | null>(null);
  const [conflict409Rule, setConflict409Rule] = useState<{
    rule: Schemas['AlertRuleDTO'];
    message: string;
  } | null>(null);
  const [unmuteTarget, setUnmuteTarget] = useState<Schemas['AlertMuteDTO'] | null>(null);

  const eventsParams = useMemo(
    () => ({
      state: eventStateFilter === 'all' ? undefined : eventStateFilter,
      source: eventSourceFilter === 'all' ? undefined : eventSourceFilter,
      limit: eventLimit,
    }),
    [eventStateFilter, eventSourceFilter, eventLimit],
  );

  const eventsQuery = useQuery(alertsQueries.events(eventsParams));
  const firingEventsQuery = useQuery(alertsQueries.events({ state: 'firing', limit: 50 }));
  const rulesQuery = useQuery(alertsQueries.rules());
  const mutesQuery = useQuery(alertsQueries.mutes());
  const nodesQuery = useQuery(nodesQueries.list());
  const webhookQuery = useQuery({
    ...alertsQueries.webhookStatus(),
    enabled: activeTab === 'webhook',
  });

  const allEvents = useMemo(() => eventsQuery.data?.items ?? [], [eventsQuery.data?.items]);
  const firingEvents = useMemo(() => firingEventsQuery.data?.items ?? [], [firingEventsQuery.data?.items]);
  const allRules = useMemo(() => rulesQuery.data?.items ?? [], [rulesQuery.data?.items]);
  const allMutes = useMemo(() => mutesQuery.data?.items ?? [], [mutesQuery.data?.items]);
  const activeMutes = useMemo(() => allMutes.filter((m) => isMuteActive(m)), [allMutes]);
  const allNodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data?.items]);

  const filteredEvents = useMemo(() => {
    const q = clientSearch.trim().toLowerCase();
    return allEvents.filter((ev) => {
      if (clientSeverityFilter !== 'all' && ev.severity !== clientSeverityFilter) return false;
      if (clientNodeFilter && String(ev.node_id ?? '') !== clientNodeFilter) return false;
      if (clientRuleFilter && String(ev.rule_id ?? '') !== clientRuleFilter) return false;
      if (!q) return true;
      return (
        ev.rule_name.toLowerCase().includes(q) ||
        ev.node_name.toLowerCase().includes(q) ||
        ev.message.toLowerCase().includes(q) ||
        ev.source.toLowerCase().includes(q)
      );
    });
  }, [allEvents, clientSeverityFilter, clientNodeFilter, clientRuleFilter, clientSearch]);

  const focusedEventFromUrl = useMemo(() => {
    if (!focusedEventId || !Number.isFinite(focusedEventId)) return null;
    return allEvents.find((ev) => ev.id === focusedEventId) ?? null;
  }, [allEvents, focusedEventId]);

  const inspectedEvent = inspectedEventOverride ?? focusedEventFromUrl;

  // Firing counts derive from the unfiltered firing events query and exclude muted firing alerts
  const unmutedFiringCount = useMemo(
    () => countUnmutedFiringAlerts(firingEvents, activeMutes),
    [activeMutes, firingEvents],
  );
  const criticalFiringCount = useMemo(
    () =>
      firingEvents.filter(
        (ev) => ev.state === 'firing' && ev.severity === 'critical' && !isAlertEventMuted(ev, activeMutes),
      ).length,
    [activeMutes, firingEvents],
  );
  const builtinRulesCount = useMemo(() => allRules.filter((r) => r.is_builtin).length, [allRules]);
  const customRulesCount = allRules.length - builtinRulesCount;

  const updateSearchParam = useCallback(
    (updates: SearchParamUpdates) => {
      updateParams(updates, { replace: true });
    },
    [updateParams],
  );

  const { toggleRuleMutation, clearRuleMuteMutation, deleteRuleMutation, unmuteMutation } =
    useAlertsMutations({
      rules: allRules,
      onDeleteRuleDone: () => setDeleteRuleTarget(null),
      onDeleteRuleConflict: (rule, message) => setConflict409Rule({ rule, message }),
      onUnmuteDone: () => setUnmuteTarget(null),
    });

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        title={t('alerts.title')}
        freshness={t('alerts.freshness', {
          sse: sseStateLabel(sse.state),
          firing: unmutedFiringCount,
          mutes: plural(activeMutes.length, {
            one: t('alerts.freshnessMutesOne'),
            few: t('alerts.freshnessMutesFew'),
            many: t('alerts.freshnessMutesMany'),
            other: t('alerts.freshnessMutesMany'),
          }),
        })}
        actions={
          canMutate ? (
            <>
              <Button
                variant="secondary"
                leftIcon={<StatusMuted size={14} />}
                onClick={() => setMuteDrawerState({ open: true, ruleId: null, nodeId: null })}
              >
                {t('alerts.newMute')}
              </Button>
              <Button
                variant="primary"
                leftIcon={<Plus size={14} />}
                onClick={() => setRuleDrawerState({ open: true, rule: null })}
              >
                {t('alerts.newRule')}
              </Button>
            </>
          ) : undefined
        }
      />

      <AlertsSummaryBento
        unmutedFiringCount={unmutedFiringCount}
        criticalFiringCount={criticalFiringCount}
        totalEventsCount={allEvents.length}
        eventLimit={eventLimit}
        activeMutesCount={activeMutes.length}
        totalRulesCount={allRules.length}
        builtinRulesCount={builtinRulesCount}
        customRulesCount={customRulesCount}
      />

      <TabsRoot
        value={activeTab}
        onValueChange={(next) => updateSearchParam({ tab: next as AlertsTab })}
        className="flex flex-col gap-4"
      >
        <TabsList variant="underline" aria-label={t('alerts.tabsAriaLabel')} className="w-full">
          <TabsTrigger
            variant="underline"
            value="events"
            id="alerts-tab-events"
            aria-controls="alerts-panel-events"
          >
            <PillLabel>{t('alerts.tabs.events')}</PillLabel>
            {unmutedFiringCount > 0 ? (
              <Pill size="xs" className="mono min-w-5 justify-center bg-crit-tint px-1.5 text-crit">
                {unmutedFiringCount}
              </Pill>
            ) : null}
          </TabsTrigger>
          <TabsTrigger
            variant="underline"
            value="rules"
            id="alerts-tab-rules"
            aria-controls="alerts-panel-rules"
          >
            {t('alerts.tabs.rules')}
          </TabsTrigger>
          <TabsTrigger
            variant="underline"
            value="mutes"
            id="alerts-tab-mutes"
            aria-controls="alerts-panel-mutes"
          >
            {t('alerts.tabs.mutes')}
          </TabsTrigger>
          <TabsTrigger
            variant="underline"
            value="webhook"
            id="alerts-tab-webhook"
            aria-controls="alerts-panel-webhook"
          >
            {t('alerts.tabs.webhook')}
          </TabsTrigger>
        </TabsList>

        <TabsContent value="events" id="alerts-panel-events" aria-labelledby="alerts-tab-events">
          <AlertEventsTab
            events={filteredEvents}
            activeMutes={activeMutes}
            nodes={allNodes}
            rules={allRules}
            loading={eventsQuery.isLoading}
            error={eventsQuery.isError ? extractAlertApiError(eventsQuery.error).message : null}
            onRetry={() => void eventsQuery.refetch()}
            stateFilter={eventStateFilter}
            severityFilter={clientSeverityFilter}
            sourceFilter={eventSourceFilter}
            nodeFilter={clientNodeFilter}
            ruleFilter={clientRuleFilter}
            search={clientSearch}
            eventLimit={eventLimit}
            onStateFilterChange={(next) => updateSearchParam({ state: next === 'all' ? null : next })}
            onSeverityFilterChange={setClientSeverityFilter}
            onSourceFilterChange={(next) => updateSearchParam({ source: next === 'all' ? null : next })}
            onNodeFilterChange={setClientNodeFilter}
            onRuleFilterChange={setClientRuleFilter}
            onSearchChange={setClientSearch}
            onLimitChange={(next) => updateSearchParam({ limit: String(next) })}
            onClearFilters={() => {
              setClientSeverityFilter('all');
              setClientNodeFilter('');
              setClientRuleFilter('');
              setClientSearch('');
              updateSearchParam({ state: null, source: null });
            }}
            onInspectEvent={(ev) => {
              setInspectedEventOverride(ev);
              updateSearchParam({ event: String(ev.id) });
            }}
            onMuteEvent={(ev) => setMuteDrawerState({ open: true, ruleId: ev.rule_id, nodeId: ev.node_id })}
            canMutate={canMutate}
          />
        </TabsContent>

        <TabsContent value="rules" id="alerts-panel-rules" aria-labelledby="alerts-tab-rules">
          <AlertRulesTab
            rules={allRules}
            loading={rulesQuery.isLoading}
            error={rulesQuery.isError ? extractAlertApiError(rulesQuery.error).message : null}
            onRetry={() => void rulesQuery.refetch()}
            togglingRuleId={toggleRuleMutation.isPending ? (toggleRuleMutation.variables?.id ?? null) : null}
            clearingMuteRuleId={
              clearRuleMuteMutation.isPending ? (clearRuleMuteMutation.variables?.id ?? null) : null
            }
            onCreateRule={() => setRuleDrawerState({ open: true, rule: null })}
            onEditRule={(rule) => setRuleDrawerState({ open: true, rule })}
            onToggleRule={(rule) =>
              toggleRuleMutation.mutate({ id: rule.id, patch: { enabled: !rule.enabled } })
            }
            onClearRuleMute={(rule) =>
              clearRuleMuteMutation.mutate({ id: rule.id, patch: { muted_until: null } })
            }
            onDeleteRule={setDeleteRuleTarget}
            canMutate={canMutate}
          />
        </TabsContent>

        <TabsContent value="mutes" id="alerts-panel-mutes" aria-labelledby="alerts-tab-mutes">
          <AlertMutesTab
            mutes={activeMutes}
            loading={mutesQuery.isLoading}
            error={mutesQuery.isError ? extractAlertApiError(mutesQuery.error).message : null}
            onRetry={() => void mutesQuery.refetch()}
            onCreateMute={() => setMuteDrawerState({ open: true, ruleId: null, nodeId: null })}
            onRequestUnmute={setUnmuteTarget}
            canMutate={canMutate}
          />
        </TabsContent>

        <TabsContent value="webhook" id="alerts-panel-webhook" aria-labelledby="alerts-tab-webhook">
          <WebhookStatusPanel
            status={webhookQuery.data}
            loading={webhookQuery.isLoading}
            error={webhookQuery.isError ? extractAlertApiError(webhookQuery.error).message : null}
            onRetry={() => void webhookQuery.refetch()}
          />
        </TabsContent>
      </TabsRoot>

      <AlertEventInspectorDrawer
        event={inspectedEvent}
        activeMutes={activeMutes}
        onClose={() => {
          setInspectedEventOverride(null);
          if (focusedEventParam) updateSearchParam({ event: null });
        }}
        onRequestMute={
          canMutate
            ? (ev) => setMuteDrawerState({ open: true, ruleId: ev.rule_id, nodeId: ev.node_id })
            : undefined
        }
      />

      <MuteDrawer
        open={muteDrawerState.open}
        onOpenChange={(open) => setMuteDrawerState((prev) => ({ ...prev, open }))}
        rules={allRules}
        nodes={allNodes}
        initialRuleId={muteDrawerState.ruleId}
        initialNodeId={muteDrawerState.nodeId}
      />

      <RuleBuilderDrawer
        open={ruleDrawerState.open}
        onOpenChange={(open) => setRuleDrawerState((prev) => ({ ...prev, open }))}
        rule={ruleDrawerState.rule}
      />

      <ConfirmDialog
        open={Boolean(deleteRuleTarget)}
        onOpenChange={(open) => !open && setDeleteRuleTarget(null)}
        variant="destructive"
        title={
          deleteRuleTarget
            ? t('alerts.dialogs.deleteRuleTitle', { name: deleteRuleTarget.name })
            : t('alerts.dialogs.deleteRuleTitleFallback')
        }
        description={t('alerts.dialogs.deleteRuleDesc')}
        confirmLabel={t('alerts.dialogs.deleteRuleConfirm')}
        loading={deleteRuleMutation.isPending}
        onConfirm={() => {
          if (deleteRuleTarget) deleteRuleMutation.mutate(deleteRuleTarget.id);
        }}
      />

      <ConfirmDialog
        open={Boolean(conflict409Rule)}
        onOpenChange={(open) => !open && setConflict409Rule(null)}
        variant="conflict-409"
        title={t('alerts.dialogs.conflict409Title')}
        description={conflict409Rule?.message || t('alerts.dialogs.conflict409Fallback')}
        blockingItemsHeading={t('common.dialog.blockingDeletion')}
        confirmLabel={t('alerts.dialogs.conflict409Close')}
        closeLabel={t('common.dialog.closeAria')}
      />

      <ConfirmDialog
        open={Boolean(unmuteTarget)}
        onOpenChange={(open) => !open && setUnmuteTarget(null)}
        variant="destructive"
        title={t('alerts.dialogs.unmuteTitle')}
        description={t('alerts.dialogs.unmuteDesc')}
        confirmLabel={t('alerts.dialogs.unmuteConfirm')}
        loading={unmuteMutation.isPending}
        onConfirm={() => {
          if (unmuteTarget) unmuteMutation.mutate(unmuteTarget.id);
        }}
      />
    </div>
  );
}
