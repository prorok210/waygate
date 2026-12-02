import type { GatewayDTO, UpstreamProtocol } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  DataTable,
  EmptyState,
  GatewayHex,
  Plus,
  Probe,
  Select,
  StatusBadge,
  TextInput,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn, SelectOption } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { IngressProtocolBadge } from './IngressProtocolBadge';

const PROTOCOLS: ReadonlyArray<UpstreamProtocol> = [
  'vless',
  'shadowsocks',
  'vmess',
  'trojan',
  'wireguard',
  'socks',
  'http',
];

export interface GatewaysTableProps {
  gateways: GatewayDTO[];
  totalCount: number;
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  protocolFilter: 'all' | UpstreamProtocol;
  onProtocolFilterChange: (next: 'all' | UpstreamProtocol) => void;
  search: string;
  onSearchChange: (next: string) => void;
  onAdd: () => void;
  onProbe: (gw: GatewayDTO) => void;
  onEdit: (gw: GatewayDTO) => void;
  onDelete: (gw: GatewayDTO) => void;
}

export function GatewaysTable({
  gateways,
  totalCount,
  loading,
  error,
  onRetry,
  protocolFilter,
  onProtocolFilterChange,
  search,
  onSearchChange,
  onAdd,
  onProbe,
  onEdit,
  onDelete,
}: GatewaysTableProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const isFiltered = protocolFilter !== 'all' || search.trim().length > 0;

  const columns: DataTableColumn<GatewayDTO>[] = [
    {
      key: 'name',
      header: t('gateways.colGateway'),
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
      header: t('gateways.colProtocol'),
      renderCell: (gw) => <IngressProtocolBadge protocol={gw.protocol} />,
    },
    {
      key: 'transport',
      header: t('gateways.colTransportSecurity'),
      renderCell: (gw) => (
        <div className="flex flex-col gap-0.5">
          <span translate="no" className="type-mono-sm text-fg">
            {gw.summary?.transport ?? '—'} · {gw.summary?.security ?? 'none'}
          </span>
          {gw.summary?.sni ? (
            <span translate="no" className="type-mono-sm text-fg-muted">
              {t('gateways.sniPrefix', { sni: gw.summary.sni })}
            </span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'probe',
      header: t('gateways.colProbeStatus'),
      renderCell: (gw) => {
        if (gw.last_probe_at === null) {
          return (
            <div className="flex flex-col items-start gap-1">
              <StatusBadge tone="muted" label={t('gateways.notProbed')} size="sm" />
              <span className="type-mono-sm text-fg-muted">{t('gateways.notProbedMeta')}</span>
            </div>
          );
        }
        return (
          <div className="flex flex-col items-start gap-1">
            <StatusBadge
              variant={gw.last_probe_ok ? 'up' : 'failed'}
              label={gw.last_probe_ok ? t('gateways.healthy') : t('gateways.probeFailed')}
              size="sm"
            />
            <span translate="no" className="type-mono-sm text-fg-secondary">
              {gw.last_probe_rtt_ms} ms · {gw.last_probe_egress_ip || '—'} ·{' '}
              {formatUtcTimestamp(gw.last_probe_at)}
            </span>
          </div>
        );
      },
    },
    {
      key: 'actions',
      header: t('gateways.colActions'),
      align: 'right',
      stickyLast: true,
      renderCell: (gw) => (
        <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
          <Button variant="secondary" size="sm" leftIcon={<Probe size={12} />} onClick={() => onProbe(gw)}>
            {t('gateways.probe')}
          </Button>
          <Button variant="ghost" size="sm" onClick={() => onEdit(gw)}>
            {t('gateways.edit')}
          </Button>
          <Button variant="danger-outline" size="sm" onClick={() => onDelete(gw)}>
            {t('gateways.delete')}
          </Button>
        </div>
      ),
    },
  ];

  const renderMobileCard = (gw: GatewayDTO) => (
    <div className="flex flex-col gap-2.5" data-testid={`gateway-mobile-card-${gw.id}`}>
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col gap-1">
          <span translate="no" className="type-table truncate font-semibold text-fg">
            {gw.name}
          </span>
          <div className="flex flex-wrap items-center gap-1.5">
            <IngressProtocolBadge protocol={gw.protocol} />
            {gw.last_probe_at === null ? (
              <StatusBadge tone="muted" label={t('gateways.notProbed')} size="sm" />
            ) : (
              <StatusBadge
                variant={gw.last_probe_ok ? 'up' : 'failed'}
                label={gw.last_probe_ok ? t('gateways.healthy') : t('gateways.probeFailed')}
                size="sm"
              />
            )}
          </div>
        </div>
      </div>

      <p translate="no" className="type-mono-sm truncate text-fg-secondary">
        {gw.summary?.host ?? '—'}:{gw.summary?.port ?? '—'}
        {gw.last_probe_at !== null
          ? ` · ${gw.last_probe_rtt_ms} ms${gw.last_probe_egress_ip ? ` · ${gw.last_probe_egress_ip}` : ''}`
          : ''}
      </p>

      <div className="flex flex-wrap items-center gap-2 border-t border-line-divider pt-2">
        <Button
          variant="secondary"
          size="sm"
          className="min-h-11 flex-1"
          leftIcon={<Probe size={13} />}
          onClick={() => onProbe(gw)}
        >
          {t('gateways.probe')}
        </Button>
        <Button variant="ghost" size="sm" className="min-h-11" onClick={() => onEdit(gw)}>
          {t('gateways.edit')}
        </Button>
        <Button variant="danger-outline" size="sm" className="min-h-11" onClick={() => onDelete(gw)}>
          {t('gateways.delete')}
        </Button>
      </div>
    </div>
  );

  const protocolOptions: SelectOption[] = [
    { value: 'all', label: t('gateways.allProtocols', { count: totalCount }) },
    ...PROTOCOLS.map((proto) => ({ value: proto, label: proto.toUpperCase() })),
  ];

  const resetFilters = () => {
    onProtocolFilterChange('all');
    onSearchChange('');
  };

  return (
    <DataTable
      title={t('gateways.tableTitle')}
      columns={columns}
      rows={gateways}
      getRowKey={(gw) => gw.id}
      labels={tableLabels}
      loading={loading}
      error={error}
      onRetry={onRetry}
      isFiltered={isFiltered}
      renderMobileCard={renderMobileCard}
      toolbar={
        <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
          <TextInput
            aria-label={t('gateways.searchAria')}
            placeholder={t('gateways.searchPlaceholder')}
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            className="h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-56"
          />
          <Select
            size="sm"
            aria-label={t('gateways.filterProtocolAria')}
            value={protocolFilter}
            options={protocolOptions}
            onValueChange={(next) => onProtocolFilterChange(next as 'all' | UpstreamProtocol)}
            className="w-full sm:w-44"
          />
          {isFiltered ? (
            <Button variant="ghost" size="sm" onClick={resetFilters}>
              {t('common.reset')}
            </Button>
          ) : null}
        </div>
      }
      emptyState={
        <EmptyState
          icon={<GatewayHex size={20} />}
          title={t('gateways.emptyTitle')}
          description={t('gateways.emptyDescription')}
          primaryAction={{
            label: t('gateways.add'),
            leftIcon: <Plus size={16} />,
            onClick: onAdd,
          }}
        />
      }
      filteredEmptyState={
        <EmptyState
          icon={<GatewayHex size={20} />}
          title={t('gateways.filteredEmptyTitle')}
          description={t('gateways.filteredEmptyDescription')}
          secondaryAction={{
            label: t('gateways.clearFilters'),
            onClick: resetFilters,
          }}
        />
      }
    />
  );
}
