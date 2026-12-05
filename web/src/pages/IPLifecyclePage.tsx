import { useCallback, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { IPFamily, IPRotationDTO, IPRotationState } from '@/api/types';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import type { SearchParamUpdates } from '@/common/hooks/useSyncedSearchParams';
import {
  Button,
  PillLabel,
  Plus,
  Probe,
  Refresh,
  SubHeaderStrip,
  TabsContent,
  TabsList,
  TabsRoot,
  TabsTrigger,
  useToast,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  IPChecksTab,
  IPRotationsTab,
  IPSummaryBento,
  NON_TERMINAL_ROTATION_STATES,
  OneClickRotateDrawer,
  PlanRotationDrawer,
  extractIpApiError,
  ipApi,
  ipKeys,
  ipQueries,
  parseCheckLimit,
  parseIPLifecycleTab,
  parseNodeIdParam,
  parseRotationLimit,
} from '@/modules/ip';
import type { CheckOkFilter, IPLifecycleTab } from '@/modules/ip';
import { nodesApi, nodesKeys, nodesQueries } from '@/modules/nodes';
import { providersQueries } from '@/modules/providers';

export function IPLifecyclePage() {
  const { t } = useI18n();
  const [searchParams, updateParams] = useSyncedSearchParams();
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const activeTab = parseIPLifecycleTab(searchParams.get('tab'));
  const nodeIdFilter = parseNodeIdParam(searchParams.get('node_id'));
  const rotationIdParam = parseNodeIdParam(searchParams.get('rotation'));
  const checkLimit = parseCheckLimit(searchParams.get('check_limit'));
  const rotationLimit = parseRotationLimit(searchParams.get('rotation_limit'));

  const [checkOkFilter, setCheckOkFilter] = useState<CheckOkFilter>('all');
  const [checkSearch, setCheckSearch] = useState('');
  const [rotationStateFilter, setRotationStateFilter] = useState<'all' | IPRotationState>('all');
  const [rotationSearch, setRotationSearch] = useState('');
  const [planDrawerOpen, setPlanDrawerOpen] = useState(false);
  const [oneClickDrawerOpen, setOneClickDrawerOpen] = useState(false);

  const updateSearchParam = useCallback(
    (updates: SearchParamUpdates) => {
      updateParams(updates, { replace: true });
    },
    [updateParams],
  );

  const nodesQuery = useQuery(nodesQueries.list());
  const providersQuery = useQuery({ ...providersQueries.list(), enabled: planDrawerOpen });
  const providerCatalogQuery = useQuery({ ...providersQueries.catalog(), enabled: planDrawerOpen });

  const checksParams = useMemo(
    () => ({ node_id: nodeIdFilter, limit: checkLimit }),
    [nodeIdFilter, checkLimit],
  );
  const rotationsParams = useMemo(
    () => ({ node_id: nodeIdFilter, limit: rotationLimit }),
    [nodeIdFilter, rotationLimit],
  );

  const checksQuery = useQuery(ipQueries.checks(checksParams));
  const rotationsQuery = useQuery(ipQueries.rotations(rotationsParams));

  const allNodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data?.items]);
  const allChecks = useMemo(() => checksQuery.data?.items ?? [], [checksQuery.data?.items]);
  const allRotations = useMemo(() => rotationsQuery.data?.items ?? [], [rotationsQuery.data?.items]);

  const filteredChecks = useMemo(() => {
    const q = checkSearch.trim().toLowerCase();
    return allChecks.filter((c) => {
      if (checkOkFilter !== 'all' && (checkOkFilter === 'ok' ? !c.ok : c.ok)) return false;
      if (!q) return true;
      return (
        c.node_name.toLowerCase().includes(q) ||
        c.ip.toLowerCase().includes(q) ||
        String(c.port).includes(q) ||
        c.family.toLowerCase().includes(q) ||
        c.detail.toLowerCase().includes(q)
      );
    });
  }, [allChecks, checkOkFilter, checkSearch]);

  const filteredRotations = useMemo(() => {
    const q = rotationSearch.trim().toLowerCase();
    return allRotations.filter((r) => {
      if (rotationStateFilter !== 'all' && r.state !== rotationStateFilter) return false;
      if (!q) return true;
      return (
        String(r.id).includes(q) ||
        r.node_name.toLowerCase().includes(q) ||
        r.old_ipv4.toLowerCase().includes(q) ||
        r.new_ipv4.toLowerCase().includes(q) ||
        r.old_ipv6.toLowerCase().includes(q) ||
        r.new_ipv6.toLowerCase().includes(q) ||
        r.state.toLowerCase().includes(q) ||
        r.error.toLowerCase().includes(q)
      );
    });
  }, [allRotations, rotationStateFilter, rotationSearch]);

  const selectedRotation = useMemo<IPRotationDTO | null>(() => {
    if (allRotations.length === 0) return null;
    if (rotationIdParam) {
      const exact = allRotations.find((r) => r.id === rotationIdParam);
      if (exact) return exact;
    }
    const nonTerminal = allRotations.find((r) => NON_TERMINAL_ROTATION_STATES.has(r.state));
    return nonTerminal ?? allRotations[0] ?? null;
  }, [allRotations, rotationIdParam]);

  const okChecksCount = useMemo(() => allChecks.filter((c) => c.ok).length, [allChecks]);
  const avgRttMs = useMemo(() => {
    const okChecks = allChecks.filter((c) => c.ok && c.rtt_ms >= 0);
    if (okChecks.length === 0) return 0;
    return Math.round(okChecks.reduce((acc, c) => acc + c.rtt_ms, 0) / okChecks.length);
  }, [allChecks]);
  const failingNodesCount = useMemo(() => {
    const failing = new Set<number>();
    for (const check of allChecks) {
      if (!check.ok) failing.add(check.node_id);
    }
    return failing.size;
  }, [allChecks]);
  const activeRotationsCount = useMemo(
    () => allRotations.filter((r) => NON_TERMINAL_ROTATION_STATES.has(r.state)).length,
    [allRotations],
  );

  const runChecksMutation = useMutation({
    mutationFn: () => ipApi.runChecks(nodeIdFilter ? { node_id: nodeIdFilter } : {}),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: ipKeys.all() });
      if (res.items.length === 0) {
        toast({
          severity: 'info',
          title: t('ip.toasts.checksZeroTitle'),
          description: t('ip.toasts.checksZeroDesc'),
        });
        return;
      }
      const failed = res.items.filter((i) => !i.ok).length;
      toast({
        severity: failed > 0 ? 'warning' : 'success',
        title: t('ip.toasts.checksDoneTitle', { count: res.items.length }),
        description:
          failed > 0 ? t('ip.toasts.checksFailedDesc', { failed }) : t('ip.toasts.checksAllOkDesc'),
      });
    },
    onError: (err) => {
      const parsed = extractIpApiError(err);
      toast({ severity: 'error', title: t('ip.toasts.checksErrorTitle'), description: parsed.message });
    },
  });

  const handleOneClickRotate = useCallback(
    async (targetNodeId: number, targetFamily: IPFamily) => {
      const res = await nodesApi.rotateIp(targetNodeId, { family: targetFamily });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: ipKeys.all() });
      return res;
    },
    [queryClient],
  );

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        title={t('ip.title')}
        freshness={t('ip.freshness', { checks: allChecks.length, active: activeRotationsCount })}
        actions={
          <>
            <Button
              variant="secondary"
              leftIcon={<Probe size={14} />}
              loading={runChecksMutation.isPending}
              onClick={() => runChecksMutation.mutate()}
            >
              {t('ip.runChecks')}
            </Button>
            <Button
              variant="secondary"
              leftIcon={<Refresh size={14} />}
              onClick={() => setOneClickDrawerOpen(true)}
            >
              {t('ip.oneClickRotate')}
            </Button>
            <Button variant="primary" leftIcon={<Plus size={14} />} onClick={() => setPlanDrawerOpen(true)}>
              {t('ip.planRotation')}
            </Button>
          </>
        }
      />

      <IPSummaryBento
        okChecksCount={okChecksCount}
        totalChecksCount={allChecks.length}
        checkLimit={checkLimit}
        avgRttMs={avgRttMs}
        failingNodesCount={failingNodesCount}
      />

      <TabsRoot
        value={activeTab}
        onValueChange={(next) => updateSearchParam({ tab: next as IPLifecycleTab })}
        className="flex flex-col gap-4"
      >
        <TabsList aria-label={t('ip.tabsAriaLabel')} className="w-full md:w-fit">
          <TabsTrigger value="checks" id="ip-tab-checks" aria-controls="ip-panel-checks">
            {t('ip.tabs.checks')}
          </TabsTrigger>
          <TabsTrigger value="rotations" id="ip-tab-rotations" aria-controls="ip-panel-rotations">
            <PillLabel>{t('ip.tabs.rotations')}</PillLabel>
            {activeRotationsCount > 0 ? (
              <span className="waygate-pill mono inline-flex h-5 min-w-5 items-center justify-center rounded-full border border-accent-signal/40 bg-violet-tint px-1.5 text-[0.75rem] leading-none font-medium text-accent-signal">
                <PillLabel>{activeRotationsCount}</PillLabel>
              </span>
            ) : null}
          </TabsTrigger>
        </TabsList>

        <TabsContent value="checks" id="ip-panel-checks" aria-labelledby="ip-tab-checks">
          <IPChecksTab
            checks={filteredChecks}
            nodes={allNodes}
            loading={checksQuery.isLoading}
            error={checksQuery.isError ? extractIpApiError(checksQuery.error).message : null}
            onRetry={() => void checksQuery.refetch()}
            nodeIdFilter={nodeIdFilter}
            checkOkFilter={checkOkFilter}
            search={checkSearch}
            checkLimit={checkLimit}
            onNodeFilterChange={(next) => updateSearchParam({ node_id: next || null })}
            onOkFilterChange={setCheckOkFilter}
            onSearchChange={setCheckSearch}
            onLimitChange={(next) => updateSearchParam({ check_limit: String(next) })}
            onRunChecks={() => runChecksMutation.mutate()}
            onClearFilters={() => {
              setCheckOkFilter('all');
              setCheckSearch('');
              updateSearchParam({ node_id: null });
            }}
          />
        </TabsContent>

        <TabsContent value="rotations" id="ip-panel-rotations" aria-labelledby="ip-tab-rotations">
          <IPRotationsTab
            rotations={filteredRotations}
            selectedRotation={selectedRotation}
            nodes={allNodes}
            loading={rotationsQuery.isLoading}
            error={rotationsQuery.isError ? extractIpApiError(rotationsQuery.error).message : null}
            onRetry={() => void rotationsQuery.refetch()}
            nodeIdFilter={nodeIdFilter}
            stateFilter={rotationStateFilter}
            search={rotationSearch}
            rotationLimit={rotationLimit}
            onNodeFilterChange={(next) => updateSearchParam({ node_id: next || null })}
            onStateFilterChange={setRotationStateFilter}
            onSearchChange={setRotationSearch}
            onLimitChange={(next) => updateSearchParam({ rotation_limit: String(next) })}
            onSelectRotation={(r) => updateSearchParam({ tab: 'rotations', rotation: String(r.id) })}
            onPlanRotation={() => setPlanDrawerOpen(true)}
            onClearFilters={() => {
              setRotationStateFilter('all');
              setRotationSearch('');
              updateSearchParam({ node_id: null });
            }}
          />
        </TabsContent>
      </TabsRoot>

      <PlanRotationDrawer
        open={planDrawerOpen}
        onOpenChange={setPlanDrawerOpen}
        nodes={allNodes}
        providers={providersQuery.data?.items ?? []}
        providerCatalog={providerCatalogQuery.data?.items ?? []}
        initialNodeId={nodeIdFilter ?? null}
        onPlanned={(created) => {
          updateSearchParam({ tab: 'rotations', rotation: String(created.id) });
        }}
      />

      <OneClickRotateDrawer
        open={oneClickDrawerOpen}
        onOpenChange={setOneClickDrawerOpen}
        nodes={allNodes}
        initialNodeId={nodeIdFilter ?? null}
        onRotateIp={handleOneClickRotate}
      />
    </div>
  );
}
