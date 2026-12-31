import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { formatHostPort, formatUtcTimestamp } from '@/common/format';
import {
  Button,
  CopyableValue,
  DataTable,
  EditIcon,
  EmptyState,
  GatewayHex,
  NavSettings,
  PillLabel,
  Plus,
  Probe,
  ProtocolBadge,
  RowActionButton,
  RowActionsGroup,
  SecurityBadge,
  Select,
  StatusBadge,
  TextInput,
  Trash,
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
  onInspect: (gw: Schemas['GatewayDTO']) => void;
  selectedGatewayId?: number | null;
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
  onInspect,
  selectedGatewayId = null,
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
      className: 'w-[18%]',
      renderCell: (gw) => (
        <span translate="no" title={gw.name} className="type-table block truncate font-medium text-fg">
          {gw.name}
        </span>
      ),
    },
    {
      key: 'endpoint',
      header: t('gateways.colEndpoint'),
      className: 'w-[22%]',
      renderCell: (gw) => (
        <CopyableValue
          value={formatHostPort(gw.summary?.host, gw.summary?.port) || ''}
          className="text-fg-secondary tabular-nums"
        />
      ),
    },
    {
      key: 'protocol',
      header: t('gateways.colProtocol'),
      className: 'w-[14%]',
      renderCell: (gw) => <IngressProtocolBadge protocol={gw.protocol} />,
    },
    {
      key: 'transport',
      header: t('gateways.colTransportSecurity'),
      className: 'w-[17%]',
      renderCell: (gw) => {
        const transport = (gw.summary?.transport || '').trim();
        const security = (gw.summary?.security || 'none').trim();
        return (
          <div className="flex flex-wrap items-center gap-1.5">
            {transport ? (
              <ProtocolBadge protocol={transport} size="xs" />
            ) : (
              <span className="type-mono-sm text-fg-muted">—</span>
            )}
            <SecurityBadge mode={security} label={security} size="xs" className="mono" />
          </div>
        );
      },
    },
    {
      key: 'probe',
      header: t('gateways.colProbeStatus'),
      className: 'w-[20%]',
      renderCell: (gw) => {
        const probeErr = gw.last_probe_error || probeErrorsById?.[gw.id] || '';
        const isProbing = Boolean(probingIds?.has(gw.id));
        if (isProbing) {
          return (
            <span className="type-meta font-medium whitespace-nowrap text-series-teal">
              {t('gateways.probing')}
            </span>
          );
        }
        if (gw.last_probe_at === null && !probeErr) {
          return <span className="type-meta whitespace-nowrap text-fg-muted">{t('gateways.notProbed')}</span>;
        }
        const ok = gw.last_probe_at !== null && gw.last_probe_ok === true;
        const fullProbeTs = gw.last_probe_at ? formatUtcTimestamp(gw.last_probe_at) : '';
        const egressIp = (gw.last_probe_egress_ip || '').trim();
        const hostIp = (gw.summary?.host || '').trim();
        const tooltipParts = [
          fullProbeTs || null,
          egressIp && egressIp !== hostIp ? egressIp : null,
          !ok && probeErr ? probeErr : null,
        ].filter(Boolean);
        if (ok) {
          return (
            <span
              translate="no"
              title={tooltipParts.join(' · ') || undefined}
              className="type-mono-sm whitespace-nowrap tabular-nums text-ok"
            >
              {gw.last_probe_rtt_ms} {t('common.unitMs')} ✓
            </span>
          );
        }
        return (
          <div title={tooltipParts.join(' · ') || undefined} className="flex flex-col items-start gap-0.5">
            <span className="type-meta font-medium whitespace-nowrap text-crit">
              {t('gateways.probeFailed')}
            </span>
            {probeErr ? (
              <span translate="no" className="type-mono-sm max-w-[220px] truncate text-crit/85">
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
            className: 'w-[108px] whitespace-nowrap pl-2 last:pr-3',
            renderCell: (gw: Schemas['GatewayDTO']) => {
              const isProbing = Boolean(probingIds?.has(gw.id));
              return (
                <RowActionsGroup>
                  <RowActionButton
                    icon={<Probe size={14} />}
                    label={t('gateways.probe')}
                    loading={isProbing}
                    onClick={() => onProbe(gw)}
                  />
                  <RowActionButton
                    icon={<EditIcon size={14} />}
                    label={t('gateways.edit')}
                    testId={`gateway-edit-${gw.id}`}
                    onClick={() => onEdit(gw)}
                  />
                  <RowActionButton
                    tone="danger"
                    icon={<Trash size={14} />}
                    label={t('gateways.delete')}
                    onClick={() => onDelete(gw)}
                  />
                </RowActionsGroup>
              );
            },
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
            ? ` · ${gw.last_probe_rtt_ms} ${t('common.unitMs')}${
                gw.last_probe_egress_ip && gw.last_probe_egress_ip !== gw.summary?.host
                  ? ` · ${gw.last_probe_egress_ip}`
                  : ''
              }`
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
              variant="ghost"
              size="sm"
              className="min-h-11 whitespace-nowrap"
              leftIcon={<EditIcon size={13} />}
              title={t('gateways.edit')}
              onClick={() => onEdit(gw)}
            >
              {t('gateways.edit')}
            </Button>
            <Button
              variant="danger-ghost"
              size="sm"
              className="min-h-11 whitespace-nowrap"
              leftIcon={<Trash size={13} />}
              title={t('gateways.delete')}
              onClick={() => onDelete(gw)}
            >
              {t('gateways.delete')}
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
      tableClassName="min-w-[820px] table-fixed"
      getRowKey={(gw) => gw.id}
      onRowClick={onInspect}
      selectedRowKey={selectedGatewayId}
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
