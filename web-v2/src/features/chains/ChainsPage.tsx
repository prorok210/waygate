import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useSearchParams } from 'react-router-dom';
import { ApiError } from '../../api/client';
import { chainsApi, gatewaysApi, nodesApi, queryKeys, subscriptionsApi } from '../../api/queries';
import type { ChainDTO, ChainProbeResultDTO, GatewayDTO, NodeDTO } from '../../api/types';
import { CoreHaproxy, CoreXray, GatewayHex, NavChains, Plus, Probe, Search } from '../../components/icons';
import type { DataTableColumn } from '../../components/ui';
import {
  Button,
  ConfirmDialog,
  DataTable,
  EmptyState,
  InlineAlertBanner,
  Skeleton,
  StatusBadge,
  SubHeaderStrip,
  TextInput,
  TwoLineEntityCell,
  useToast,
} from '../../components/ui';
import { cn } from '../../lib/cn';
import { ChainProbeTable } from './ChainProbeTable';
import { CreateChainModal } from './CreateChainModal';
import { analyzeChainDTO, getNodeCoreType } from './graphValidation';
import { TransitPatchbay } from './TransitPatchbay';

type StatusFilter = 'all' | 'enabled' | 'disabled';

function formatFreshnessTime(timestampMs: number | undefined): string {
  const date = timestampMs ? new Date(timestampMs) : new Date();
  const hh = String(date.getUTCHours()).padStart(2, '0');
  const mm = String(date.getUTCMinutes()).padStart(2, '0');
  const ss = String(date.getUTCSeconds()).padStart(2, '0');
  return `${hh}:${mm}:${ss} UTC`;
}

function getChainCoreBadges(
  chain: ChainDTO,
  nodesById: ReadonlyMap<number, NodeDTO>,
): Array<'haproxy' | 'xray' | 'gateway'> {
  const seen = new Set<'haproxy' | 'xray' | 'gateway'>();
  const sorted = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);

  for (const hop of sorted) {
    if (hop.kind === 'gateway') {
      seen.add('gateway');
    } else if (hop.node_id !== null) {
      const node = nodesById.get(hop.node_id);
      seen.add(getNodeCoreType(node));
    }
  }
  return Array.from(seen);
}

function computeTotalProbeRtt(result: ChainProbeResultDTO): number {
  if (result.gateway_probe && result.gateway_probe.rtt_ms > 0) {
    return result.gateway_probe.rtt_ms;
  }
  return result.hops.reduce((acc, hop) => acc + (hop.rtt_ms > 0 ? hop.rtt_ms : 0), 0);
}

function formatEgressLabel(chain: ChainDTO, gatewaysById: ReadonlyMap<number, GatewayDTO>): string {
  if (chain.egress_mode === 'blackhole') return 'Blackhole';
  if (chain.egress_mode === 'gateway') {
    const gw = chain.gateway_id !== null ? gatewaysById.get(chain.gateway_id) : undefined;
    return gw ? `Gateway (${gw.name})` : `Gateway (#${chain.gateway_id ?? '?'})`;
  }
  return 'Direct';
}

export function ChainsPage() {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const [searchParams, setSearchParams] = useSearchParams();

  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [searchQuery, setSearchQuery] = useState('');
  const [modalOpen, setModalOpen] = useState(false);
  const [editingChain, setEditingChain] = useState<ChainDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<ChainDTO | null>(null);
  const [deleteError, setDeleteError] = useState<{ code: string; message: string } | null>(null);
  const [probeResultsByChainId, setProbeResultsByChainId] = useState<Record<number, ChainProbeResultDTO>>({});
  const [probeErrorByChainId, setProbeErrorByChainId] = useState<
    Record<number, { code?: string; message: string }>
  >({});
  const [probingChainIds, setProbingChainIds] = useState<ReadonlySet<number>>(() => new Set());
  const inFlightProbesRef = useRef<Set<number>>(new Set());
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const chainsQuery = useQuery({
    queryKey: queryKeys.chains.all(),
    queryFn: () => chainsApi.list(),
  });

  const nodesQuery = useQuery({
    queryKey: queryKeys.nodes.all(),
    queryFn: () => nodesApi.list(),
  });

  const gatewaysQuery = useQuery({
    queryKey: queryKeys.gateways.all(),
    queryFn: () => gatewaysApi.list(),
  });

  const subsQuery = useQuery({
    queryKey: queryKeys.subscriptions.list(),
    queryFn: () => subscriptionsApi.list(),
  });

  const chains = useMemo(() => chainsQuery.data?.items ?? [], [chainsQuery.data]);
  const nodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data]);
  const gateways = useMemo(() => gatewaysQuery.data?.items ?? [], [gatewaysQuery.data]);
  const subscriptions = useMemo(() => subsQuery.data?.items ?? [], [subsQuery.data]);

  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const gatewaysById = useMemo(() => new Map(gateways.map((g) => [g.id, g])), [gateways]);

  const subCountByChainId = useMemo(() => {
    const counts = new Map<number, number>();
    for (const sub of subscriptions) {
      for (const cid of sub.chain_ids) {
        counts.set(cid, (counts.get(cid) ?? 0) + 1);
      }
    }
    return counts;
  }, [subscriptions]);

  const rawSelectedParam = searchParams.get('chain');
  const parsedParamId =
    rawSelectedParam !== null && /^\d+$/.test(rawSelectedParam)
      ? Number.parseInt(rawSelectedParam, 10)
      : null;

  const selectedChain = useMemo(() => {
    if (chains.length === 0) return null;
    if (parsedParamId !== null) {
      return chains.find((c) => c.id === parsedParamId) ?? null;
    }
    return chains[0] ?? null;
  }, [chains, parsedParamId]);

  const unknownChainRequested =
    !chainsQuery.isPending &&
    !chainsQuery.isError &&
    rawSelectedParam !== null &&
    rawSelectedParam !== '' &&
    selectedChain === null;

  const selectChain = (chainId: number) => {
    const next = new URLSearchParams(searchParams);
    next.set('chain', String(chainId));
    setSearchParams(next, { replace: false });
  };

  const runProbe = useCallback(
    async ({ chainId, probeUrl }: { chainId: number; probeUrl?: string }) => {
      if (inFlightProbesRef.current.has(chainId)) return;
      inFlightProbesRef.current.add(chainId);
      setProbingChainIds((prev) => {
        const next = new Set(prev);
        next.add(chainId);
        return next;
      });

      try {
        const result = await chainsApi.probe(chainId, probeUrl ? { probe_url: probeUrl } : undefined);
        if (!mountedRef.current) return;
        setProbeResultsByChainId((prev) => ({ ...prev, [chainId]: result }));
        setProbeErrorByChainId((prev) => {
          if (!(chainId in prev)) return prev;
          const copy = { ...prev };
          delete copy[chainId];
          return copy;
        });
        toast({
          severity: result.ok ? 'success' : 'warning',
          title: result.ok
            ? `Probe passed (${computeTotalProbeRtt(result)} ms)`
            : 'Probe reported hop failures',
          description: result.gateway_probe?.egress_ip
            ? `Egress IP: ${result.gateway_probe.egress_ip}`
            : result.error || undefined,
        });
      } catch (err) {
        if (!mountedRef.current) return;
        const payload =
          err instanceof ApiError
            ? { code: err.code, message: err.error }
            : { message: err instanceof Error ? err.message : 'Probe request failed.' };
        setProbeErrorByChainId((prev) => ({
          ...prev,
          [chainId]: payload,
        }));
        toast({
          severity: 'error',
          title: 'Chain probe failed',
          description: payload.message,
        });
      } finally {
        inFlightProbesRef.current.delete(chainId);
        if (mountedRef.current) {
          setProbingChainIds((prev) => {
            if (!prev.has(chainId)) return prev;
            const next = new Set(prev);
            next.delete(chainId);
            return next;
          });
        }
      }
    },
    [toast],
  );

  const deleteMutation = useMutation({
    mutationFn: (chainId: number) => chainsApi.remove(chainId),
    onSuccess: (_res, deletedId) => {
      setDeleteError(null);
      setDeleteTarget(null);
      void queryClient.invalidateQueries({ queryKey: queryKeys.chains.all() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.subscriptions.list() });

      if (parsedParamId === deletedId) {
        const remaining = chains.filter((c) => c.id !== deletedId);
        const next = new URLSearchParams(searchParams);
        if (remaining[0]) {
          next.set('chain', String(remaining[0].id));
        } else {
          next.delete('chain');
        }
        setSearchParams(next, { replace: true });
      }

      toast({
        severity: 'success',
        title: 'Chain deleted',
        description: 'Cluster nodes reconciled and subscription bindings updated.',
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setDeleteError({
          code: err.code,
          message:
            err.status === 502 || err.code === 'reconcile_failed'
              ? `${err.error} — Rollback status enforced so cluster state remains consistent.`
              : err.error,
        });
      } else {
        setDeleteError({
          code: 'delete_failed',
          message: err instanceof Error ? err.message : 'Failed to delete chain.',
        });
      }
      setDeleteTarget(null);
    },
  });

  const enabledCount = useMemo(() => chains.filter((c) => c.enabled).length, [chains]);
  const disabledCount = chains.length - enabledCount;

  const filteredChains = useMemo(() => {
    const query = searchQuery.trim().toLowerCase();
    return chains.filter((chain) => {
      if (statusFilter === 'enabled' && !chain.enabled) return false;
      if (statusFilter === 'disabled' && chain.enabled) return false;
      if (!query) return true;

      const egressLabel = formatEgressLabel(chain, gatewaysById).toLowerCase();
      return (
        chain.name.toLowerCase().includes(query) ||
        chain.label.toLowerCase().includes(query) ||
        egressLabel.includes(query)
      );
    });
  }, [chains, statusFilter, searchQuery, gatewaysById]);

  const selectedAnalysis = useMemo(() => {
    if (!selectedChain) return null;
    return analyzeChainDTO(selectedChain, {
      nodes,
      gateways,
      existingChains: chains,
      editingChainId: selectedChain.id,
    });
  }, [selectedChain, nodes, gateways, chains]);

  const selectedProbeResult = selectedChain ? (probeResultsByChainId[selectedChain.id] ?? null) : null;
  const selectedProbeError = selectedChain ? (probeErrorByChainId[selectedChain.id] ?? null) : null;

  const columns: DataTableColumn<ChainDTO>[] = [
    {
      key: 'name',
      header: 'CHAIN NAME',
      renderCell: (chain) => {
        const isSelected = selectedChain?.id === chain.id;
        return (
          <div className="flex min-w-0 items-center gap-2">
            {isSelected ? (
              <span aria-hidden="true" className="h-5 w-[3px] shrink-0 rounded-full bg-[#9D86FF]" />
            ) : null}
            <TwoLineEntityCell
              title={chain.name}
              subtitle={chain.label || 'No display label'}
              className="max-w-[150px] xl:max-w-none"
            />
          </div>
        );
      },
    },
    {
      key: 'status',
      header: 'STATUS',
      renderCell: (chain) => (
        <StatusBadge
          variant={chain.enabled ? 'active' : 'disabled'}
          label={chain.enabled ? 'Enabled' : 'Disabled'}
          size="sm"
        />
      ),
    },
    {
      key: 'hops',
      header: 'HOPS',
      renderCell: (chain) => (
        <span translate="no" className="type-mono-sm text-[#F8FAFC] xl:whitespace-nowrap">
          {chain.hops.length} {chain.hops.length === 1 ? 'hop' : 'hops'} ·{' '}
          {chain.entry_port > 0 ? `:${chain.entry_port}` : ':Auto'}
        </span>
      ),
    },
    {
      key: 'cores',
      header: 'CORES',
      renderCell: (chain) => {
        const badges = getChainCoreBadges(chain, nodesById);
        return (
          <div className="flex flex-wrap items-center gap-1.5">
            {badges.map((kind) => {
              if (kind === 'haproxy') {
                return (
                  <StatusBadge
                    key="haproxy"
                    tone="orchid"
                    icon={<CoreHaproxy size={14} />}
                    label="haproxy"
                    size="sm"
                  />
                );
              }
              if (kind === 'xray') {
                return (
                  <StatusBadge key="xray" tone="teal" icon={<CoreXray size={14} />} label="xray" size="sm" />
                );
              }
              return (
                <StatusBadge
                  key="gateway"
                  tone="violet"
                  icon={<GatewayHex size={14} />}
                  label="gateway"
                  size="sm"
                />
              );
            })}
          </div>
        );
      },
    },
    {
      key: 'egress',
      header: 'EGRESS',
      renderCell: (chain) => {
        const label = formatEgressLabel(chain, gatewaysById);
        return (
          <span
            translate="no"
            title={label}
            className="type-table block max-w-[125px] truncate text-[#F8FAFC] xl:max-w-none xl:whitespace-nowrap"
          >
            {label}
          </span>
        );
      },
    },
    {
      key: 'last_probe',
      header: 'LAST PROBE',
      renderCell: (chain) => {
        const cached = probeResultsByChainId[chain.id];
        if (!cached) {
          return <span className="type-mono-sm whitespace-nowrap text-[#8B8FA3]">Not Probed</span>;
        }
        if (cached.ok) {
          return (
            <span className="type-mono-sm whitespace-nowrap text-[#34D399]">
              {computeTotalProbeRtt(cached)} ms ✓
            </span>
          );
        }
        return <span className="type-mono-sm whitespace-nowrap text-[#F87171]">Failed ✗</span>;
      },
    },
    {
      key: 'subs',
      header: 'SUBS',
      align: 'right',
      renderCell: (chain) => (
        <span className="type-mono-sm text-[#F8FAFC]">
          {subsQuery.isError ? '—' : (subCountByChainId.get(chain.id) ?? 0)}
        </span>
      ),
    },
    {
      key: 'actions',
      header: 'ACTIONS',
      align: 'right',
      renderCell: (chain) => (
        <div
          className="flex flex-wrap items-center justify-end gap-1 xl:flex-nowrap xl:gap-1.5"
          onClick={(e) => e.stopPropagation()}
        >
          <Button
            variant="secondary"
            size="sm"
            loading={probingChainIds.has(chain.id)}
            onClick={() => {
              selectChain(chain.id);
              void runProbe({ chainId: chain.id });
            }}
          >
            Probe
          </Button>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setEditingChain(chain);
              setModalOpen(true);
            }}
          >
            Edit
          </Button>
          <Button
            variant="danger-outline"
            size="sm"
            onClick={() => {
              setDeleteError(null);
              setDeleteTarget(chain);
            }}
          >
            Delete
          </Button>
        </div>
      ),
    },
  ];

  const isFiltered = statusFilter !== 'all' || searchQuery.trim() !== '';

  const inventoryToolbar = (
    <div className="flex w-full flex-wrap items-center justify-between gap-3 md:w-auto">
      <div
        role="group"
        aria-label="Filter chains by status"
        className="inline-flex items-center gap-1 rounded-full border border-white/8 bg-[#0E0E15] p-1"
      >
        {(
          [
            { key: 'all', label: `All (${chains.length})` },
            { key: 'enabled', label: `Enabled (${enabledCount})` },
            { key: 'disabled', label: `Disabled (${disabledCount})` },
          ] as const
        ).map((pill) => {
          const active = statusFilter === pill.key;
          return (
            <button
              key={pill.key}
              type="button"
              aria-pressed={active}
              onClick={() => setStatusFilter(pill.key)}
              className={cn(
                'inline-flex h-7 items-center rounded-full px-3 text-[0.75rem] font-medium whitespace-nowrap transition-[background-color,color] duration-150 ease-out',
                active
                  ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                  : 'border border-transparent text-[#A0A4B8] hover:text-[#F8FAFC]',
              )}
            >
              {pill.label}
            </button>
          );
        })}
      </div>

      <div className="relative w-full sm:w-[260px]">
        <span
          aria-hidden="true"
          className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-[#8B8FA3]"
        >
          <Search size={14} />
        </span>
        <TextInput
          value={searchQuery}
          onChange={(e) => setSearchQuery(e.target.value)}
          placeholder="Filter chains by name or egress..."
          aria-label="Filter chains"
          className="pl-8"
        />
      </div>
    </div>
  );

  const openCreateModal = () => {
    setEditingChain(null);
    setModalOpen(true);
  };

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[{ label: 'Chains' }, { label: 'Inventory & Topology' }]}
        title="Chains"
        freshness={`Updated ${formatFreshnessTime(chainsQuery.dataUpdatedAt)} · ${chains.length} configured ${chains.length === 1 ? 'chain' : 'chains'} · Reverse-topological egress-first reconcile`}
        actions={
          <>
            <Button
              variant="secondary"
              size="md"
              disabled={!selectedChain}
              loading={selectedChain !== null && probingChainIds.has(selectedChain.id)}
              leftIcon={<Probe size={16} />}
              onClick={() => {
                if (selectedChain) {
                  void runProbe({ chainId: selectedChain.id });
                }
              }}
            >
              Probe Selected
            </Button>
            <Button variant="primary" size="md" leftIcon={<Plus size={16} />} onClick={openCreateModal}>
              Create Chain
            </Button>
          </>
        }
      />

      {deleteError ? (
        <InlineAlertBanner severity="error" code={deleteError.code} message={deleteError.message} />
      ) : null}

      {unknownChainRequested
        ? (() => {
            const firstChain = chains[0];
            return (
              <InlineAlertBanner
                severity="warning"
                code="not_found"
                message={`Chain #${rawSelectedParam} was not found in the cluster inventory.`}
                action={
                  firstChain
                    ? {
                        label: 'Select First Chain',
                        onClick: () => selectChain(firstChain.id),
                      }
                    : undefined
                }
              />
            );
          })()
        : null}

      <DataTable
        title={`Configured Chains (${chains.length})`}
        columns={columns}
        rows={filteredChains}
        getRowKey={(row) => row.id}
        variant="pill-list"
        loading={chainsQuery.isLoading}
        error={
          chainsQuery.isError
            ? chainsQuery.error instanceof Error
              ? chainsQuery.error.message
              : 'Failed to load chains.'
            : null
        }
        onRetry={() => {
          void chainsQuery.refetch();
        }}
        toolbar={inventoryToolbar}
        isFiltered={isFiltered}
        onRowClick={(row) => selectChain(row.id)}
        emptyState={
          <EmptyState
            icon={<NavChains size={20} />}
            title="No routing chains configured"
            description="Compose a 1–16 hop transit chain across managed nodes and external gateways with fail-closed reverse-topological reconcile."
            primaryAction={{
              label: 'Create Chain',
              leftIcon: <Plus size={16} />,
              onClick: openCreateModal,
            }}
          />
        }
        filteredEmptyState={
          <EmptyState
            icon={<Search size={20} />}
            title="No matching chains"
            description="Adjust the status filter or search query to view configured chains."
            secondaryAction={{
              label: 'Clear Filters',
              onClick: () => {
                setStatusFilter('all');
                setSearchQuery('');
              },
            }}
          />
        }
      />

      {chainsQuery.isLoading ? (
        <Skeleton variant="chart" />
      ) : selectedChain ? (
        <>
          <TransitPatchbay
            chain={selectedChain}
            nodes={nodes}
            gateways={gateways}
            probeResult={selectedProbeResult}
            analysis={selectedAnalysis ?? undefined}
            animatePulse={probingChainIds.has(selectedChain.id)}
            onInspect={() => {
              setEditingChain(selectedChain);
              setModalOpen(true);
            }}
          />

          {selectedAnalysis ? (
            <InlineAlertBanner
              severity={selectedAnalysis.hasErrors ? 'error' : selectedChain.enabled ? 'success' : 'warning'}
              message={selectedAnalysis.summary}
            />
          ) : null}

          <ChainProbeTable
            chain={selectedChain}
            nodes={nodes}
            gateways={gateways}
            probeResult={selectedProbeResult}
            probing={probingChainIds.has(selectedChain.id)}
            probeError={selectedProbeError}
            onProbe={(probeUrl) => {
              void runProbe({
                chainId: selectedChain.id,
                probeUrl,
              });
            }}
          />
        </>
      ) : null}

      <CreateChainModal
        open={modalOpen}
        onOpenChange={(next) => {
          setModalOpen(next);
          if (!next) {
            setEditingChain(null);
          }
        }}
        nodes={nodes}
        gateways={gateways}
        existingChains={chains}
        initialChain={editingChain}
        onSuccess={(saved) => {
          selectChain(saved.id);
        }}
      />

      <ConfirmDialog
        open={deleteTarget !== null}
        onOpenChange={(next) => {
          if (!next && !deleteMutation.isPending) {
            setDeleteTarget(null);
          }
        }}
        variant="destructive"
        title={deleteTarget ? `Delete chain "${deleteTarget.name}"?` : 'Delete chain?'}
        description={
          deleteTarget
            ? `Deleting "${deleteTarget.name}" will reconcile affected nodes in reverse topological order and unlink it from ${subCountByChainId.get(deleteTarget.id) ?? 0} bound subscriptions.`
            : ''
        }
        confirmLabel="Delete Chain"
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (deleteTarget) {
            deleteMutation.mutate(deleteTarget.id);
          }
        }}
      />
    </div>
  );
}
