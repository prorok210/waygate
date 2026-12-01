import { useQuery } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { nodesApi, queryKeys } from '../../api/queries';
import {
  DataTable,
  InlineAlertBanner,
  InsetMiniTile,
  ProportionalBar,
  Skeleton,
  StatusBadge,
} from '../../components/ui';
import type { DataTableColumn } from '../../components/ui';
import type { HostDiskInfoDTO, HostInterfaceInfoDTO } from '../../api/types';
import { formatBytes, formatUptime } from './nodeValidation';

export interface NodeHostDiagnosticsTabProps {
  nodeId: number;
}

export function NodeHostDiagnosticsTab({ nodeId }: NodeHostDiagnosticsTabProps) {
  const hostQuery = useQuery({
    queryKey: queryKeys.nodes.hostinfo(nodeId),
    queryFn: () => nodesApi.hostinfo(nodeId),
    retry: false,
  });

  if (hostQuery.isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton variant="card" />
        <Skeleton variant="row" />
        <Skeleton variant="row" />
      </div>
    );
  }

  if (hostQuery.isError) {
    const err = hostQuery.error;
    const code = err instanceof ApiError ? err.code : 'hostinfo_unavailable';
    const message =
      err instanceof ApiError
        ? `Agent hostinfo probe failed (${err.status}): ${err.error}`
        : err instanceof Error
          ? err.message
          : 'Unable to fetch host diagnostics from node agent.';

    return (
      <div className="flex flex-col gap-4">
        <InlineAlertBanner
          severity="error"
          code={code}
          message={message}
          action={{
            label: 'Retry Host Info',
            onClick: () => void hostQuery.refetch(),
            loading: hostQuery.isFetching,
          }}
        />
        <div className="waygate-card rounded-[16px] border border-white/8 bg-[#111118] p-5">
          <p className="type-body text-[#A0A4B8]">
            Live host diagnostics require an active WireGuard mTLS connection to the node agent. Other
            control-plane tabs (Overview, Core Config, Chains, and IP &amp; Providers) remain available.
          </p>
        </div>
      </div>
    );
  }

  const info = hostQuery.data;
  if (!info) return null;

  const ramTotal = Math.max(1, info.memory.ram_total_bytes);
  const ramPct = (info.memory.ram_used_bytes / ramTotal) * 100;
  const swapPct =
    info.memory.swap_total_bytes > 0 ? (info.memory.swap_used_bytes / info.memory.swap_total_bytes) * 100 : 0;

  const diskColumns: DataTableColumn<HostDiskInfoDTO>[] = [
    {
      key: 'mount',
      header: 'Mountpoint',
      renderCell: (d) => (
        <div className="flex flex-col">
          <span translate="no" className="type-mono-sm text-[#F8FAFC]">
            {d.mountpoint}
          </span>
          <span translate="no" className="type-mono-sm text-[#8B8FA3]">
            {d.device} ({d.fs_type})
          </span>
        </div>
      ),
    },
    {
      key: 'usage',
      header: 'Usage',
      renderCell: (d) => (
        <ProportionalBar
          label={`${formatBytes(d.used_bytes)} / ${formatBytes(d.total_bytes)}`}
          percent={d.used_pct}
          color={d.used_pct > 75 ? 'warn' : 'teal'}
        />
      ),
    },
    {
      key: 'avail',
      header: 'Available',
      align: 'right',
      renderCell: (d) => <span className="type-mono-sm text-[#A0A4B8]">{formatBytes(d.avail_bytes)}</span>,
    },
  ];

  const ifaceColumns: DataTableColumn<HostInterfaceInfoDTO>[] = [
    {
      key: 'name',
      header: 'Interface',
      renderCell: (iface) => (
        <div className="flex items-center gap-2">
          <span translate="no" className="type-mono-sm text-[#F8FAFC]">
            {iface.name}
          </span>
          <StatusBadge
            tone={iface.state.toLowerCase() === 'up' ? 'ok' : 'muted'}
            label={iface.state}
            size="sm"
          />
        </div>
      ),
    },
    {
      key: 'ips',
      header: 'Addresses',
      renderCell: (iface) => {
        const addrs = [...iface.ipv4, ...iface.ipv6];
        return (
          <span translate="no" className="type-mono-sm text-[#A0A4B8]">
            {addrs.length > 0 ? addrs.join(', ') : '—'}
          </span>
        );
      },
    },
    {
      key: 'mtu',
      header: 'MTU',
      align: 'right',
      renderCell: (iface) => <span className="type-mono-sm text-[#F8FAFC]">{iface.mtu}</span>,
    },
  ];

  return (
    <div className="flex flex-col gap-5">
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-4">
        <InsetMiniTile
          label="Hostname & OS"
          value={info.hostname}
          secondary={`${info.distro || info.os} · ${info.arch}`}
        />
        <InsetMiniTile
          label="Kernel & TCP"
          value={info.kernel}
          secondary={`CC: ${info.tcp_congestion || 'default'}`}
        />
        <InsetMiniTile
          label="CPU & Uptime"
          value={`${info.cpu.cores} vCPU`}
          secondary={`Up ${formatUptime(info.uptime_sec)}`}
        />
        <InsetMiniTile
          label="Sockets"
          value={`${info.connections.total} total`}
          secondary={`TCP ${info.connections.tcp} · UDP ${info.connections.udp}${
            info.connections.tcp_time_wait !== undefined ? ` · TW ${info.connections.tcp_time_wait}` : ''
          }`}
        />
      </div>

      <div className="waygate-card grid grid-cols-1 gap-5 rounded-[16px] border border-white/8 bg-[#111118] p-5 md:grid-cols-2">
        <ProportionalBar
          label={`RAM (${formatBytes(info.memory.ram_used_bytes)} / ${formatBytes(info.memory.ram_total_bytes)})`}
          percent={ramPct}
          color={ramPct > 75 ? 'warn' : 'violet'}
        />
        <ProportionalBar
          label={
            info.memory.swap_total_bytes > 0
              ? `Swap (${formatBytes(info.memory.swap_used_bytes)} / ${formatBytes(info.memory.swap_total_bytes)})`
              : 'Swap (Not Configured)'
          }
          percent={info.memory.swap_total_bytes > 0 ? swapPct : 0}
          color="teal"
        />
      </div>

      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        <DataTable
          title="Filesystems"
          variant="dense"
          columns={diskColumns}
          rows={info.disks}
          getRowKey={(d) => `${d.device}-${d.mountpoint}`}
        />
        <DataTable
          title="Network Interfaces"
          variant="dense"
          columns={ifaceColumns}
          rows={info.interfaces}
          getRowKey={(i) => i.name}
        />
      </div>
    </div>
  );
}
