import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { chainsApi, gatewaysApi, queryKeys } from '../../api/queries';
import type { ChainDTO, GatewayDTO, UpstreamProtocol } from '../../api/types';
import { GatewayHex, Plus, Probe } from '../../components/icons';
import {
  Button,
  ConfirmDialog,
  DataTable,
  EmptyState,
  IngressProtocolBadge,
  Select,
  StatusBadge,
  TextInput,
  TwoLineEntityCell,
  useToast,
} from '../../components/ui';
import type { BlockingItemLink, DataTableColumn } from '../../components/ui';
import { InfraSubContext } from '../nodes/InfraSubContext';
import { formatUtcTimestamp } from '../nodes/nodeValidation';
import { GatewayFormDrawer } from './GatewayFormDrawer';
import { GatewayProbeDialog } from './GatewayProbeDialog';

const PROTOCOLS: ReadonlyArray<UpstreamProtocol> = [
  'vless',
  'shadowsocks',
  'vmess',
  'trojan',
  'wireguard',
  'socks',
  'http',
];

function findBlockingChainsForGateway(chains: ChainDTO[], gatewayId: number): BlockingItemLink[] {
  const matches: BlockingItemLink[] = [];
  for (const chain of chains) {
    const usedAtChain = chain.gateway_id === gatewayId;
    const usedAtHop = chain.hops.some((h) => h.kind === 'gateway' && h.gateway_id === gatewayId);
    if (usedAtChain || usedAtHop) {
      matches.push({
        label: `${chain.name} (${chain.enabled ? 'Enabled' : 'Disabled'})`,
        to: `/chains?chain=${chain.id}`,
      });
    }
  }
  return matches;
}

export function GatewaysPage() {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [protocolFilter, setProtocolFilter] = useState<'all' | UpstreamProtocol>('all');
  const [search, setSearch] = useState('');
  const [formOpen, setFormOpen] = useState(false);
  const [editingGateway, setEditingGateway] = useState<GatewayDTO | null>(null);
  const [probeTarget, setProbeTarget] = useState<GatewayDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<GatewayDTO | null>(null);
  const [conflictDialog, setConflictDialog] = useState<{
    title: string;
    description: string;
    blockingItems: BlockingItemLink[];
  } | null>(null);

  const gatewaysQuery = useQuery({
    queryKey: queryKeys.gateways.all(),
    queryFn: () => gatewaysApi.list(),
  });

  const chainsQuery = useQuery({
    queryKey: queryKeys.chains.all(),
    queryFn: () => chainsApi.list(),
  });

  const deleteMutation = useMutation({
    mutationFn: (gw: GatewayDTO) => gatewaysApi.remove(gw.id),
    onSuccess: (_, gw) => {
      setDeleteTarget(null);
      void queryClient.invalidateQueries({ queryKey: queryKeys.gateways.all() });
      toast({ severity: 'success', title: `Gateway ${gw.name} deleted` });
    },
    onError: (err, gw) => {
      setDeleteTarget(null);
      if (err instanceof ApiError && err.status === 409) {
        const blockingItems = findBlockingChainsForGateway(chainsQuery.data?.items ?? [], gw.id);
        setConflictDialog({
          title: 'Cannot Delete Gateway · 409 Conflict',
          description: err.error,
          blockingItems,
        });
        return;
      }
      toast({
        severity: 'error',
        title: 'Delete failed',
        description: err instanceof Error ? err.message : 'Unable to delete gateway.',
      });
    },
  });

  const allGateways = useMemo(() => gatewaysQuery.data?.items ?? [], [gatewaysQuery.data]);
  const filteredGateways = useMemo(() => {
    const q = search.trim().toLowerCase();
    return allGateways.filter((gw) => {
      if (protocolFilter !== 'all' && gw.protocol !== protocolFilter) return false;
      if (!q) return true;
      return (
        gw.name.toLowerCase().includes(q) ||
        (gw.summary?.host ?? '').toLowerCase().includes(q) ||
        (gw.summary?.sni ?? '').toLowerCase().includes(q)
      );
    });
  }, [allGateways, protocolFilter, search]);

  const columns: DataTableColumn<GatewayDTO>[] = [
    {
      key: 'name',
      header: 'Gateway',
      stickyFirst: true,
      renderCell: (gw) => (
        <TwoLineEntityCell
          title={gw.name}
          subtitle={`${gw.summary?.host ?? '—'}:${gw.summary?.port ?? '—'}`}
        />
      ),
    },
    {
      key: 'protocol',
      header: 'Protocol',
      renderCell: (gw) => <IngressProtocolBadge protocol={gw.protocol} />,
    },
    {
      key: 'transport',
      header: 'Transport / Security',
      renderCell: (gw) => (
        <div className="flex flex-col gap-0.5">
          <span translate="no" className="type-mono-sm text-[#F8FAFC]">
            {gw.summary?.transport ?? '—'} · {gw.summary?.security ?? 'none'}
          </span>
          {gw.summary?.sni ? (
            <span translate="no" className="type-mono-sm text-[#8B8FA3]">
              SNI {gw.summary.sni}
            </span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'probe',
      header: 'Probe Status',
      renderCell: (gw) => {
        if (gw.last_probe_at === null) {
          return (
            <div className="flex flex-col items-start gap-1">
              <StatusBadge tone="muted" label="Not Probed" size="sm" />
              <span className="type-mono-sm text-[#8B8FA3]">RTT — · Egress IP —</span>
            </div>
          );
        }
        return (
          <div className="flex flex-col items-start gap-1">
            <StatusBadge
              variant={gw.last_probe_ok ? 'up' : 'failed'}
              label={gw.last_probe_ok ? 'Healthy' : 'Probe Failed'}
              size="sm"
            />
            <span translate="no" className="type-mono-sm text-[#A0A4B8]">
              {gw.last_probe_rtt_ms} ms · {gw.last_probe_egress_ip || '—'} ·{' '}
              {formatUtcTimestamp(gw.last_probe_at)}
            </span>
          </div>
        );
      },
    },
    {
      key: 'actions',
      header: 'Actions',
      align: 'right',
      stickyLast: true,
      renderCell: (gw) => (
        <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
          <Button
            variant="secondary"
            size="sm"
            leftIcon={<Probe size={12} />}
            onClick={() => setProbeTarget(gw)}
          >
            Probe
          </Button>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              setEditingGateway(gw);
              setFormOpen(true);
            }}
          >
            Edit
          </Button>
          <Button variant="danger-outline" size="sm" onClick={() => setDeleteTarget(gw)}>
            Delete
          </Button>
        </div>
      ),
    },
  ];

  const isFiltered = protocolFilter !== 'all' || search.trim().length > 0;

  return (
    <div className="flex flex-col gap-5">
      <InfraSubContext
        active="gateways"
        breadcrumbs={[{ label: 'Infrastructure' }, { label: 'Gateways' }]}
        title="External Gateways"
        freshness={`${allGateways.length} configured`}
        actions={
          <Button
            variant="primary"
            size="md"
            leftIcon={<Plus size={16} />}
            onClick={() => {
              setEditingGateway(null);
              setFormOpen(true);
            }}
          >
            Add Gateway
          </Button>
        }
      />

      <DataTable
        title="Upstream Gateways"
        columns={columns}
        rows={filteredGateways}
        getRowKey={(gw) => gw.id}
        loading={gatewaysQuery.isLoading}
        error={gatewaysQuery.error instanceof Error ? gatewaysQuery.error.message : null}
        onRetry={() => void gatewaysQuery.refetch()}
        isFiltered={isFiltered}
        toolbar={
          <div className="flex flex-wrap items-center gap-2">
            <Select
              aria-label="Filter by protocol"
              value={protocolFilter}
              onChange={(e) => setProtocolFilter(e.target.value as 'all' | UpstreamProtocol)}
              className="w-44"
            >
              <option value="all">All Protocols ({allGateways.length})</option>
              {PROTOCOLS.map((proto) => (
                <option key={proto} value={proto}>
                  {proto.toUpperCase()}
                </option>
              ))}
            </Select>
            <TextInput
              aria-label="Search gateways"
              placeholder="Search name, host, SNI..."
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              className="w-56"
            />
          </div>
        }
        emptyState={
          <EmptyState
            icon={<GatewayHex size={20} />}
            title="No external gateways configured"
            description="Add an encrypted VLESS, Shadowsocks, VMess, Trojan, WireGuard, SOCKS5, or HTTP upstream gateway for multi-hop chain egress."
            primaryAction={{
              label: 'Add Gateway',
              leftIcon: <Plus size={16} />,
              onClick: () => {
                setEditingGateway(null);
                setFormOpen(true);
              },
            }}
          />
        }
        filteredEmptyState={
          <EmptyState
            icon={<GatewayHex size={20} />}
            title="No matching gateways"
            description="Adjust the protocol filter or search query to locate your gateway."
            secondaryAction={{
              label: 'Clear Filters',
              onClick: () => {
                setProtocolFilter('all');
                setSearch('');
              },
            }}
          />
        }
      />

      <GatewayFormDrawer open={formOpen} onOpenChange={setFormOpen} editingGateway={editingGateway} />

      <GatewayProbeDialog gateway={probeTarget} onClose={() => setProbeTarget(null)} />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(next) => {
          if (!next) setDeleteTarget(null);
        }}
        variant="destructive"
        title={deleteTarget ? `Delete gateway ${deleteTarget.name}?` : 'Delete gateway'}
        description="This permanently removes the upstream gateway and its encrypted credentials."
        confirmLabel="Delete Gateway"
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
        title={conflictDialog?.title ?? 'Operation Blocked'}
        description={conflictDialog?.description ?? ''}
        blockingItems={conflictDialog?.blockingItems}
        confirmLabel="Close"
      />
    </div>
  );
}
