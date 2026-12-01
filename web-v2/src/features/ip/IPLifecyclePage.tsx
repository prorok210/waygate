import { useCallback, useMemo, useRef, useState } from 'react';
import type { KeyboardEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ipApi, nodesApi, queryKeys } from '../../api/queries';
import type { IPCheckDTO, IPRotationDTO, IPRotationState } from '../../api/types';
import { Plus, Probe, Refresh, StatusOk } from '../../components/icons';
import {
  BentoDrillButton,
  Button,
  DataTable,
  EmptyState,
  InsetMiniTile,
  ProportionalBar,
  Select,
  StatusBadge,
  SubHeaderStrip,
  TwoLineEntityCell,
  useToast,
} from '../../components/ui';
import type { DataTableColumn } from '../../components/ui';
import { useSyncedSearchParams } from '../../hooks/useSyncedSearchParams';
import type { SearchParamUpdates } from '../../hooks/useSyncedSearchParams';
import { cn } from '../../lib/cn';
import { OneClickRotateModal } from './OneClickRotateModal';
import { PlanRotationModal } from './PlanRotationModal';
import { RotationStepper } from './RotationStepper';
import {
  IP_ROTATION_STATES,
  NON_TERMINAL_ROTATION_STATES,
  extractApiError,
  formatUtcTimestamp,
} from './ipUtils';

type IPLifecycleTab = 'checks' | 'rotations';
type CheckOkFilter = 'all' | 'ok' | 'failed';
type CheckLimit = 50 | 100 | 250 | 500;
type RotationLimit = 50 | 100 | 200;

const CHECK_LIMIT_OPTIONS: readonly CheckLimit[] = [50, 100, 250, 500];
const ROTATION_LIMIT_OPTIONS: readonly RotationLimit[] = [50, 100, 200];

function parseTab(raw: string | null): IPLifecycleTab {
  return raw === 'rotations' ? 'rotations' : 'checks';
}

function parseNodeIdParam(raw: string | null): number | undefined {
  if (!raw) return undefined;
  const parsed = Number.parseInt(raw, 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : undefined;
}

function parseCheckLimit(raw: string | null): CheckLimit {
  const num = raw ? Number.parseInt(raw, 10) : 100;
  if (num === 50 || num === 100 || num === 250 || num === 500) return num;
  return 100;
}

function parseRotationLimit(raw: string | null): RotationLimit {
  const num = raw ? Number.parseInt(raw, 10) : 50;
  if (num === 50 || num === 100 || num === 200) return num;
  return 50;
}

export function IPLifecyclePage() {
  const [searchParams, updateParams] = useSyncedSearchParams();
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const activeTab = parseTab(searchParams.get('tab'));
  const nodeIdFilter = parseNodeIdParam(searchParams.get('node_id'));
  const rotationIdParam = parseNodeIdParam(searchParams.get('rotation'));
  const checkLimit = parseCheckLimit(searchParams.get('check_limit'));
  const rotationLimit = parseRotationLimit(searchParams.get('rotation_limit'));

  // Client-side filters (backend /ip/checks ignores `ok`, /ip/rotations ignores `state`)
  const [checkOkFilter, setCheckOkFilter] = useState<CheckOkFilter>('all');
  const [rotationStateFilter, setRotationStateFilter] = useState<'all' | IPRotationState>('all');

  const [planModalOpen, setPlanModalOpen] = useState(false);
  const [oneClickModalOpen, setOneClickModalOpen] = useState(false);

  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);

  const updateSearchParam = useCallback(
    (updates: SearchParamUpdates) => {
      updateParams(updates, { replace: true });
    },
    [updateParams],
  );

  const nodesQuery = useQuery({
    queryKey: queryKeys.nodes.list(),
    queryFn: () => nodesApi.list(),
  });

  const checksParams = useMemo(
    () => ({
      node_id: nodeIdFilter,
      limit: checkLimit,
    }),
    [nodeIdFilter, checkLimit],
  );

  const checksQuery = useQuery({
    queryKey: queryKeys.ip.checks(checksParams),
    queryFn: () => ipApi.listChecks(checksParams),
  });

  const rotationsParams = useMemo(
    () => ({
      node_id: nodeIdFilter,
      limit: rotationLimit,
    }),
    [nodeIdFilter, rotationLimit],
  );

  const rotationsQuery = useQuery({
    queryKey: queryKeys.ip.rotations(rotationsParams),
    queryFn: () => ipApi.listRotations(rotationsParams),
  });

  const allNodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data?.items]);
  const allChecks = useMemo(() => checksQuery.data?.items ?? [], [checksQuery.data?.items]);
  const allRotations = useMemo(() => rotationsQuery.data?.items ?? [], [rotationsQuery.data?.items]);

  const filteredChecks = useMemo(() => {
    if (checkOkFilter === 'all') return allChecks;
    return allChecks.filter((c) => (checkOkFilter === 'ok' ? c.ok : !c.ok));
  }, [allChecks, checkOkFilter]);

  const filteredRotations = useMemo(() => {
    if (rotationStateFilter === 'all') return allRotations;
    return allRotations.filter((r) => r.state === rotationStateFilter);
  }, [allRotations, rotationStateFilter]);

  const selectedRotation = useMemo<IPRotationDTO | null>(() => {
    if (allRotations.length === 0) return null;
    if (rotationIdParam) {
      const exact = allRotations.find((r) => r.id === rotationIdParam);
      if (exact) return exact;
    }
    const nonTerminal = allRotations.find((r) => NON_TERMINAL_ROTATION_STATES.has(r.state));
    return nonTerminal ?? allRotations[0] ?? null;
  }, [allRotations, rotationIdParam]);

  // Reachability summary metrics
  const okChecksCount = useMemo(() => allChecks.filter((c) => c.ok).length, [allChecks]);
  const reachablePercent = allChecks.length > 0 ? Math.round((okChecksCount / allChecks.length) * 100) : 100;
  const avgRttMs = useMemo(() => {
    const okChecks = allChecks.filter((c) => c.ok && c.rtt_ms >= 0);
    if (okChecks.length === 0) return 0;
    const sum = okChecks.reduce((acc, c) => acc + c.rtt_ms, 0);
    return Math.round(sum / okChecks.length);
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
      void queryClient.invalidateQueries({ queryKey: ['ip', 'checks'] });
      if (res.items.length === 0) {
        toast({
          severity: 'info',
          title: 'IP checks completed (0 probes)',
          description: 'No probe targets active — enable a non-blackhole chain on an entry node.',
        });
        return;
      }
      const failed = res.items.filter((i) => !i.ok).length;
      toast({
        severity: failed > 0 ? 'warning' : 'success',
        title: `IP checks completed (${res.items.length} probes)`,
        description:
          failed > 0 ? `${failed} probe(s) reported unreachable.` : 'All probed IPs are reachable.',
      });
    },
    onError: (err) => {
      const parsed = extractApiError(err);
      toast({ severity: 'error', title: 'Failed to run IP checks', description: parsed.message });
    },
  });

  const tabs: Array<{ id: IPLifecycleTab; label: string; badge?: number }> = [
    { id: 'checks', label: 'IP Reachability Checks' },
    { id: 'rotations', label: 'Staged IP Rotations', badge: activeRotationsCount },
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

  const checkColumns: DataTableColumn<IPCheckDTO>[] = [
    {
      key: 'checked_at',
      header: 'Checked At',
      renderCell: (c) => (
        <span className="type-mono-sm text-[#F8FAFC]">{formatUtcTimestamp(c.checked_at)}</span>
      ),
    },
    {
      key: 'node',
      header: 'Node / Endpoint',
      renderCell: (c) => (
        <TwoLineEntityCell
          title={c.node_name || `Node #${c.node_id}`}
          subtitle={`${c.ip}:${c.port}`}
          to={`/nodes/${c.node_id}?tab=ip`}
        />
      ),
    },
    {
      key: 'family',
      header: 'Family',
      renderCell: (c) => (
        <span translate="no" className="type-mono-sm uppercase text-[#A0A4B8]">
          {c.family}
        </span>
      ),
    },
    {
      key: 'ok',
      header: 'Status',
      renderCell: (c) => (
        <StatusBadge variant={c.ok ? 'up' : 'failed'} label={c.ok ? 'Reachable' : 'Failed'} size="sm" />
      ),
    },
    {
      key: 'rtt_ms',
      header: 'RTT',
      align: 'right',
      renderCell: (c) => (
        <span className="type-mono-sm num text-[#F8FAFC]">{c.ok ? `${c.rtt_ms} ms` : '—'}</span>
      ),
    },
    {
      key: 'detail',
      header: 'Detail',
      renderCell: (c) => (
        <span translate="no" className="type-mono-sm text-[#A0A4B8]">
          {c.detail || '—'}
        </span>
      ),
    },
  ];

  const rotationColumns: DataTableColumn<IPRotationDTO>[] = [
    {
      key: 'id',
      header: 'ID',
      renderCell: (r) => <span className="type-mono-sm text-[#F8FAFC]">#{r.id}</span>,
    },
    {
      key: 'node',
      header: 'Node',
      renderCell: (r) => (
        <div
          onClick={(e) => {
            if ((e.target as HTMLElement).closest('a,button,input,select,textarea')) {
              e.stopPropagation();
            }
          }}
        >
          <TwoLineEntityCell
            title={r.node_name || `Node #${r.node_id}`}
            subtitle={r.provider_id ? `Provider #${r.provider_id}` : 'Manual IP'}
            to={`/nodes/${r.node_id}?tab=ip`}
          />
        </div>
      ),
    },
    {
      key: 'state',
      header: 'State',
      renderCell: (r) => <StatusBadge variant={r.state} size="sm" />,
    },
    {
      key: 'ipv4',
      header: 'IPv4 Delta',
      renderCell: (r) => (
        <span translate="no" className="type-mono-sm num text-[#A0A4B8]">
          {r.old_ipv4 || '—'} → {r.new_ipv4 || '—'}
        </span>
      ),
    },
    {
      key: 'ipv6',
      header: 'IPv6 Delta',
      renderCell: (r) => (
        <span translate="no" className="type-mono-sm num text-[#A0A4B8]">
          {r.old_ipv6 || '—'} → {r.new_ipv6 || '—'}
        </span>
      ),
    },
    {
      key: 'updated_at',
      header: 'Updated',
      renderCell: (r) => (
        <span className="type-mono-sm text-[#8B8FA3]">{formatUtcTimestamp(r.updated_at)}</span>
      ),
    },
    {
      key: 'actions',
      header: 'Inspect',
      align: 'right',
      renderCell: (r) => (
        <Button
          variant={selectedRotation?.id === r.id ? 'primary' : 'secondary'}
          size="sm"
          onClick={(e) => {
            e.stopPropagation();
            updateSearchParam({ tab: 'rotations', rotation: String(r.id) });
          }}
        >
          {selectedRotation?.id === r.id ? 'Selected' : 'Inspect'}
        </Button>
      ),
    },
  ];

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[{ label: 'Operations' }, { label: 'IP Health & Rotations' }]}
        title="IP Health & Rotations"
        freshness={`${allChecks.length} checks in window · ${activeRotationsCount} active rotation(s)`}
        actions={
          <>
            <Button
              variant="secondary"
              leftIcon={<Probe size={14} />}
              loading={runChecksMutation.isPending}
              onClick={() => runChecksMutation.mutate()}
            >
              Run IP Checks
            </Button>
            <Button
              variant="secondary"
              leftIcon={<Refresh size={14} />}
              onClick={() => setOneClickModalOpen(true)}
            >
              One-Click Rotate
            </Button>
            <Button variant="primary" leftIcon={<Plus size={14} />} onClick={() => setPlanModalOpen(true)}>
              + Plan Staged Rotation
            </Button>
          </>
        }
      />

      {/* Reachability Summary Bento */}
      <section
        aria-label="IP Reachability summary"
        className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-4"
      >
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <ProportionalBar
              label="Reachability Health (Loaded Window)"
              percent={reachablePercent}
              countLabel={`${okChecksCount} reachable / ${allChecks.length} checks`}
              color={failingNodesCount > 0 ? 'warn' : 'teal'}
              icon={<StatusOk size={14} />}
            />
          </div>
          <BentoDrillButton to="/nodes" aria-label="Open Nodes inventory" />
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <InsetMiniTile
            label="Checks in Window"
            value={String(allChecks.length)}
            secondary={`cap ${checkLimit}`}
          />
          <InsetMiniTile label="Avg Reachable RTT" value={`${avgRttMs} ms`} tone="ok" />
          <InsetMiniTile
            label="Failing Nodes"
            value={String(failingNodesCount)}
            tone={failingNodesCount > 0 ? 'crit' : 'ok'}
          />
        </div>
      </section>

      {/* Pill Tab Bar */}
      <div
        role="tablist"
        aria-label="IP lifecycle views"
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
              id={`ip-tab-${tab.id}`}
              aria-selected={selected}
              aria-controls={`ip-panel-${tab.id}`}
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
                <span className="type-mono-sm inline-flex h-5 min-w-5 items-center justify-center rounded-full border border-[#9D86FF]/40 bg-[#211C38] px-1.5 text-[#9D86FF]">
                  {tab.badge}
                </span>
              ) : null}
            </button>
          );
        })}
      </div>

      {/* Tab 1: IP Reachability Checks */}
      {activeTab === 'checks' ? (
        <div role="tabpanel" id="ip-panel-checks" aria-labelledby="ip-tab-checks">
          <DataTable
            title="IP Reachability Checks"
            rows={filteredChecks}
            columns={checkColumns}
            getRowKey={(c) => c.id}
            loading={checksQuery.isLoading}
            error={checksQuery.isError ? extractApiError(checksQuery.error).message : null}
            onRetry={() => void checksQuery.refetch()}
            isFiltered={Boolean(nodeIdFilter) || checkOkFilter !== 'all'}
            toolbar={
              <div className="flex flex-wrap items-center gap-2">
                <label className="sr-only" htmlFor="checks-node-filter">
                  Filter checks by node
                </label>
                <Select
                  id="checks-node-filter"
                  aria-label="Filter checks by node"
                  value={nodeIdFilter ? String(nodeIdFilter) : ''}
                  onChange={(e) =>
                    updateSearchParam({
                      node_id: e.target.value || null,
                    })
                  }
                  className="w-auto min-w-[140px]"
                >
                  <option value="">All nodes</option>
                  {allNodes.map((n) => (
                    <option key={n.id} value={String(n.id)}>
                      {n.name}
                    </option>
                  ))}
                </Select>

                <label className="sr-only" htmlFor="checks-ok-filter">
                  Filter checks by status
                </label>
                <Select
                  id="checks-ok-filter"
                  aria-label="Filter checks by status"
                  value={checkOkFilter}
                  onChange={(e) => setCheckOkFilter(e.target.value as CheckOkFilter)}
                  className="w-auto min-w-[130px]"
                >
                  <option value="all">All results</option>
                  <option value="ok">Reachable</option>
                  <option value="failed">Failed</option>
                </Select>

                <label className="sr-only" htmlFor="checks-limit-select">
                  Checks window size
                </label>
                <Select
                  id="checks-limit-select"
                  aria-label="Checks window size"
                  value={String(checkLimit)}
                  onChange={(e) => updateSearchParam({ check_limit: e.target.value })}
                  className="w-auto min-w-[125px]"
                >
                  {CHECK_LIMIT_OPTIONS.map((cap) => (
                    <option key={cap} value={String(cap)}>
                      Window: {cap}
                    </option>
                  ))}
                </Select>
              </div>
            }
            emptyState={
              <EmptyState
                icon={<Probe size={20} />}
                title="No IP reachability checks recorded"
                description="Run an on-demand probe across enabled fleet nodes to verify IPv4/IPv6 reachability."
                primaryAction={{
                  label: 'Run IP Checks',
                  onClick: () => runChecksMutation.mutate(),
                }}
              />
            }
            filteredEmptyState={
              <EmptyState
                icon={<Probe size={20} />}
                title="No matching IP checks"
                description="Adjust your node or reachability filter."
                primaryAction={{
                  label: 'Clear Filters',
                  onClick: () => {
                    setCheckOkFilter('all');
                    updateSearchParam({ node_id: null });
                  },
                }}
              />
            }
            pagination={{
              mode: 'window-cap',
              showingCount: filteredChecks.length,
              cap: checkLimit,
              label: 'IP checks',
            }}
          />
        </div>
      ) : null}

      {/* Tab 2: Staged IP Rotations */}
      {activeTab === 'rotations' ? (
        <div
          role="tabpanel"
          id="ip-panel-rotations"
          aria-labelledby="ip-tab-rotations"
          className="flex flex-col gap-4"
        >
          {selectedRotation ? (
            <RotationStepper
              key={selectedRotation.id}
              rotation={selectedRotation}
              onMutated={() => void rotationsQuery.refetch()}
            />
          ) : null}

          <DataTable
            title="IP Rotations History"
            rows={filteredRotations}
            columns={rotationColumns}
            getRowKey={(r) => r.id}
            loading={rotationsQuery.isLoading}
            error={rotationsQuery.isError ? extractApiError(rotationsQuery.error).message : null}
            onRetry={() => void rotationsQuery.refetch()}
            isFiltered={Boolean(nodeIdFilter) || rotationStateFilter !== 'all'}
            onRowClick={(r) => updateSearchParam({ tab: 'rotations', rotation: String(r.id) })}
            toolbar={
              <div className="flex flex-wrap items-center gap-2">
                <label className="sr-only" htmlFor="rotations-node-filter">
                  Filter rotations by node
                </label>
                <Select
                  id="rotations-node-filter"
                  aria-label="Filter rotations by node"
                  value={nodeIdFilter ? String(nodeIdFilter) : ''}
                  onChange={(e) =>
                    updateSearchParam({
                      node_id: e.target.value || null,
                    })
                  }
                  className="w-auto min-w-[140px]"
                >
                  <option value="">All nodes</option>
                  {allNodes.map((n) => (
                    <option key={n.id} value={String(n.id)}>
                      {n.name}
                    </option>
                  ))}
                </Select>

                <label className="sr-only" htmlFor="rotations-state-filter">
                  Filter rotations by state
                </label>
                <Select
                  id="rotations-state-filter"
                  aria-label="Filter rotations by state"
                  value={rotationStateFilter}
                  onChange={(e) => setRotationStateFilter(e.target.value as 'all' | IPRotationState)}
                  className="w-auto min-w-[140px]"
                >
                  <option value="all">All states</option>
                  {IP_ROTATION_STATES.map((st) => (
                    <option key={st} value={st}>
                      {st}
                    </option>
                  ))}
                </Select>

                <label className="sr-only" htmlFor="rotations-limit-select">
                  Rotations window size
                </label>
                <Select
                  id="rotations-limit-select"
                  aria-label="Rotations window size"
                  value={String(rotationLimit)}
                  onChange={(e) => updateSearchParam({ rotation_limit: e.target.value })}
                  className="w-auto min-w-[125px]"
                >
                  {ROTATION_LIMIT_OPTIONS.map((cap) => (
                    <option key={cap} value={String(cap)}>
                      Window: {cap}
                    </option>
                  ))}
                </Select>
              </div>
            }
            emptyState={
              <EmptyState
                icon={<Refresh size={20} />}
                title="No staged IP rotations"
                description="Plan a fail-closed staged IP rotation to safely test pre-cutover gates, DNS updates, and reachability probes."
                primaryAction={{
                  label: '+ Plan Staged Rotation',
                  onClick: () => setPlanModalOpen(true),
                }}
              />
            }
            filteredEmptyState={
              <EmptyState
                icon={<Refresh size={20} />}
                title="No matching IP rotations"
                description="Adjust your node or state filters."
                primaryAction={{
                  label: 'Clear Filters',
                  onClick: () => {
                    setRotationStateFilter('all');
                    updateSearchParam({ node_id: null });
                  },
                }}
              />
            }
            pagination={{
              mode: 'window-cap',
              showingCount: filteredRotations.length,
              cap: rotationLimit,
              label: 'IP rotations',
            }}
          />
        </div>
      ) : null}

      <PlanRotationModal
        open={planModalOpen}
        onOpenChange={setPlanModalOpen}
        nodes={allNodes}
        initialNodeId={nodeIdFilter ?? null}
        onPlanned={(created) => {
          updateSearchParam({ tab: 'rotations', rotation: String(created.id) });
        }}
      />

      <OneClickRotateModal
        open={oneClickModalOpen}
        onOpenChange={setOneClickModalOpen}
        nodes={allNodes}
        initialNodeId={nodeIdFilter ?? null}
      />
    </div>
  );
}
