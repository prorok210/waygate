import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { ipApi, nodesApi, providersApi, queryKeys } from '../../api/queries';
import type { IPCheckDTO, IPFamily, NodeDetailDTO } from '../../api/types';
import { Probe, Refresh, Rollback } from '../../components/icons';
import {
  Button,
  ConfirmDialog,
  DataTable,
  FormField,
  InlineAlertBanner,
  Select,
  StatusBadge,
  useToast,
} from '../../components/ui';
import type { DataTableColumn } from '../../components/ui';
import { KeyValueMetaEditor } from './KeyValueMetaEditor';
import { formatUtcTimestamp, validateProviderMetaEntry } from './nodeValidation';

export interface NodeIPAndProvidersTabProps {
  detail: NodeDetailDTO;
}

export function NodeIPAndProvidersTab({ detail }: NodeIPAndProvidersTabProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const { node, ip_provider, dns_provider, latest_ip_checks } = detail;

  const [ipProviderId, setIpProviderId] = useState<string>(
    node.ip_provider_id !== null ? String(node.ip_provider_id) : '',
  );
  const [dnsProviderId, setDnsProviderId] = useState<string>(
    node.dns_provider_id !== null ? String(node.dns_provider_id) : '',
  );
  const [ipMeta, setIpMeta] = useState<Record<string, string>>(node.ip_provider_meta ?? {});
  const [dnsMeta, setDnsMeta] = useState<Record<string, string>>(node.dns_provider_meta ?? {});

  const [rotateConfirmOpen, setRotateConfirmOpen] = useState(false);
  const [rotateFamily, setRotateFamily] = useState<IPFamily>('ipv4');
  const [rebootConfirmOpen, setRebootConfirmOpen] = useState(false);
  const [bindingError, setBindingError] = useState<string | null>(null);

  const providersQuery = useQuery({
    queryKey: queryKeys.providers.list(),
    queryFn: () => providersApi.list(),
  });

  const vmProviders = useMemo(
    () => (providersQuery.data?.items ?? []).filter((p) => p.category === 'vm'),
    [providersQuery.data],
  );
  const dnsProviders = useMemo(
    () => (providersQuery.data?.items ?? []).filter((p) => p.category === 'dns'),
    [providersQuery.data],
  );

  const runCheckMutation = useMutation({
    mutationFn: () => ipApi.runChecks({ node_id: node.id }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.detail(node.id) });
      toast({ severity: 'success', title: 'IP health check completed' });
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: 'IP check failed',
        description: err instanceof Error ? err.message : 'Unable to probe node IP.',
      });
    },
  });

  const rotateIpMutation = useMutation({
    mutationFn: (family: IPFamily) => nodesApi.rotateIp(node.id, { family }),
    onSuccess: (res) => {
      setRotateConfirmOpen(false);
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.detail(node.id) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      toast({
        severity: res.reconciled ? 'success' : 'warning',
        title: `IP rotated (${res.family.toUpperCase()})`,
        description: `${res.old_ip} -> ${res.new_ip}${res.reconcile_error ? ` · Reconcile warning: ${res.reconcile_error}` : ''}`,
      });
    },
    onError: (err) => {
      setRotateConfirmOpen(false);
      toast({
        severity: 'error',
        title: 'Quick IP rotation failed',
        description: err instanceof Error ? err.message : 'Rotation request failed.',
      });
    },
  });

  const rebootMutation = useMutation({
    mutationFn: () => nodesApi.reboot(node.id),
    onSuccess: (res) => {
      setRebootConfirmOpen(false);
      toast({
        severity: 'success',
        title: 'VM reboot triggered',
        description: `Server ${res.server_id} · status ${res.status ?? 'accepted'}`,
      });
    },
    onError: (err) => {
      setRebootConfirmOpen(false);
      toast({
        severity: 'error',
        title: 'VM reboot failed',
        description: err instanceof Error ? err.message : 'Reboot failed.',
      });
    },
  });

  const saveBindingsMutation = useMutation({
    mutationFn: () => {
      for (const [k, v] of Object.entries(ipMeta)) {
        const err = validateProviderMetaEntry(k, v);
        if (err) throw new Error(err);
      }
      for (const [k, v] of Object.entries(dnsMeta)) {
        const err = validateProviderMetaEntry(k, v);
        if (err) throw new Error(err);
      }
      return nodesApi.patch(node.id, {
        ip_provider_id: ipProviderId ? Number.parseInt(ipProviderId, 10) : null,
        dns_provider_id: dnsProviderId ? Number.parseInt(dnsProviderId, 10) : null,
        ip_provider_meta: ipMeta,
        dns_provider_meta: dnsMeta,
      });
    },
    onSuccess: () => {
      setBindingError(null);
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.detail(node.id) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      toast({ severity: 'success', title: 'Provider bindings updated' });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setBindingError(`${err.code}: ${err.error}`);
      } else {
        setBindingError(err instanceof Error ? err.message : 'Failed to save provider bindings.');
      }
    },
  });

  const canRotateIp = Boolean(ip_provider?.capabilities.can_rotate_ip);
  const canRebootVm = Boolean(ip_provider?.capabilities.can_reboot_server);

  const checkColumns: DataTableColumn<IPCheckDTO>[] = [
    {
      key: 'checked_at',
      header: 'Checked At',
      renderCell: (c) => (
        <span className="type-mono-sm text-[#A0A4B8]">{formatUtcTimestamp(c.checked_at)}</span>
      ),
    },
    {
      key: 'family',
      header: 'Family',
      renderCell: (c) => <span className="type-mono-sm uppercase text-[#F8FAFC]">{c.family}</span>,
    },
    {
      key: 'endpoint',
      header: 'Endpoint',
      renderCell: (c) => (
        <span translate="no" className="type-mono-sm text-[#F8FAFC]">
          {c.ip}:{c.port}
        </span>
      ),
    },
    {
      key: 'status',
      header: 'Result',
      renderCell: (c) => <StatusBadge variant={c.ok ? 'up' : 'failed'} size="sm" />,
    },
    {
      key: 'rtt',
      header: 'RTT',
      align: 'right',
      renderCell: (c) => <span className="type-mono-sm text-[#F8FAFC]">{c.rtt_ms} ms</span>,
    },
    {
      key: 'detail',
      header: 'Detail',
      renderCell: (c) => <span className="type-meta text-[#A0A4B8]">{c.detail || '—'}</span>,
    },
  ];

  return (
    <div className="flex flex-col gap-5">
      {/* Quick Actions Strip */}
      <div className="waygate-card flex flex-wrap items-center justify-between gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5">
        <div className="flex flex-col gap-1">
          <h3 className="type-heading text-[#F8FAFC]">IP Lifecycle &amp; VM Control</h3>
          <p className="type-meta text-[#A0A4B8]">
            {ip_provider
              ? `Bound IP Provider: ${ip_provider.name} (${ip_provider.kind})`
              : 'No VM / IP provider bound to this node.'}
            {dns_provider ? ` · DNS: ${dns_provider.name} (${dns_provider.kind})` : ''}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="secondary"
            size="md"
            leftIcon={<Probe size={15} />}
            loading={runCheckMutation.isPending}
            onClick={() => runCheckMutation.mutate()}
          >
            Run IP Check
          </Button>
          <Button
            variant="secondary"
            size="md"
            leftIcon={<Rollback size={15} />}
            disabled={!canRotateIp}
            onClick={() => setRotateConfirmOpen(true)}
          >
            Quick Rotate IP
          </Button>
          <Button
            variant="danger-outline"
            size="md"
            leftIcon={<Refresh size={15} />}
            disabled={!canRebootVm}
            title={
              canRebootVm
                ? 'Reboot cloud VM via bound provider'
                : 'Reboot requires a bound VM provider with can_reboot_server capability'
            }
            onClick={() => setRebootConfirmOpen(true)}
          >
            Reboot VM
          </Button>
        </div>
      </div>

      {/* Latest IP Checks */}
      <DataTable
        title="Latest IP Health Checks"
        variant="dense"
        columns={checkColumns}
        rows={latest_ip_checks}
        getRowKey={(c) => c.id}
        emptyState={
          <p className="type-body text-[#8B8FA3]">
            No IP health checks recorded yet for this node. Click Run IP Check to probe reachability.
          </p>
        }
      />

      {/* Provider Assignment & Metadata */}
      <form
        className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5"
        onSubmit={(e) => {
          e.preventDefault();
          saveBindingsMutation.mutate();
        }}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="type-heading text-[#F8FAFC]">Provider Bindings &amp; Metadata</h3>
          <Button type="submit" variant="primary" size="md" loading={saveBindingsMutation.isPending}>
            Save Bindings
          </Button>
        </div>

        {bindingError ? <InlineAlertBanner severity="error" message={bindingError} /> : null}

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <FormField id="node-ip-provider" label="VM / IP Provider">
            <Select
              id="node-ip-provider"
              value={ipProviderId}
              onChange={(e) => setIpProviderId(e.target.value)}
            >
              <option value="">Unbound (null)</option>
              {vmProviders.map((p) => (
                <option key={p.id} value={String(p.id)}>
                  {p.name} ({p.kind})
                </option>
              ))}
            </Select>
          </FormField>

          <FormField id="node-dns-provider" label="DNS Provider">
            <Select
              id="node-dns-provider"
              value={dnsProviderId}
              onChange={(e) => setDnsProviderId(e.target.value)}
            >
              <option value="">Unbound (null)</option>
              {dnsProviders.map((p) => (
                <option key={p.id} value={String(p.id)}>
                  {p.name} ({p.kind})
                </option>
              ))}
            </Select>
          </FormField>
        </div>

        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <KeyValueMetaEditor
            idPrefix="node-ip-meta"
            label="IP Provider Metadata"
            entries={ipMeta}
            onChange={setIpMeta}
          />
          <KeyValueMetaEditor
            idPrefix="node-dns-meta"
            label="DNS Provider Metadata"
            entries={dnsMeta}
            onChange={setDnsMeta}
          />
        </div>
      </form>

      <ConfirmDialog
        open={rotateConfirmOpen}
        onOpenChange={setRotateConfirmOpen}
        variant="destructive"
        title={`Quick Rotate IP for ${node.name}?`}
        description="Allocates a replacement IP via the bound IP provider, updates DNS if configured, and reconciles active chains."
        confirmLabel="Rotate IP Now"
        loading={rotateIpMutation.isPending}
        onConfirm={() => rotateIpMutation.mutate(rotateFamily)}
      >
        <FormField id="quick-rotate-family" label="IP Family">
          <Select
            id="quick-rotate-family"
            value={rotateFamily}
            onChange={(e) => setRotateFamily(e.target.value as IPFamily)}
          >
            <option value="ipv4">IPv4</option>
            <option value="ipv6">IPv6</option>
          </Select>
        </FormField>
      </ConfirmDialog>

      <ConfirmDialog
        open={rebootConfirmOpen}
        onOpenChange={setRebootConfirmOpen}
        variant="destructive"
        title={`Reboot VM for ${node.name}?`}
        description="Sends an immediate reboot command via the bound cloud provider. Active connections on this node will temporarily drop."
        confirmLabel="Reboot VM"
        loading={rebootMutation.isPending}
        onConfirm={() => rebootMutation.mutate()}
      />
    </div>
  );
}
