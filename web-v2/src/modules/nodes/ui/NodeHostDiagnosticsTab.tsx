import type { HostDiskInfoDTO, HostInterfaceInfoDTO } from '@/api/types';
import { formatBytes, formatUptime } from '@/common/format';
import { formatApiError } from '@/common/formatApiError';
import {
  Button,
  DataTable,
  InlineAlertBanner,
  InsetMiniTile,
  ProportionalBar,
  Refresh,
  Skeleton,
  StatusBadge,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { useNodeHostDiagnostics } from '../hooks/useNodeHostDiagnostics';

export interface NodeHostDiagnosticsTabProps {
  nodeId: number;
}

export function NodeHostDiagnosticsTab({ nodeId }: NodeHostDiagnosticsTabProps) {
  const { t, lang } = useI18n();
  const tableLabels = useDataTableLabels();
  const { info, isLoading, isFetching, errorInfo, refetch } = useNodeHostDiagnostics(nodeId);

  if (isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton variant="card" />
        <Skeleton variant="row" />
        <Skeleton variant="row" />
      </div>
    );
  }

  if (errorInfo) {
    const formatted = formatApiError({ code: errorInfo.code, message: errorInfo.message, lang });
    return (
      <div className="flex flex-col gap-4">
        <InlineAlertBanner
          severity="error"
          title={formatted.title}
          code={formatted.displayCode}
          message={formatted.message}
          details={formatted.details}
          action={{
            label: t('nodes.host.retryHostInfo'),
            onClick: refetch,
            loading: isFetching,
          }}
        />
        <div className="waygate-card rounded-lg border border-line-hairline bg-surface p-5">
          <p className="type-body text-fg-secondary">{t('nodes.host.degradedNotice')}</p>
        </div>
      </div>
    );
  }

  if (!info) return null;

  const ramTotal = Math.max(1, info.memory.ram_total_bytes);
  const ramPct = (info.memory.ram_used_bytes / ramTotal) * 100;
  const swapPct =
    info.memory.swap_total_bytes > 0 ? (info.memory.swap_used_bytes / info.memory.swap_total_bytes) * 100 : 0;

  const diskColumns: DataTableColumn<HostDiskInfoDTO>[] = [
    {
      key: 'mount',
      header: t('nodes.host.colMountpoint'),
      renderCell: (d) => (
        <div className="flex flex-col">
          <span translate="no" className="type-mono-sm text-fg">
            {d.mountpoint}
          </span>
          <span translate="no" className="type-mono-sm text-fg-muted">
            {d.device} ({d.fs_type})
          </span>
        </div>
      ),
    },
    {
      key: 'usage',
      header: t('nodes.host.colUsage'),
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
      header: t('nodes.host.colAvailable'),
      align: 'right',
      renderCell: (d) => <span className="type-mono-sm text-fg-secondary">{formatBytes(d.avail_bytes)}</span>,
    },
  ];

  const ifaceColumns: DataTableColumn<HostInterfaceInfoDTO>[] = [
    {
      key: 'name',
      header: t('nodes.host.colInterface'),
      renderCell: (iface) => (
        <div className="flex items-center gap-2">
          <span translate="no" className="type-mono-sm text-fg">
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
      header: t('nodes.host.colAddresses'),
      renderCell: (iface) => {
        const addrs = [...iface.ipv4, ...iface.ipv6];
        return (
          <span translate="no" className="type-mono-sm text-fg-secondary">
            {addrs.length > 0 ? addrs.join(', ') : '—'}
          </span>
        );
      },
    },
    {
      key: 'mtu',
      header: t('nodes.host.colMtu'),
      align: 'right',
      renderCell: (iface) => <span className="type-mono-sm text-fg">{iface.mtu}</span>,
    },
  ];

  return (
    <div className="flex flex-col gap-5">
      <div className="waygate-card flex flex-wrap items-center justify-between gap-3 rounded-lg border border-line-hairline bg-surface px-5 py-3.5">
        <div className="flex min-w-0 flex-col gap-0.5">
          <h2 className="type-heading text-fg">{t('nodes.host.sectionTitle')}</h2>
          <p className="type-meta text-fg-secondary">{t('nodes.host.sectionSubtitle')}</p>
        </div>

        <Button
          variant="secondary"
          size="sm"
          leftIcon={<Refresh size={14} />}
          loading={isFetching}
          onClick={refetch}
          className="shrink-0"
        >
          {t('nodes.host.refreshHostInfo')}
        </Button>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-4">
        <InsetMiniTile
          label={t('nodes.host.hostnameOs')}
          value={info.hostname}
          secondary={`${info.distro || info.os} · ${info.arch}`}
        />
        <InsetMiniTile
          label={t('nodes.host.kernelTcp')}
          value={info.kernel}
          secondary={t('nodes.host.ccPrefix', { cc: info.tcp_congestion || 'default' })}
        />
        <InsetMiniTile
          label={t('nodes.host.cpuUptime')}
          value={t('nodes.host.vcpu', { cores: info.cpu.cores })}
          secondary={t('nodes.host.upDuration', { uptime: formatUptime(info.uptime_sec) })}
        />
        <InsetMiniTile
          label={t('nodes.host.sockets')}
          value={t('nodes.host.socketsTotal', { total: info.connections.total })}
          secondary={`TCP ${info.connections.tcp} · UDP ${info.connections.udp}${
            info.connections.tcp_time_wait !== undefined ? ` · TW ${info.connections.tcp_time_wait}` : ''
          }`}
        />
      </div>

      <div className="waygate-card grid grid-cols-1 gap-5 rounded-lg border border-line-hairline bg-surface p-5 md:grid-cols-2">
        <ProportionalBar
          label={t('nodes.host.ramLabel', {
            used: formatBytes(info.memory.ram_used_bytes),
            total: formatBytes(info.memory.ram_total_bytes),
          })}
          percent={ramPct}
          color={ramPct > 75 ? 'warn' : 'violet'}
        />
        <ProportionalBar
          label={
            info.memory.swap_total_bytes > 0
              ? t('nodes.host.swapLabel', {
                  used: formatBytes(info.memory.swap_used_bytes),
                  total: formatBytes(info.memory.swap_total_bytes),
                })
              : t('nodes.host.swapNotConfigured')
          }
          percent={info.memory.swap_total_bytes > 0 ? swapPct : 0}
          color="teal"
        />
      </div>

      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        <DataTable
          title={t('nodes.host.filesystemsTitle')}
          variant="dense"
          columns={diskColumns}
          rows={info.disks}
          getRowKey={(d) => `${d.device}-${d.mountpoint}`}
          labels={tableLabels}
          renderMobileCard={(d) => (
            <div className="flex flex-col gap-2">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div translate="no" className="type-mono-sm truncate text-fg">
                    {d.mountpoint}
                  </div>
                  <div translate="no" className="type-mono-sm truncate text-fg-muted">
                    {d.device} ({d.fs_type})
                  </div>
                </div>
                <span className="type-mono-sm shrink-0 text-fg-secondary">
                  {t('nodes.host.colAvailable')}: {formatBytes(d.avail_bytes)}
                </span>
              </div>
              <ProportionalBar
                label={`${formatBytes(d.used_bytes)} / ${formatBytes(d.total_bytes)}`}
                percent={d.used_pct}
                color={d.used_pct > 75 ? 'warn' : 'teal'}
              />
            </div>
          )}
        />
        <DataTable
          title={t('nodes.host.interfacesTitle')}
          variant="dense"
          columns={ifaceColumns}
          rows={info.interfaces}
          getRowKey={(i) => i.name}
          labels={tableLabels}
          renderMobileCard={(iface) => {
            const addrs = [...iface.ipv4, ...iface.ipv6];
            return (
              <div className="flex flex-col gap-1.5">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex min-w-0 items-center gap-2">
                    <span translate="no" className="type-mono-sm truncate text-fg">
                      {iface.name}
                    </span>
                    <StatusBadge
                      tone={iface.state.toLowerCase() === 'up' ? 'ok' : 'muted'}
                      label={iface.state}
                      size="sm"
                    />
                  </div>
                  <span className="type-mono-sm shrink-0 text-fg-secondary">
                    {t('nodes.host.colMtu')} {iface.mtu}
                  </span>
                </div>
                <span translate="no" className="type-mono-sm break-all text-fg-secondary">
                  {addrs.length > 0 ? addrs.join(', ') : '—'}
                </span>
              </div>
            );
          }}
        />
      </div>
    </div>
  );
}
