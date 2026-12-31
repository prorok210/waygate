import type { Schemas } from '@/api/types';
import { formatBytes } from '@/common/format';
import { formatApiError } from '@/common/formatApiError';
import {
  CopyableValue,
  DataTable,
  InlineAlertBanner,
  ProportionalBar,
  Skeleton,
  StatusBadge,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';

export interface NodeHostTablesSectionProps {
  info?: Schemas['NodeHostInfoDTO'];
  isLoading: boolean;
  isFetching: boolean;
  errorInfo: { code: string; message: string } | null;
  onRefresh: () => void;
}

export function NodeHostTablesSection({
  info,
  isLoading,
  isFetching,
  errorInfo,
  onRefresh,
}: NodeHostTablesSectionProps) {
  const { t, lang } = useI18n();
  const tableLabels = useDataTableLabels();

  const diskColumns: DataTableColumn<Schemas['HostDiskInfoDTO']>[] = [
    {
      key: 'mount',
      header: t('nodes.host.colMountpoint'),
      renderCell: (d) => (
        <div className="flex flex-col gap-0.5">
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
          label={`${formatBytes(d.used_bytes, lang)} / ${formatBytes(d.total_bytes, lang)}`}
          percent={d.used_pct}
          color={d.used_pct > 75 ? 'warn' : 'teal'}
        />
      ),
    },
    {
      key: 'avail',
      header: t('nodes.host.colAvailable'),
      align: 'right',
      renderCell: (d) => (
        <span className="type-mono-sm text-fg-secondary">{formatBytes(d.avail_bytes, lang)}</span>
      ),
    },
  ];

  const formatInterfaceState = (rawState: string): string => {
    const normalized = rawState.trim().toLowerCase();
    if (normalized === 'up') return t('nodes.host.ifaceUp');
    if (normalized === 'down') return t('nodes.host.ifaceDown');
    if (normalized === 'unknown') return t('nodes.host.ifaceUnknown');
    return rawState;
  };

  const ifaceColumns: DataTableColumn<Schemas['HostInterfaceInfoDTO']>[] = [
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
            label={formatInterfaceState(iface.state)}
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
        if (addrs.length === 0) {
          return <span className="type-mono-sm text-fg-muted">—</span>;
        }
        return (
          <div className="flex flex-col items-start gap-0.5">
            {addrs.map((addr) => (
              <CopyableValue key={addr} value={addr} className="text-fg-secondary" />
            ))}
          </div>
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
    <section
      data-testid="node-host-resources-section"
      aria-label={t('nodes.host.resourcesTitle')}
      className="flex flex-col gap-3"
    >
      {isLoading && !info ? (
        <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
          <Skeleton variant="card" className="h-36" />
          <Skeleton variant="card" className="h-36" />
        </div>
      ) : errorInfo ? (
        (() => {
          const formatted = formatApiError({ code: errorInfo.code, message: errorInfo.message, lang });
          return (
            <InlineAlertBanner
              severity="warning"
              title={formatted.title}
              code={formatted.displayCode}
              message={formatted.message}
              details={formatted.details}
              action={{
                label: t('nodes.host.retryHostInfo'),
                onClick: onRefresh,
                loading: isFetching,
              }}
            />
          );
        })()
      ) : info ? (
        <div className="grid grid-cols-1 items-start gap-4 xl:grid-cols-2">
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
                    {t('nodes.host.colAvailable')}: {formatBytes(d.avail_bytes, lang)}
                  </span>
                </div>
                <ProportionalBar
                  label={`${formatBytes(d.used_bytes, lang)} / ${formatBytes(d.total_bytes, lang)}`}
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
                        label={formatInterfaceState(iface.state)}
                        size="sm"
                      />
                    </div>
                    <span className="type-mono-sm shrink-0 text-fg-secondary">
                      {t('nodes.host.colMtu')} {iface.mtu}
                    </span>
                  </div>
                  {addrs.length > 0 ? (
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5">
                      {addrs.map((addr) => (
                        <CopyableValue key={addr} value={addr} className="text-fg-secondary" />
                      ))}
                    </div>
                  ) : (
                    <span className="type-mono-sm text-fg-muted">—</span>
                  )}
                </div>
              );
            }}
          />
        </div>
      ) : null}
    </section>
  );
}
