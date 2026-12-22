import { useMemo } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  DataTable,
  EmptyState,
  InlineAlertBanner,
  Probe,
  StatusBadge,
  StatusOk,
  Switch,
  TextInput,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import {
  type ProbeRowItem,
  buildProbeRows,
  computeTotalProbeRtt,
  isProbeResultDegraded,
} from '../model/probeStates';

export interface ChainProbeTableProps {
  chain: Schemas['ChainDTO'];
  nodes: Schemas['NodeDTO'][];
  gateways: Schemas['GatewayDTO'][];
  probeResult: Schemas['ChainProbeResultDTO'] | null;
  probeError?: { code?: string; message: string } | null;
  probeUrl?: string;
  onProbeUrlChange?: (next: string) => void;
  payloadProbe?: boolean;
  onPayloadProbeChange?: (next: boolean) => void;
  className?: string;
}

export function ChainProbeTable({
  chain,
  nodes,
  gateways,
  probeResult,
  probeError = null,
  probeUrl = '',
  onProbeUrlChange,
  payloadProbe = false,
  onPayloadProbeChange,
  className,
}: ChainProbeTableProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();

  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const gatewaysById = useMemo(() => new Map(gateways.map((g) => [g.id, g])), [gateways]);

  const rows = useMemo<ProbeRowItem[]>(
    () =>
      buildProbeRows(chain, probeResult, nodesById, gatewaysById, {
        timeout: t('chains.probeTimeout'),
        roleRelay: (family) => t('chains.probeRoleRelay', { family }),
        roleTermination: (family) => t('chains.probeRoleTermination', { family }),
        roleTransit: (family) => t('chains.probeRoleTransit', { family }),
        roleDirectTermination: t('chains.probeRoleDirectTermination'),
        roleBlackhole: t('chains.probeRoleBlackhole'),
        roleGatewayEgress: t('chains.probeRoleGatewayEgress'),
        detailPassthrough: t('chains.probeDetailPassthrough'),
        detailAccounting: t('chains.probeDetailAccounting'),
        detailSkippedCheck: t('chains.probeDetailSkippedCheck'),
        detailVerified: t('chains.probeDetailVerified'),
        detailDirectAccounting: t('chains.probeDetailDirectAccounting'),
        detailGatewayReachable: t('chains.probeDetailGatewayReachable'),
        detailEgressIp: (ip) => t('chains.probeDetailEgressIp', { ip }),
        detailFailed: t('chains.probeDetailFailed'),
        detailGatewayFailed: t('chains.probeDetailGatewayFailed'),
        stageHandshake: t('chains.probeStageHandshake'),
        stagePayloadStall: t('chains.probeStagePayloadStall'),
        stagePayloadStallBytes: (bytes) => t('chains.probeStagePayloadStallBytes', { bytes }),
        stagePayloadError: t('chains.probeStagePayloadError'),
        egressGatewayFallback: t('chains.fieldEgressGateway'),
        privateOverlay: t('chains.transitPrivateShort'),
        unitMs: t('common.unitMs'),
      }),
    [chain, probeResult, nodesById, gatewaysById, t],
  );

  const totalProbeRtt = useMemo(
    () => (probeResult ? computeTotalProbeRtt(probeResult) : null),
    [probeResult],
  );
  const egressIp = probeResult?.gateway_probe?.egress_ip ?? '';

  const renderStatusBadge = (row: ProbeRowItem) => {
    if (row.statusVariant === 'pass') {
      return (
        <StatusBadge tone="ok" icon={<StatusOk size={14} />} label={t('chains.probeStatusPass')} size="sm" />
      );
    }
    if (row.statusVariant === 'degraded') {
      return <StatusBadge variant="warning" label={t('chains.probeStatusDegraded')} size="sm" />;
    }
    if (row.statusVariant === 'skipped_relay') {
      return <StatusBadge variant="muted" label={t('chains.probeStatusSkippedRelay')} size="sm" />;
    }
    if (row.statusVariant === 'skipped') {
      return <StatusBadge variant="warning" label={t('chains.probeStatusSkipped')} size="sm" />;
    }
    return <StatusBadge variant="failed" label={t('chains.probeStatusFailed')} size="sm" />;
  };

  const rttColorClass = (tone: ProbeRowItem['rttTone']) =>
    tone === 'ok'
      ? 'text-ok'
      : tone === 'warn'
        ? 'text-warn'
        : tone === 'crit'
          ? 'text-crit'
          : 'text-fg-secondary';

  const columns: DataTableColumn<ProbeRowItem>[] = [
    {
      key: 'hop',
      header: t('chains.probeColHop'),
      renderCell: (row) => (
        <span
          translate="no"
          className={cn(
            'type-mono-sm whitespace-nowrap',
            row.isTerminating ? 'text-accent-signal' : 'text-fg-secondary',
          )}
        >
          {row.hopLabel}
        </span>
      ),
    },
    {
      key: 'entity',
      header: t('chains.probeColEntity'),
      renderCell: (row) => <TwoLineEntityCell title={row.entityName} subtitle={row.entitySubtitle} />,
    },
    {
      key: 'role',
      header: t('chains.probeColRole'),
      renderCell: (row) => (
        <span className="type-mono-sm whitespace-nowrap text-fg">{row.roleAndTransit}</span>
      ),
    },
    {
      key: 'rtt',
      header: t('chains.probeColRtt'),
      align: 'right',
      renderCell: (row) => (
        <span
          data-testid={`probe-row-rtt-${row.id}`}
          className={cn('type-mono-sm whitespace-nowrap', rttColorClass(row.rttTone))}
        >
          {row.rttDisplay}
        </span>
      ),
    },
    {
      key: 'status',
      header: t('chains.probeColStatus'),
      renderCell: renderStatusBadge,
    },
    {
      key: 'detail',
      header: t('chains.probeColDetail'),
      renderCell: (row) => <span className="type-mono-sm text-fg-secondary">{row.detailText}</span>,
    },
  ];

  const renderMobileCard = (row: ProbeRowItem) => (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <span
            translate="no"
            className={cn(
              'type-mono-sm shrink-0',
              row.isTerminating ? 'text-accent-signal' : 'text-fg-secondary',
            )}
          >
            {row.hopLabel}
          </span>
          <span translate="no" className="type-table truncate font-semibold text-fg">
            {row.entityName}
          </span>
        </div>
        <span className={cn('type-mono-sm shrink-0', rttColorClass(row.rttTone))}>{row.rttDisplay}</span>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="type-mono-sm text-fg-muted">{row.roleAndTransit}</span>
        {renderStatusBadge(row)}
      </div>
      <span className="type-mono-sm text-fg-secondary">{row.detailText}</span>
    </div>
  );

  const isDegradedSummary = isProbeResultDegraded(probeResult);
  const degradedBase = probeResult?.error
    ? t('chains.probeDegradedSummaryWithError', { rtt: totalProbeRtt ?? 0, error: probeResult.error })
    : t('chains.probeDegradedSummary', { rtt: totalProbeRtt ?? 0 });
  const payloadKib =
    probeResult?.payload_probe && probeResult.payload_bytes
      ? Math.round(probeResult.payload_bytes / 1024)
      : probeResult?.payload_probe
        ? 64
        : null;
  const payloadSummaryTag =
    payloadKib !== null ? t('chains.probePayloadSummaryTag', { kib: payloadKib }) : null;
  const baseSummaryText = probeResult
    ? probeResult.ok
      ? isDegradedSummary
        ? egressIp
          ? `${degradedBase} · ${t('chains.probeDetailEgressIp', { ip: egressIp })}`
          : degradedBase
        : egressIp
          ? t('chains.probeTotalRttWithEgress', { rtt: totalProbeRtt ?? 0, ip: egressIp })
          : t('chains.probeTotalRtt', { rtt: totalProbeRtt ?? 0 })
      : probeResult.error
        ? t('chains.probeFailedSummaryWithError', { error: probeResult.error })
        : t('chains.probeFailedSummary')
    : null;
  const summaryText =
    baseSummaryText && payloadSummaryTag ? `${payloadSummaryTag} · ${baseSummaryText}` : baseSummaryText;

  const toolbar = (
    <div className="flex w-full flex-wrap items-center justify-end gap-2 md:w-auto">
      {summaryText ? (
        <span
          translate="no"
          className={cn(
            'type-mono-sm mr-2',
            !probeResult?.ok ? 'text-crit' : isDegradedSummary ? 'text-warn' : 'text-ok',
          )}
        >
          {summaryText}
        </span>
      ) : null}
      {onPayloadProbeChange ? (
        <label className="type-meta flex cursor-pointer items-center gap-2 whitespace-nowrap text-fg-secondary">
          <Switch
            checked={payloadProbe}
            onCheckedChange={(checked) => onPayloadProbeChange(checked)}
            aria-label={t('chains.probePayloadToggleAria')}
            data-testid="chain-payload-probe-toggle"
          />
          <span>{t('chains.probePayloadToggle')}</span>
        </label>
      ) : null}
      {onProbeUrlChange ? (
        <TextInput
          value={probeUrl}
          onChange={(e) => onProbeUrlChange(e.target.value)}
          placeholder={t('chains.probeUrlPlaceholder')}
          aria-label={t('chains.probeUrlAria')}
          monospace
          className="w-full sm:w-72"
        />
      ) : null}
    </div>
  );

  return (
    <section
      aria-label={t('chains.probeTableAria', { name: chain.name })}
      data-testid="chain-probe-table"
      className={cn('flex flex-col gap-3', className)}
    >
      {probeError ? (
        <InlineAlertBanner severity="error" code={probeError.code} message={probeError.message} />
      ) : null}

      <DataTable
        title={t('chains.probeTableTitle', { name: chain.name })}
        columns={columns}
        rows={rows}
        getRowKey={(row) => row.id}
        labels={tableLabels}
        variant="dense"
        toolbar={toolbar}
        renderMobileCard={renderMobileCard}
        emptyState={
          <EmptyState
            icon={<Probe size={20} />}
            title={t('chains.probeEmptyTitle')}
            description={t('chains.probeEmptyDescription')}
          />
        }
      />
    </section>
  );
}
