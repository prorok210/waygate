import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { chainsApi, nodesApi, queryKeys } from '../../api/queries';
import type { ChainDTO, NodeDTO } from '../../api/types';
import { NavNodes, Plus, Refresh } from '../../components/icons';
import {
  Button,
  ConfirmDialog,
  DataTable,
  EmptyState,
  StatusBadge,
  TextInput,
  TwoLineEntityCell,
  useToast,
} from '../../components/ui';
import type { BlockingItemLink, DataTableColumn } from '../../components/ui';
import { AddNodeDrawer } from './AddNodeDrawer';
import { InfraSubContext } from './InfraSubContext';
import { formatUtcTimestamp, getNodeHealthDisplay } from './nodeValidation';

type EnabledFilter = 'all' | 'enabled' | 'disabled';

function findBlockingChainsForNode(chains: ChainDTO[], nodeId: number): BlockingItemLink[] {
  const matches: BlockingItemLink[] = [];
  for (const chain of chains) {
    const usesNode = chain.hops.some((hop) => hop.kind === 'node' && hop.node_id === nodeId);
    if (usesNode) {
      matches.push({
        label: `${chain.name} (${chain.enabled ? 'Enabled' : 'Disabled'})`,
        to: `/chains?chain=${chain.id}`,
      });
    }
  }
  return matches;
}

export function NodesInventoryPage() {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [filter, setFilter] = useState<EnabledFilter>('all');
  const [search, setSearch] = useState('');
  const [addOpen, setAddOpen] = useState(false);

  const [deleteTarget, setDeleteTarget] = useState<NodeDTO | null>(null);
  const [restartTarget, setRestartTarget] = useState<NodeDTO | null>(null);
  const [conflictDialog, setConflictDialog] = useState<{
    title: string;
    description: string;
    blockingItems: BlockingItemLink[];
  } | null>(null);

  const [pendingActionNodeId, setPendingActionNodeId] = useState<number | null>(null);

  const nodesQuery = useQuery({
    queryKey: queryKeys.nodes.list(undefined),
    queryFn: () => nodesApi.list(),
  });

  const chainsQuery = useQuery({
    queryKey: queryKeys.chains.all(),
    queryFn: () => chainsApi.list(),
  });

  const syncMutation = useMutation({
    mutationFn: (id: number) => nodesApi.sync(id),
    onMutate: (id) => setPendingActionNodeId(id),
    onSettled: () => setPendingActionNodeId(null),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      toast({
        severity: 'success',
        title: 'Node synced',
        description: `Applied hash ${res.config_hash.slice(0, 8)} on node #${res.node_id}.`,
      });
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: 'Sync failed',
        description: err instanceof Error ? err.message : 'Unable to sync node.',
      });
    },
  });

  const restartMutation = useMutation({
    mutationFn: (id: number) => nodesApi.restart(id),
    onMutate: (id) => setPendingActionNodeId(id),
    onSettled: () => setPendingActionNodeId(null),
    onSuccess: (res) => {
      setRestartTarget(null);
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      toast({
        severity: 'success',
        title: 'Core restarted',
        description: `Node #${res.node_id} running core ${res.xray_version || 'ok'}.`,
      });
    },
    onError: (err) => {
      setRestartTarget(null);
      toast({
        severity: 'error',
        title: 'Restart failed',
        description: err instanceof Error ? err.message : 'Unable to restart core.',
      });
    },
  });

  const toggleEnabledMutation = useMutation({
    mutationFn: ({ node, nextEnabled }: { node: NodeDTO; nextEnabled: boolean }) =>
      nodesApi.patch(node.id, { enabled: nextEnabled }),
    onMutate: ({ node }) => setPendingActionNodeId(node.id),
    onSettled: () => setPendingActionNodeId(null),
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      toast({
        severity: 'success',
        title: updated.enabled ? `Node ${updated.name} enabled` : `Node ${updated.name} disabled`,
      });
    },
    onError: (err, { node }) => {
      if (err instanceof ApiError && err.status === 409) {
        const blockingItems = findBlockingChainsForNode(chainsQuery.data?.items ?? [], node.id);
        setConflictDialog({
          title: `Cannot Disable ${node.name}`,
          description: err.error,
          blockingItems,
        });
        return;
      }
      toast({
        severity: 'error',
        title: 'Failed to update node state',
        description: err instanceof Error ? err.message : 'Request failed.',
      });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (node: NodeDTO) => nodesApi.remove(node.id),
    onSuccess: (_, node) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      setDeleteTarget(null);
      toast({
        severity: 'success',
        title: `Node ${node.name} deleted`,
      });
    },
    onError: (err, node) => {
      setDeleteTarget(null);
      if (err instanceof ApiError && err.status === 409) {
        const blockingItems = findBlockingChainsForNode(chainsQuery.data?.items ?? [], node.id);
        setConflictDialog({
          title: `Cannot Delete Node · 409 Conflict`,
          description: err.error,
          blockingItems,
        });
        return;
      }
      toast({
        severity: 'error',
        title: 'Delete failed',
        description: err instanceof Error ? err.message : 'Unable to delete node.',
      });
    },
  });

  const allNodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data]);
  const onlineCount = useMemo(
    () => allNodes.filter((n) => n.enabled && n.last_seen_at !== null && !n.last_error).length,
    [allNodes],
  );

  const filteredNodes = useMemo(() => {
    const q = search.trim().toLowerCase();
    return allNodes.filter((node) => {
      if (filter === 'enabled' && !node.enabled) return false;
      if (filter === 'disabled' && node.enabled) return false;
      if (!q) return true;
      return (
        node.name.toLowerCase().includes(q) ||
        node.public_ipv4.toLowerCase().includes(q) ||
        node.public_domain.toLowerCase().includes(q) ||
        node.agent_addr.toLowerCase().includes(q) ||
        node.wg_ip.toLowerCase().includes(q)
      );
    });
  }, [allNodes, filter, search]);

  const columns: DataTableColumn<NodeDTO>[] = [
    {
      key: 'name',
      header: 'Node',
      stickyFirst: true,
      renderCell: (node) => (
        <TwoLineEntityCell
          title={node.name}
          subtitle={node.public_domain || node.public_ipv4 || node.agent_addr}
          to={`/nodes/${node.id}`}
        />
      ),
    },
    {
      key: 'core',
      header: 'Core',
      renderCell: (node) => (
        <StatusBadge variant={node.core_type === 'haproxy' ? 'haproxy' : 'xray'} size="sm" />
      ),
    },
    {
      key: 'endpoints',
      header: 'Endpoints',
      renderCell: (node) => (
        <div className="flex flex-col gap-0.5">
          <span translate="no" className="type-mono-sm text-[#F8FAFC]">
            {node.public_ipv4 || '—'}
          </span>
          <span translate="no" className="type-mono-sm text-[#8B8FA3]">
            mTLS {node.agent_addr}
          </span>
        </div>
      ),
    },
    {
      key: 'health',
      header: 'Health',
      renderCell: (node) => {
        const health = getNodeHealthDisplay(node);
        return (
          <div className="flex flex-col items-start gap-1">
            <StatusBadge tone={health.tone} label={health.label} size="sm" />
            {node.last_seen_at ? (
              <span className="type-mono-sm text-[#8B8FA3]">{formatUtcTimestamp(node.last_seen_at)}</span>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'mode',
      header: 'Config / Transport',
      renderCell: (node) => (
        <div className="flex flex-col gap-0.5">
          <span translate="no" className="type-mono-sm text-[#F8FAFC]">
            {node.config_mode ?? 'managed'}
          </span>
          <span translate="no" className="type-mono-sm text-[#8B8FA3]">
            {node.core_type === 'haproxy' ? 'passthrough' : node.client_transport}
          </span>
        </div>
      ),
    },
    {
      key: 'actions',
      header: 'Actions',
      align: 'right',
      stickyLast: true,
      renderCell: (node) => {
        const isBusy = pendingActionNodeId === node.id;
        return (
          <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
            <Button
              variant="secondary"
              size="sm"
              leftIcon={<Refresh size={12} />}
              disabled={!node.enabled || isBusy}
              onClick={() => syncMutation.mutate(node.id)}
            >
              Sync
            </Button>
            <Button
              variant="secondary"
              size="sm"
              disabled={!node.enabled || isBusy}
              onClick={() => setRestartTarget(node)}
            >
              Restart
            </Button>
            <Button
              variant="ghost"
              size="sm"
              disabled={isBusy}
              onClick={() => toggleEnabledMutation.mutate({ node, nextEnabled: !node.enabled })}
            >
              {node.enabled ? 'Disable' : 'Enable'}
            </Button>
            <Button variant="danger-outline" size="sm" onClick={() => setDeleteTarget(node)}>
              Delete
            </Button>
          </div>
        );
      },
    },
  ];

  const isFiltered = filter !== 'all' || search.trim().length > 0;

  return (
    <div className="flex flex-col gap-5">
      <InfraSubContext
        active="nodes"
        breadcrumbs={[{ label: 'Infrastructure' }, { label: 'Nodes' }]}
        title="Nodes"
        freshness={`${allNodes.length} registered · ${onlineCount} online`}
        actions={
          <Button variant="primary" size="md" leftIcon={<Plus size={16} />} onClick={() => setAddOpen(true)}>
            Add Node
          </Button>
        }
      />

      <DataTable
        title="Cluster Nodes"
        columns={columns}
        rows={filteredNodes}
        getRowKey={(n) => n.id}
        loading={nodesQuery.isLoading}
        error={nodesQuery.error instanceof Error ? nodesQuery.error.message : null}
        onRetry={() => void nodesQuery.refetch()}
        isFiltered={isFiltered}
        toolbar={
          <div className="flex flex-wrap items-center gap-2">
            <div
              role="group"
              aria-label="Filter nodes by status"
              className="inline-flex items-center gap-1 rounded-full border border-white/8 bg-[#0D0D14] p-1"
            >
              {(
                [
                  { id: 'all', label: `All (${allNodes.length})` },
                  { id: 'enabled', label: `Enabled (${allNodes.filter((n) => n.enabled).length})` },
                  { id: 'disabled', label: `Disabled (${allNodes.filter((n) => !n.enabled).length})` },
                ] as const
              ).map((pill) => (
                <button
                  key={pill.id}
                  type="button"
                  aria-pressed={filter === pill.id}
                  onClick={() => setFilter(pill.id)}
                  className={
                    filter === pill.id
                      ? 'waygate-pill-active h-7 rounded-full border border-[#9D86FF]/35 px-3 text-[0.75rem] font-medium text-[#F8FAFC]'
                      : 'h-7 rounded-full px-3 text-[0.75rem] font-medium text-[#A0A4B8] hover:text-[#F8FAFC]'
                  }
                >
                  {pill.label}
                </button>
              ))}
            </div>
            <TextInput
              aria-label="Search nodes"
              placeholder="Search name, IP, or mTLS addr..."
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              className="w-56"
            />
          </div>
        }
        emptyState={
          <EmptyState
            icon={<NavNodes size={20} />}
            title="No cluster nodes registered"
            description="Register your first Xray or HAProxy agent over WireGuard mTLS to deploy chains and collect telemetry."
            primaryAction={{
              label: 'Add Node',
              leftIcon: <Plus size={16} />,
              onClick: () => setAddOpen(true),
            }}
          />
        }
        filteredEmptyState={
          <EmptyState
            icon={<NavNodes size={20} />}
            title="No matching nodes"
            description="Adjust your search query or status filter to view registered nodes."
            secondaryAction={{
              label: 'Clear Filters',
              onClick: () => {
                setFilter('all');
                setSearch('');
              },
            }}
          />
        }
      />

      <AddNodeDrawer open={addOpen} onOpenChange={setAddOpen} />

      <ConfirmDialog
        open={Boolean(restartTarget)}
        onOpenChange={(next) => {
          if (!next) setRestartTarget(null);
        }}
        variant="destructive"
        title={restartTarget ? `Restart core on ${restartTarget.name}?` : 'Restart core'}
        description="This restarts the proxy core process on the node agent and briefly interrupts active connections."
        confirmLabel="Restart Core"
        loading={restartMutation.isPending}
        onConfirm={() => {
          if (restartTarget) {
            restartMutation.mutate(restartTarget.id);
          }
        }}
      />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(next) => {
          if (!next) setDeleteTarget(null);
        }}
        variant="destructive"
        title={deleteTarget ? `Delete node ${deleteTarget.name}?` : 'Delete node'}
        description="This permanently removes the node record and encrypted REALITY private key from the control plane."
        confirmLabel="Delete Node"
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (deleteTarget) {
            deleteMutation.mutate(deleteTarget);
          }
        }}
      />

      <ConfirmDialog
        open={Boolean(conflictDialog)}
        onOpenChange={(next) => {
          if (!next) setConflictDialog(null);
        }}
        variant="conflict-409"
        title={conflictDialog?.title ?? 'Operation Blocked'}
        description={conflictDialog?.description ?? ''}
        blockingItems={conflictDialog?.blockingItems}
        confirmLabel="Close"
      />
    </div>
  );
}
