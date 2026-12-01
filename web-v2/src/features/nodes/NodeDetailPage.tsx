import { useMemo, useRef, useState } from 'react';
import type { KeyboardEvent } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { metricsApi, nodesApi, queryKeys } from '../../api/queries';
import type { TimeseriesRange } from '../../api/types';
import { NavNodes, Refresh } from '../../components/icons';
import {
  Button,
  ConfirmDialog,
  EmptyState,
  InsetMiniTile,
  Skeleton,
  StatusBadge,
  useToast,
} from '../../components/ui';
import type { BlockingItemLink } from '../../components/ui';
import { useSyncedSearchParams } from '../../hooks/useSyncedSearchParams';
import { cn } from '../../lib/cn';
import { CodeDiffWorkbench } from './CodeDiffWorkbench';
import { InfraSubContext } from './InfraSubContext';
import { NodeChainsAndTopologyTab } from './NodeChainsAndTopologyTab';
import { NodeHostDiagnosticsTab } from './NodeHostDiagnosticsTab';
import { NodeIPAndProvidersTab } from './NodeIPAndProvidersTab';
import { NodeTelemetryChart } from './NodeTelemetryChart';
import { formatBps, formatUtcTimestamp, getMTLSCertBadgeSpec, getNodeHealthDisplay } from './nodeValidation';

export type NodeDetailTab = 'overview' | 'host' | 'config' | 'chains' | 'ip';

const TABS: ReadonlyArray<{ id: NodeDetailTab; label: string }> = [
  { id: 'overview', label: 'Overview' },
  { id: 'host', label: 'Host Diagnostics' },
  { id: 'config', label: 'Core Config' },
  { id: 'chains', label: 'Referencing Chains' },
  { id: 'ip', label: 'IP & Providers' },
];

function parseTab(raw: string | null): NodeDetailTab {
  if (raw === 'host' || raw === 'config' || raw === 'chains' || raw === 'ip') {
    return raw;
  }
  return 'overview';
}

export function NodeDetailPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const [searchParams, updateParams] = useSyncedSearchParams();
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const trimmedId = (id ?? '').trim();
  const nodeId = /^\d+$/.test(trimmedId) ? Number.parseInt(trimmedId, 10) : Number.NaN;
  const validNodeId = Number.isSafeInteger(nodeId) && nodeId > 0 ? nodeId : null;

  const activeTab = parseTab(searchParams.get('tab'));
  const [chartRange, setChartRange] = useState<TimeseriesRange>('24h');
  const [configDirty, setConfigDirty] = useState(false);
  const [pendingTabSwitch, setPendingTabSwitch] = useState<NodeDetailTab | null>(null);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [restartOpen, setRestartOpen] = useState(false);
  const [rebootOpen, setRebootOpen] = useState(false);
  const [conflictDialog, setConflictDialog] = useState<{
    title: string;
    description: string;
    blockingItems: BlockingItemLink[];
  } | null>(null);

  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);

  const detailQuery = useQuery({
    queryKey: queryKeys.nodes.detail(validNodeId ?? 0),
    queryFn: () => nodesApi.detail(validNodeId!),
    enabled: validNodeId !== null,
    retry: false,
  });

  const timeseriesQuery = useQuery({
    queryKey: queryKeys.metrics.timeseries(validNodeId ?? 0, chartRange),
    queryFn: () => metricsApi.timeseries(validNodeId!, chartRange),
    enabled: validNodeId !== null && activeTab === 'overview',
  });

  const syncMutation = useMutation({
    mutationFn: () => nodesApi.sync(validNodeId!),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.detail(validNodeId!) });
      toast({
        severity: 'success',
        title: 'Node synced',
        description: `Applied hash ${res.config_hash.slice(0, 8)}`,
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
    mutationFn: () => nodesApi.restart(validNodeId!),
    onSuccess: (res) => {
      setRestartOpen(false);
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.detail(validNodeId!) });
      toast({
        severity: 'success',
        title: 'Core restarted',
        description: `Version ${res.xray_version || 'ok'}`,
      });
    },
    onError: (err) => {
      setRestartOpen(false);
      toast({
        severity: 'error',
        title: 'Core restart failed',
        description: err instanceof Error ? err.message : 'Unable to restart core.',
      });
    },
  });

  const rebootMutation = useMutation({
    mutationFn: () => nodesApi.reboot(validNodeId!),
    onSuccess: (res) => {
      setRebootOpen(false);
      toast({
        severity: 'success',
        title: 'VM reboot triggered',
        description: `Server ${res.server_id} · ${res.status ?? 'accepted'}`,
      });
    },
    onError: (err) => {
      setRebootOpen(false);
      toast({
        severity: 'error',
        title: 'Reboot failed',
        description: err instanceof Error ? err.message : 'Unable to reboot VM.',
      });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: () => nodesApi.remove(validNodeId!),
    onSuccess: () => {
      setDeleteOpen(false);
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      toast({ severity: 'success', title: 'Node deleted' });
      void navigate('/nodes');
    },
    onError: (err) => {
      setDeleteOpen(false);
      if (err instanceof ApiError && err.status === 409) {
        const blockingItems: BlockingItemLink[] = (detailQuery.data?.chains ?? []).map((c) => ({
          label: `${c.name} (${c.enabled ? 'Enabled' : 'Disabled'})`,
          to: `/chains?chain=${c.id}`,
        }));
        setConflictDialog({
          title: 'Cannot Delete Node · 409 Conflict',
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

  const points = useMemo(() => timeseriesQuery.data?.points ?? [], [timeseriesQuery.data]);
  const cpuSeries = useMemo(() => points.map((p) => ({ ts: p.ts, primary: p.cpu_pct })), [points]);
  const memSeries = useMemo(
    () =>
      points.map((p) => ({
        ts: p.ts,
        primary: p.mem_total_bytes > 0 ? (p.mem_used_bytes / p.mem_total_bytes) * 100 : 0,
      })),
    [points],
  );
  const netSeries = useMemo(
    () =>
      points.map((p) => ({
        ts: p.ts,
        primary: (p.net_rx_bps * 8) / 1_000_000,
        secondary: (p.net_tx_bps * 8) / 1_000_000,
      })),
    [points],
  );
  const usersLoadSeries = useMemo(
    () =>
      points.map((p) => ({
        ts: p.ts,
        primary: p.active_users,
        secondary: p.load1,
      })),
    [points],
  );

  const commitTabChange = (next: NodeDetailTab) => {
    setConfigDirty(false);
    setPendingTabSwitch(null);
    updateParams({ tab: next });
  };

  const handleTabSelect = (next: NodeDetailTab) => {
    if (next === activeTab) return;
    if (activeTab === 'config' && configDirty) {
      setPendingTabSwitch(next);
      return;
    }
    commitTabChange(next);
  };

  const handleTabKeyDown = (idx: number, event: KeyboardEvent<HTMLButtonElement>) => {
    let targetIdx: number | null = null;
    if (event.key === 'ArrowRight') {
      targetIdx = (idx + 1) % TABS.length;
    } else if (event.key === 'ArrowLeft') {
      targetIdx = (idx - 1 + TABS.length) % TABS.length;
    } else if (event.key === 'Home') {
      targetIdx = 0;
    } else if (event.key === 'End') {
      targetIdx = TABS.length - 1;
    }
    if (targetIdx !== null) {
      event.preventDefault();
      const targetTab = TABS[targetIdx]!;
      tabRefs.current[targetIdx]?.focus();
      handleTabSelect(targetTab.id);
    }
  };

  if (validNodeId === null) {
    return (
      <EmptyState
        icon={<NavNodes size={20} />}
        title="Invalid node identifier"
        description="The requested node ID is not a valid positive integer."
        primaryAction={{ label: 'Back to Nodes', onClick: () => void navigate('/nodes') }}
      />
    );
  }

  if (detailQuery.isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton variant="card" />
        <Skeleton variant="chart" />
      </div>
    );
  }

  if (detailQuery.isError) {
    const err = detailQuery.error;
    const is404 = err instanceof ApiError && err.status === 404;
    if (is404) {
      return (
        <div className="flex flex-col gap-4">
          <InfraSubContext
            active="nodes"
            breadcrumbs={[
              { label: 'Infrastructure' },
              { label: 'Nodes', to: '/nodes' },
              { label: 'Not Found' },
            ]}
            title="Node Not Found"
          />
          <EmptyState
            icon={<NavNodes size={20} />}
            title="Node not found (404)"
            description={`Node #${validNodeId} does not exist or has been deleted.`}
            primaryAction={{ label: 'Back to Nodes', onClick: () => void navigate('/nodes') }}
          />
        </div>
      );
    }

    return (
      <EmptyState
        icon={<NavNodes size={20} />}
        title="Failed to load node details"
        description={err instanceof Error ? err.message : 'Unable to reach control plane.'}
        primaryAction={{ label: 'Retry', onClick: () => void detailQuery.refetch() }}
        secondaryAction={{ label: 'Back to Nodes', onClick: () => void navigate('/nodes') }}
      />
    );
  }

  const detail = detailQuery.data;
  if (!detail) return null;

  const { node, mtls_cert, chains, latest_metrics, ip_provider, xray_status } = detail;
  const health = getNodeHealthDisplay(node, xray_status.xray_up);
  const mtlsSpec = getMTLSCertBadgeSpec(mtls_cert.status, mtls_cert.days_left);
  const canRebootVm = Boolean(ip_provider?.capabilities.can_reboot_server);
  const activeTabLabel = TABS.find((t) => t.id === activeTab)?.label ?? 'Overview';

  return (
    <div className="flex flex-col gap-5">
      <InfraSubContext
        active="nodes"
        breadcrumbs={[
          { label: 'Infrastructure' },
          { label: 'Nodes', to: '/nodes' },
          { label: node.name },
          { label: activeTabLabel },
        ]}
        title={node.name}
        freshness={`Updated ${formatUtcTimestamp(node.updated_at)} · mTLS ${node.agent_addr}`}
        actions={
          <>
            <Button
              variant="primary"
              size="md"
              leftIcon={<Refresh size={15} />}
              loading={syncMutation.isPending}
              disabled={!node.enabled}
              onClick={() => syncMutation.mutate()}
            >
              Sync
            </Button>
            <Button
              variant="secondary"
              size="md"
              loading={restartMutation.isPending}
              disabled={!node.enabled}
              onClick={() => setRestartOpen(true)}
            >
              Restart Core
            </Button>
            {canRebootVm ? (
              <Button variant="secondary" size="md" onClick={() => setRebootOpen(true)}>
                Reboot VM
              </Button>
            ) : null}
            <Button variant="danger-outline" size="md" onClick={() => setDeleteOpen(true)}>
              Delete
            </Button>
          </>
        }
      />

      {/* Metadata Strip */}
      <div className="waygate-card flex flex-wrap items-center gap-3 rounded-[16px] border border-white/8 bg-[#111118] px-4 py-3">
        <StatusBadge tone={health.tone} label={health.label} />
        <StatusBadge variant={node.core_type === 'haproxy' ? 'haproxy' : 'xray'} />
        {node.public_ipv4 ? (
          <span translate="no" className="type-mono-sm text-[#F8FAFC]">
            {node.public_ipv4}
          </span>
        ) : null}
        {node.wg_ip ? (
          <span translate="no" className="type-mono-sm text-[#A0A4B8]">
            wg0 {node.wg_ip}
          </span>
        ) : null}
        <StatusBadge tone={mtlsSpec.tone} label={mtlsSpec.label} />
        <span className="type-mono-sm text-[#8B8FA3]">
          Config Mode: {node.config_mode ?? 'managed'} · Transport:{' '}
          {node.core_type === 'haproxy' ? 'passthrough' : node.client_transport}
        </span>
      </div>

      {/* 5-Tab Bar with Roving Arrow Keys */}
      <div
        role="tablist"
        aria-label="Node detail sections"
        className="inline-flex w-fit max-w-full flex-wrap items-center gap-1 rounded-full border border-white/8 bg-[#0E0E15] p-1"
      >
        {TABS.map((tab, idx) => {
          const selected = activeTab === tab.id;
          const label = tab.id === 'chains' ? `${tab.label} (${chains.length})` : tab.label;
          return (
            <button
              key={tab.id}
              ref={(el) => {
                tabRefs.current[idx] = el;
              }}
              type="button"
              role="tab"
              id={`node-tab-${tab.id}`}
              aria-selected={selected}
              aria-controls={`node-tabpanel-${tab.id}`}
              tabIndex={selected ? 0 : -1}
              onClick={() => handleTabSelect(tab.id)}
              onKeyDown={(e) => handleTabKeyDown(idx, e)}
              className={cn(
                'h-8 rounded-full px-3.5 text-[0.8125rem] font-medium whitespace-nowrap transition-[background-color,color] duration-150',
                selected
                  ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                  : 'text-[#A0A4B8] hover:text-[#F8FAFC]',
              )}
            >
              {label}
            </button>
          );
        })}
      </div>

      {/* Active Tab Panel */}
      <div
        key={node.id}
        role="tabpanel"
        id={`node-tabpanel-${activeTab}`}
        aria-labelledby={`node-tab-${activeTab}`}
      >
        {activeTab === 'overview' ? (
          <div className="flex flex-col gap-5">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
              <InsetMiniTile
                label="Active Users"
                value={
                  latest_metrics
                    ? String(latest_metrics.active_users)
                    : String(detail.xray_status.active_users)
                }
                secondary={`Core ${detail.xray_status.last_xray_version || node.last_core_version || '—'}`}
              />
              <InsetMiniTile
                label="Latest CPU / Load1"
                value={latest_metrics ? `${latest_metrics.cpu_pct.toFixed(1)}%` : '—'}
                secondary={latest_metrics ? `Load1 ${latest_metrics.load1.toFixed(2)}` : 'Awaiting metrics'}
              />
              <InsetMiniTile
                label="Disk Utilization"
                value={latest_metrics ? `${latest_metrics.disk_used_pct.toFixed(1)}%` : '—'}
                secondary={
                  latest_metrics
                    ? `${formatBps(latest_metrics.net_rx_bps)} rx / ${formatBps(latest_metrics.net_tx_bps)} tx`
                    : '—'
                }
              />
              <InsetMiniTile
                label="Config Hash"
                value={node.last_config_hash ? node.last_config_hash.slice(0, 8) : 'pending'}
                secondary={node.config_mode ?? 'managed'}
              />
            </div>

            <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
              <NodeTelemetryChart
                title="CPU Utilization"
                unit="%"
                points={cpuSeries}
                range={chartRange}
                onRangeChange={setChartRange}
                primaryLabel="CPU"
                loading={timeseriesQuery.isLoading}
              />
              <NodeTelemetryChart
                title="Memory Usage"
                unit="%"
                points={memSeries}
                range={chartRange}
                onRangeChange={setChartRange}
                primaryLabel="RAM"
                loading={timeseriesQuery.isLoading}
              />
              <NodeTelemetryChart
                title="Network Throughput"
                unit="Mbps"
                points={netSeries}
                range={chartRange}
                onRangeChange={setChartRange}
                primaryLabel="RX Mbps"
                secondaryLabel="TX Mbps"
                formatValue={(v) => v.toFixed(2)}
                loading={timeseriesQuery.isLoading}
              />
              <NodeTelemetryChart
                title="Active Users & Load1"
                unit="users"
                points={usersLoadSeries}
                range={chartRange}
                onRangeChange={setChartRange}
                primaryLabel="Users"
                secondaryLabel="Load1"
                formatValue={(v) => v.toFixed(1)}
                loading={timeseriesQuery.isLoading}
              />
            </div>
          </div>
        ) : activeTab === 'host' ? (
          <NodeHostDiagnosticsTab key={node.id} nodeId={node.id} />
        ) : activeTab === 'config' ? (
          <CodeDiffWorkbench
            key={node.id}
            nodeId={node.id}
            agentAddr={node.agent_addr}
            onDirtyChange={setConfigDirty}
          />
        ) : activeTab === 'chains' ? (
          <NodeChainsAndTopologyTab key={node.id} node={node} chains={chains} />
        ) : (
          <NodeIPAndProvidersTab key={node.id} detail={detail} />
        )}
      </div>

      <ConfirmDialog
        open={pendingTabSwitch !== null}
        onOpenChange={(next) => {
          if (!next) setPendingTabSwitch(null);
        }}
        variant="destructive"
        title="Discard unsaved configuration edits?"
        description="You have unsaved changes in the Core Config workbench. Switching tabs will discard your local draft."
        confirmLabel="Discard & Switch"
        onConfirm={() => {
          if (pendingTabSwitch) commitTabChange(pendingTabSwitch);
        }}
      />

      <ConfirmDialog
        open={restartOpen}
        onOpenChange={setRestartOpen}
        variant="destructive"
        title={`Restart core on ${node.name}?`}
        description="This restarts the proxy core process on the node agent and briefly interrupts active connections."
        confirmLabel="Restart Core"
        loading={restartMutation.isPending}
        onConfirm={() => restartMutation.mutate()}
      />

      <ConfirmDialog
        open={rebootOpen}
        onOpenChange={setRebootOpen}
        variant="destructive"
        title={`Reboot VM for ${node.name}?`}
        description="This sends a hard reboot request to the cloud provider and temporarily interrupts all active proxy traffic on this node."
        confirmLabel="Reboot VM"
        loading={rebootMutation.isPending}
        onConfirm={() => rebootMutation.mutate()}
      />

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        variant="destructive"
        title={`Delete node ${node.name}?`}
        description="Permanently deletes this node and its encrypted REALITY keys."
        confirmLabel="Delete Node"
        loading={deleteMutation.isPending}
        onConfirm={() => deleteMutation.mutate()}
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
