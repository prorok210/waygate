import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { formatHostPort, formatUtcTimestamp } from '@/common/format';
import {
  Button,
  DataTable,
  EmptyState,
  GatewayHex,
  NavSettings,
  PillLabel,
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

const PROTOCOLS: ReadonlyArray<Schemas['UpstreamProtocol']> = [
  'vless',
  'shadowsocks',
  'vmess',
  'trojan',
  'wireguard',
  'socks',
  'http',
];

function DeleteGatewayIcon() {
  return (
    <svg
      width={14}
      height={14}
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="shrink-0"
    >
      <path d="M2.5 4h11" />
      <path d="M6 4V2.75A.75.75 0 0 1 6.75 2h2.5a.75.75 0 0 1 .75.75V4" />
      <path d="M4 4l.667 9.25A.75.75 0 0 0 5.415 14h5.17a.75.75 0 0 0 .748-.75L12 4" />
    </svg>
  );
}

export interface GatewaysTableProps {
  gateways: Schemas['GatewayDTO'][];
  totalCount: number;
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  protocolFilter: 'all' | Schemas['UpstreamProtocol'];
  onProtocolFilterChange: (next: 'all' | Schemas['UpstreamProtocol']) => void;
  search: string;
  onSearchChange: (next: string) => void;
  probingIds?: ReadonlySet<number>;
  probeErrorsById?: Readonly<Record<number, string>>;
  probeNodeLabel?: string;
  onAdd: () => void;
  onProbe: (gw: Schemas['GatewayDTO']) => void;
  onEdit: (gw: Schemas['GatewayDTO']) => void;
  onDelete: (gw: Schemas['GatewayDTO']) => void;
  canMutate?: boolean;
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
  probingIds,
  probeErrorsById,
  probeNodeLabel,
  onAdd,
  onProbe,
  onEdit,
  onDelete,
  canMutate = true,
}: GatewaysTableProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const isFiltered = protocolFilter !== 'all' || search.trim().length > 0;

  const columns: DataTableColumn<Schemas['GatewayDTO']>[] = [
    {
      key: 'name',
      header: t('gateways.colGateway'),
      stickyFirst: true,
      renderCell: (gw) => (
        <TwoLineEntityCell
          title={gw.name}
          subtitle={formatHostPort(gw.summary?.host, gw.summary?.port) || '—'}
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
        const probeErr = gw.last_probe_error || probeErrorsById?.[gw.id] || '';
        if (gw.last_probe_at === null && !probeErr) {
          return (
            <div className="flex flex-col items-start gap-0.5">
              <StatusBadge variant="neutral" label={t('gateways.notProbed')} size="sm" />
              <span className="type-meta text-fg-muted">{t('gateways.notProbedMeta')}</span>
            </div>
          );
        }
        const ok = gw.last_probe_at !== null && gw.last_probe_ok === true;
        return (
          <div className="flex flex-col items-start gap-1">
            <StatusBadge
              variant={ok ? 'up' : 'failed'}
              label={ok ? t('gateways.healthy') : t('gateways.probeFailed')}
              size="sm"
            />
            {gw.last_probe_at !== null ? (
              <span translate="no" className="type-mono-sm text-fg-secondary">
                {gw.last_probe_rtt_ms} {t('common.unitMs')} · {gw.last_probe_egress_ip || '—'} ·{' '}
                {formatUtcTimestamp(gw.last_probe_at)}
              </span>
            ) : null}
            {!ok && probeErr ? (
              <span translate="no" title={probeErr} className="type-mono-sm max-w-[260px] truncate text-crit">
                {probeErr}
              </span>
            ) : null}
          </div>
        );
      },
    },
    ...(canMutate
      ? [
          {
            key: 'actions',
            header: t('gateways.colActions'),
            align: 'right' as const,
            stickyLast: true,
            renderCell: (gw: Schemas['GatewayDTO']) => (
              <div
                className="inline-flex flex-nowrap items-center justify-end gap-1"
                onClick={(e) => e.stopPropagation()}
              >
                <Button
                  variant="ghost"
                  size="sm"
                  className="whitespace-nowrap"
                  leftIcon={<Probe size={13} />}
                  loading={Boolean(probingIds?.has(gw.id))}
                  title={t('gateways.probe')}
                  onClick={() => onProbe(gw)}
                >
                  {t('gateways.probe')}
                </Button>
                <Button
                  variant="danger-ghost"
                  size="sm"
                  className="size-8 p-0"
                  aria-label={t('gateways.delete')}
                  title={t('gateways.delete')}
                  onClick={() => onDelete(gw)}
                >
                  <DeleteGatewayIcon />
                </Button>
              </div>
            ),
          },
        ]
      : []),
  ];

  const renderMobileCard = (gw: Schemas['GatewayDTO']) => {
    const probeErr = gw.last_probe_error || probeErrorsById?.[gw.id] || '';
    const ok = gw.last_probe_at !== null && gw.last_probe_ok === true;
    return (
      <div className="flex flex-col gap-2.5" data-testid={`gateway-mobile-card-${gw.id}`}>
        <div className="flex items-start justify-between gap-2">
          <div className="flex min-w-0 flex-col gap-1">
            <span translate="no" className="type-table truncate font-semibold text-fg">
              {gw.name}
            </span>
            <div className="flex flex-wrap items-center gap-1.5">
              <IngressProtocolBadge protocol={gw.protocol} />
              {gw.last_probe_at === null && !probeErr ? (
                <StatusBadge variant="neutral" label={t('gateways.notProbed')} size="sm" />
              ) : (
                <StatusBadge
                  variant={ok ? 'up' : 'failed'}
                  label={ok ? t('gateways.healthy') : t('gateways.probeFailed')}
                  size="sm"
                />
              )}
            </div>
          </div>
        </div>

        <p translate="no" className="type-mono-sm wrap-anywhere text-fg-secondary">
          {formatHostPort(gw.summary?.host, gw.summary?.port) || '—'}
          {gw.last_probe_at !== null
            ? ` · ${gw.last_probe_rtt_ms} ${t('common.unitMs')}${gw.last_probe_egress_ip ? ` · ${gw.last_probe_egress_ip}` : ''}`
            : ''}
        </p>

        {!ok && probeErr ? (
          <p translate="no" className="type-mono-sm truncate text-crit">
            {probeErr}
          </p>
        ) : null}

        {canMutate ? (
          <div
            className="flex flex-wrap items-center justify-end gap-1.5 border-t border-line-divider pt-2"
            onClick={(e) => e.stopPropagation()}
          >
            <Button
              variant="ghost"
              size="sm"
              className="min-h-11 whitespace-nowrap"
              leftIcon={<Probe size={13} />}
              loading={Boolean(probingIds?.has(gw.id))}
              title={t('gateways.probe')}
              onClick={() => onProbe(gw)}
            >
              {t('gateways.probe')}
            </Button>
            <Button
              variant="danger-ghost"
              size="sm"
              className="min-h-11 min-w-11 p-0"
              aria-label={t('gateways.delete')}
              title={t('gateways.delete')}
              onClick={() => onDelete(gw)}
            >
              <DeleteGatewayIcon />
            </Button>
          </div>
        ) : null}
      </div>
    );
  };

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
      onRowClick={canMutate ? onEdit : undefined}
      labels={tableLabels}
      loading={loading}
      error={error}
      onRetry={onRetry}
      isFiltered={isFiltered}
      renderMobileCard={renderMobileCard}
      toolbar={
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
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
              onValueChange={(next) => onProtocolFilterChange(next as 'all' | Schemas['UpstreamProtocol'])}
              className="w-full sm:w-44"
            />
          </div>

          <Link
            to="/settings"
            search={{ tab: 'general' }}
            data-testid="gateways-probe-settings-link"
            aria-label={`${t('gateways.probeSettingsChip', {
              node: probeNodeLabel ?? t('gateways.probeSettingsAutoShort'),
            })} — ${t('gateways.probeSettingsConfigureAria')}`}
            title={t('gateways.probeSettingsConfigureAria')}
            className="waygate-touch-target waygate-pill inline-flex h-8 items-center gap-1.5 rounded-md border border-line-hairline bg-capsule px-3 text-[0.75rem] leading-none font-medium text-fg-secondary transition-[border-color,color,background-color] duration-150 ease-out hover:border-line-control hover:bg-elevated hover:text-fg"
          >
            <NavSettings size={13} className="shrink-0 text-fg-muted" />
            <PillLabel>
              {t('gateways.probeSettingsChip', {
                node: probeNodeLabel ?? t('gateways.probeSettingsAutoShort'),
              })}
            </PillLabel>
          </Link>
        </div>
      }
      emptyState={
        <EmptyState
          icon={<GatewayHex size={20} />}
          title={t('gateways.emptyTitle')}
          description={t('gateways.emptyDescription')}
          primaryAction={
            canMutate
              ? {
                  label: t('gateways.add'),
                  leftIcon: <Plus size={16} />,
                  onClick: onAdd,
                }
              : undefined
          }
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
