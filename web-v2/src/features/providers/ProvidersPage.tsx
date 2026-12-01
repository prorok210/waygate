import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { nodesApi, providersApi, queryKeys } from '../../api/queries';
import type { NodeDTO, ProviderCategory, ProviderDTO, ProviderDescriptorDTO } from '../../api/types';
import { NavProviders, Plus, Rollback } from '../../components/icons';
import {
  Button,
  ConfirmDialog,
  DataTable,
  EmptyState,
  StatusBadge,
  TwoLineEntityCell,
  useToast,
} from '../../components/ui';
import type { BlockingItemLink, DataTableColumn } from '../../components/ui';
import { InfraSubContext } from '../nodes/InfraSubContext';
import { formatUtcTimestamp } from '../nodes/nodeValidation';
import { AddProviderDrawer } from './AddProviderDrawer';
import { RotateProviderCredentialsDrawer } from './RotateProviderCredentialsDrawer';

export function ProvidersPage() {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [categoryFilter, setCategoryFilter] = useState<'all' | ProviderCategory>('all');
  const [addOpen, setAddOpen] = useState(false);
  const [rotateTarget, setRotateTarget] = useState<ProviderDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<ProviderDTO | null>(null);
  const [conflictDialog, setConflictDialog] = useState<{
    title: string;
    description: string;
    blockingItems: BlockingItemLink[];
  } | null>(null);

  const providersQuery = useQuery({
    queryKey: queryKeys.providers.list(),
    queryFn: () => providersApi.list(),
  });

  const catalogQuery = useQuery({
    queryKey: queryKeys.providers.catalog(),
    queryFn: () => providersApi.catalog(),
  });

  const nodesQuery = useQuery({
    queryKey: queryKeys.nodes.list(undefined),
    queryFn: () => nodesApi.list(),
  });

  const descriptorByKind = useMemo(() => {
    const map = new Map<string, ProviderDescriptorDTO>();
    for (const d of catalogQuery.data?.items ?? []) {
      map.set(d.kind, d);
    }
    return map;
  }, [catalogQuery.data]);

  const boundNodesByProvider = useMemo(() => {
    const map = new Map<number, NodeDTO[]>();
    for (const node of nodesQuery.data?.items ?? []) {
      if (node.ip_provider_id !== null) {
        const list = map.get(node.ip_provider_id) ?? [];
        list.push(node);
        map.set(node.ip_provider_id, list);
      }
      if (node.dns_provider_id !== null && node.dns_provider_id !== node.ip_provider_id) {
        const list = map.get(node.dns_provider_id) ?? [];
        list.push(node);
        map.set(node.dns_provider_id, list);
      }
    }
    return map;
  }, [nodesQuery.data]);

  const deleteMutation = useMutation({
    mutationFn: (provider: ProviderDTO) => providersApi.remove(provider.id),
    onSuccess: (_, provider) => {
      setDeleteTarget(null);
      void queryClient.invalidateQueries({ queryKey: queryKeys.providers.list() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      toast({
        severity: 'success',
        title: `Provider ${provider.name} deleted`,
      });
    },
    onError: (err, provider) => {
      setDeleteTarget(null);
      if (err instanceof ApiError && err.status === 409) {
        const bound = boundNodesByProvider.get(provider.id) ?? [];
        setConflictDialog({
          title: 'Cannot Delete Provider · 409 Conflict',
          description: err.error,
          blockingItems: bound.map((n) => ({ label: n.name, to: `/nodes/${n.id}` })),
        });
        return;
      }
      toast({
        severity: 'error',
        title: 'Delete failed',
        description: err instanceof Error ? err.message : 'Unable to delete provider.',
      });
    },
  });

  const allProviders = useMemo(() => providersQuery.data?.items ?? [], [providersQuery.data]);
  const filteredProviders = useMemo(() => {
    if (categoryFilter === 'all') return allProviders;
    return allProviders.filter((p) => p.category === categoryFilter);
  }, [allProviders, categoryFilter]);

  const columns: DataTableColumn<ProviderDTO>[] = [
    {
      key: 'name',
      header: 'Provider',
      stickyFirst: true,
      renderCell: (prov) => {
        const desc = descriptorByKind.get(prov.kind);
        return (
          <TwoLineEntityCell
            title={prov.name}
            subtitle={`${desc?.display_name ?? prov.kind} · ${prov.category.toUpperCase()}`}
          />
        );
      },
    },
    {
      key: 'category',
      header: 'Category / Source',
      renderCell: (prov) => {
        const desc = descriptorByKind.get(prov.kind);
        return (
          <div className="flex flex-wrap items-center gap-1.5">
            <StatusBadge
              tone={prov.category === 'vm' ? 'teal' : 'violet'}
              label={prov.category === 'vm' ? 'VM / IP' : 'DNS'}
              size="sm"
            />
            {desc?.source === 'plugin' ? <StatusBadge tone="info" label="Plugin" size="sm" /> : null}
          </div>
        );
      },
    },
    {
      key: 'configured_keys',
      header: 'Configured Keys',
      renderCell: (prov) =>
        prov.configured_keys.length === 0 ? (
          <span className="type-meta text-[#8B8FA3]">None</span>
        ) : (
          <div className="flex flex-wrap gap-1.5">
            {prov.configured_keys.map((key) => (
              <span
                key={key}
                translate="no"
                className="type-mono-sm rounded-[8px] border border-white/10 bg-[#0D0D14] px-2 py-0.5 text-[#A5B4FC]"
              >
                {key}
              </span>
            ))}
          </div>
        ),
    },
    {
      key: 'bound_nodes',
      header: 'Bound Nodes',
      renderCell: (prov) => {
        const bound = boundNodesByProvider.get(prov.id) ?? [];
        return (
          <div className="flex flex-col gap-0.5">
            <span className="type-mono-sm text-[#F8FAFC]">{bound.length} node(s)</span>
            {bound.length > 0 ? (
              <span translate="no" className="type-mono-sm text-[#8B8FA3]">
                {bound.map((n) => n.name).join(', ')}
              </span>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'updated',
      header: 'Updated',
      renderCell: (prov) => (
        <span className="type-mono-sm text-[#A0A4B8]">{formatUtcTimestamp(prov.updated_at)}</span>
      ),
    },
    {
      key: 'actions',
      header: 'Actions',
      align: 'right',
      stickyLast: true,
      renderCell: (prov) => (
        <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
          <Button
            variant="secondary"
            size="sm"
            leftIcon={<Rollback size={12} />}
            onClick={() => setRotateTarget(prov)}
          >
            Rotate Credentials
          </Button>
          <Button variant="danger-outline" size="sm" onClick={() => setDeleteTarget(prov)}>
            Delete
          </Button>
        </div>
      ),
    },
  ];

  const deleteBoundNodes = deleteTarget ? (boundNodesByProvider.get(deleteTarget.id) ?? []) : [];

  return (
    <div className="flex flex-col gap-5">
      <InfraSubContext
        active="providers"
        breadcrumbs={[{ label: 'Infrastructure' }, { label: 'Providers' }]}
        title="Cloud & DNS Providers"
        freshness={`${allProviders.length} configured`}
        actions={
          <Button variant="primary" size="md" leftIcon={<Plus size={16} />} onClick={() => setAddOpen(true)}>
            Add Provider
          </Button>
        }
      />

      <DataTable
        title="Configured Providers"
        columns={columns}
        rows={filteredProviders}
        getRowKey={(p) => p.id}
        loading={providersQuery.isLoading}
        error={providersQuery.error instanceof Error ? providersQuery.error.message : null}
        onRetry={() => void providersQuery.refetch()}
        isFiltered={categoryFilter !== 'all'}
        toolbar={
          <div
            role="group"
            aria-label="Filter providers by category"
            className="inline-flex items-center gap-1 rounded-full border border-white/8 bg-[#0D0D14] p-1"
          >
            {(
              [
                { id: 'all', label: `All (${allProviders.length})` },
                { id: 'vm', label: `VM / IP (${allProviders.filter((p) => p.category === 'vm').length})` },
                { id: 'dns', label: `DNS (${allProviders.filter((p) => p.category === 'dns').length})` },
              ] as const
            ).map((pill) => (
              <button
                key={pill.id}
                type="button"
                aria-pressed={categoryFilter === pill.id}
                onClick={() => setCategoryFilter(pill.id)}
                className={
                  categoryFilter === pill.id
                    ? 'waygate-pill-active h-7 rounded-full border border-[#9D86FF]/35 px-3 text-[0.75rem] font-medium text-[#F8FAFC]'
                    : 'h-7 rounded-full px-3 text-[0.75rem] font-medium text-[#A0A4B8] hover:text-[#F8FAFC]'
                }
              >
                {pill.label}
              </button>
            ))}
          </div>
        }
        emptyState={
          <EmptyState
            icon={<NavProviders size={20} />}
            title="No cloud or DNS providers configured"
            description="Add a Hetzner Cloud, Sprintbox, Cloudflare DNS, manual, or plugin provider to automate IP rotation and DNS cutovers."
            primaryAction={{
              label: 'Add Provider',
              leftIcon: <Plus size={16} />,
              onClick: () => setAddOpen(true),
            }}
          />
        }
        filteredEmptyState={
          <EmptyState
            icon={<NavProviders size={20} />}
            title="No providers in this category"
            description="Switch category filters or add a new provider."
            secondaryAction={{
              label: 'Show All',
              onClick: () => setCategoryFilter('all'),
            }}
          />
        }
      />

      <AddProviderDrawer open={addOpen} onOpenChange={setAddOpen} />

      <RotateProviderCredentialsDrawer provider={rotateTarget} onClose={() => setRotateTarget(null)} />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(next) => {
          if (!next) setDeleteTarget(null);
        }}
        variant="destructive"
        title={deleteTarget ? `Delete provider ${deleteTarget.name}?` : 'Delete provider'}
        description={
          deleteBoundNodes.length > 0
            ? `Deleting this provider will unbind ${deleteBoundNodes.length} node(s) (ip_provider_id / dns_provider_id set to Unbound / NULL): ${deleteBoundNodes
                .map((n) => n.name)
                .join(', ')}. Consider using Rotate Credentials instead for zero-downtime replacement.`
            : 'Permanently removes this provider and its encrypted credentials.'
        }
        confirmLabel="Delete Provider"
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (deleteTarget) deleteMutation.mutate(deleteTarget);
        }}
      />

      <ConfirmDialog
        open={Boolean(conflictDialog)}
        onOpenChange={(next) => {
          if (!next) setConflictDialog(null);
        }}
        variant="conflict-409"
        title={conflictDialog?.title ?? 'Conflict'}
        description={conflictDialog?.description ?? ''}
        blockingItems={conflictDialog?.blockingItems}
        confirmLabel="Close"
      />
    </div>
  );
}
