import type { ReactNode } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { formatBps, formatBytes } from '@/common/format';
import { Button, Key, RingGauge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { resolveSingboxTelemetrySupport } from '../model/coreInstall';
import { classifyDiskUsage } from '../model/nodeTelemetry';
import { getNodeCoreStatus, isNodeCoreConfigured } from '../model/nodeValidation';
import { NodeDetailHeader } from './NodeDetailHeader';
import { NodeEndpointsCard, NodeRelationsCard } from './NodeHeaderColumns';
import { NodeHostTablesSection } from './NodeHostTablesSection';

export interface NodeOverviewTabProps {
  detail: Schemas['NodeDetailDTO'];
  mirrorsSlot?: ReactNode;
  onOpenCoreTab?: () => void;
  onOpenProvidersTab?: () => void;
  hostInfo?: Schemas['NodeHostInfoDTO'];
  hostInfoLoading?: boolean;
  hostInfoFetching?: boolean;
  hostInfoError?: { code: string; message: string } | null;
  onRefreshHostInfo?: () => void;
  canRevokeCert?: boolean;
  onRevokeCert?: () => void;
  canMutate?: boolean;
}

export function NodeOverviewTab({
  detail,
  mirrorsSlot,
  onOpenCoreTab,
  onOpenProvidersTab,
  hostInfo,
  hostInfoLoading = false,
  hostInfoFetching = false,
  hostInfoError = null,
  onRefreshHostInfo,
  canRevokeCert = false,
  onRevokeCert,
  canMutate = true,
}: NodeOverviewTabProps) {
  const { t, lang } = useI18n();
  const { node, latest_metrics, xray_status, chains, dns_provider } = detail;
  const boundProviders = dns_provider ? [dns_provider] : [];

  const coreConfigured = isNodeCoreConfigured(node);
  const coreStatus = getNodeCoreStatus(node, xray_status.xray_up);
  const showActiveUsers =
    coreConfigured &&
    (coreStatus.coreType === 'xray' ||
      (coreStatus.coreType === 'singbox' &&
        resolveSingboxTelemetrySupport(node).statsMode !== 'unavailable'));
  const isCoreLive = node.enabled && coreStatus.running;

  const diskSummary = classifyDiskUsage(latest_metrics);
  const cpuMeterPct =
    latest_metrics && Number.isFinite(latest_metrics.cpu_pct) ? latest_metrics.cpu_pct : null;
  const memPct =
    latest_metrics &&
    Number.isFinite(latest_metrics.mem_used_bytes) &&
    Number.isFinite(latest_metrics.mem_total_bytes) &&
    latest_metrics.mem_total_bytes > 0
      ? (latest_metrics.mem_used_bytes / latest_metrics.mem_total_bytes) * 100
      : null;
  const diskMeterPct =
    latest_metrics && Number.isFinite(latest_metrics.disk_used_pct) ? latest_metrics.disk_used_pct : null;

  const swapTotal = hostInfo?.memory?.swap_total_bytes ?? 0;
  const swapUsed = hostInfo?.memory?.swap_used_bytes ?? 0;
  const hasSwap = Boolean(hostInfo?.memory) && swapTotal > 0;
  const swapPct = hasSwap ? (swapUsed / swapTotal) * 100 : null;

  const rootDisk = hostInfo?.disks?.find((d) => d.mountpoint === '/') ?? hostInfo?.disks?.[0];
  const diskCaption = rootDisk
    ? t('nodes.overview.memoryRatio', {
        used: formatBytes(rootDisk.used_bytes, lang),
        total: formatBytes(rootDisk.total_bytes, lang),
      })
    : diskSummary.level === 'critical'
      ? t('nodes.overview.diskCritical')
      : diskSummary.level === 'elevated'
        ? t('nodes.overview.diskElevated')
        : diskSummary.level === 'healthy'
          ? t('nodes.overview.diskHealthy')
          : t('nodes.overview.awaitingMetrics');

  const netRxBps =
    latest_metrics && Number.isFinite(latest_metrics.net_rx_bps)
      ? Math.max(0, latest_metrics.net_rx_bps)
      : null;
  const netTxBps =
    latest_metrics && Number.isFinite(latest_metrics.net_tx_bps)
      ? Math.max(0, latest_metrics.net_tx_bps)
      : null;
  const hasNetworkMetrics = netRxBps !== null && netTxBps !== null;

  return (
    <div className="flex flex-col gap-4">
      {!coreConfigured ? (
        <div
          data-testid="agent-only-overview-banner"
          className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-info/35 bg-info-tint/25 px-5 py-3"
        >
          <div className="flex flex-col gap-0.5">
            <span className="type-table font-semibold text-fg">
              {t('nodes.overview.agentOnlyBannerTitle')}
            </span>
            <span className="type-meta text-fg-secondary">
              {t('nodes.overview.agentOnlyBannerDescription')}
            </span>
          </div>
          {onOpenCoreTab ? (
            <Button variant="primary" size="sm" onClick={onOpenCoreTab}>
              {t('nodes.overview.configureCoreCta')}
            </Button>
          ) : null}
        </div>
      ) : null}

      {/* 1. Unified 3-column Identity & Runtime Strip (Host OS | Agent | Core) */}
      <NodeDetailHeader
        detail={detail}
        hostInfo={hostInfo}
        hostInfoLoading={hostInfoLoading}
        hostInfoError={Boolean(hostInfoError)}
        onRetryHostInfo={onRefreshHostInfo}
        onOpenCoreTab={onOpenCoreTab}
      />

      {/* 2. Symmetric Endpoints + Linked Resources Row */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <NodeEndpointsCard node={node} />
        <NodeRelationsCard
          chains={chains}
          boundProviders={boundProviders}
          coreConfigured={coreConfigured}
          mirrorsSlot={mirrorsSlot}
          onOpenProvidersTab={onOpenProvidersTab}
          canMutate={canMutate}
        />
      </div>

      {/* 3. Full-width Live Vitals Card */}
      <section
        data-testid="node-overview-vitals"
        aria-label={t('nodes.tabs.overview')}
        className="waygate-card overflow-hidden rounded-lg border border-line-hairline bg-surface"
      >
        <div className="grid grid-cols-2 gap-x-4 gap-y-5 p-5 sm:grid-cols-4">
          <div className="flex min-w-0 flex-col items-center gap-2 text-center">
            <RingGauge
              percent={cpuMeterPct ?? 0}
              centerValue={cpuMeterPct !== null ? `${cpuMeterPct.toFixed(1)}%` : '—'}
              centerLabel={t('nodes.overview.cpuLabel')}
              tone={cpuMeterPct !== null ? 'teal' : 'muted'}
              autoEscalate
              sizeVariant="md"
              interactive={false}
            />
            <span className="type-meta max-w-full truncate text-fg-secondary tabular-nums">
              {hostInfo?.cpu
                ? t('nodes.host.vcpu', { cores: hostInfo.cpu.cores })
                : latest_metrics
                  ? t('nodes.overview.cpuLabel')
                  : t('nodes.overview.awaitingMetrics')}
            </span>
          </div>

          <div className="flex min-w-0 flex-col items-center gap-2 text-center">
            <RingGauge
              percent={memPct ?? 0}
              centerValue={memPct !== null ? `${memPct.toFixed(1)}%` : '—'}
              centerLabel={t('nodes.overview.memoryLabel')}
              tone={memPct !== null ? 'violet' : 'muted'}
              autoEscalate
              sizeVariant="md"
              interactive={false}
            />
            <span className="type-meta max-w-full truncate text-fg-secondary tabular-nums">
              {memPct !== null && latest_metrics
                ? t('nodes.overview.memoryRatio', {
                    used: formatBytes(latest_metrics.mem_used_bytes, lang),
                    total: formatBytes(latest_metrics.mem_total_bytes, lang),
                  })
                : t('nodes.overview.awaitingMetrics')}
            </span>
          </div>

          <div className="flex min-w-0 flex-col items-center gap-2 text-center">
            <RingGauge
              percent={swapPct ?? 0}
              centerValue={swapPct !== null ? `${swapPct.toFixed(1)}%` : '—'}
              centerLabel={t('nodes.overview.swapLabel')}
              tone={swapPct !== null ? 'info' : 'muted'}
              autoEscalate
              sizeVariant="md"
              interactive={false}
            />
            <span className="type-meta max-w-full truncate text-fg-secondary tabular-nums">
              {hasSwap
                ? t('nodes.overview.memoryRatio', {
                    used: formatBytes(swapUsed, lang),
                    total: formatBytes(swapTotal, lang),
                  })
                : hostInfo
                  ? t('nodes.host.swapNotConfiguredShort')
                  : t('nodes.overview.awaitingMetrics')}
            </span>
          </div>

          <div className="flex min-w-0 flex-col items-center gap-2 text-center">
            <RingGauge
              percent={diskMeterPct ?? 0}
              centerValue={diskSummary.value}
              centerLabel={t('nodes.overview.diskLabel')}
              tone={diskMeterPct !== null ? 'ok' : 'muted'}
              autoEscalate
              sizeVariant="md"
              interactive={false}
            />
            <span
              className={cn(
                'type-meta max-w-full truncate tabular-nums',
                diskSummary.tone === 'crit'
                  ? 'text-crit'
                  : diskSummary.tone === 'warn'
                    ? 'text-warn'
                    : 'text-fg-secondary',
              )}
            >
              {diskCaption}
            </span>
          </div>
        </div>

        <div
          className={cn(
            'grid grid-cols-1 divide-y divide-line-divider border-t border-line-divider bg-canvas/35 sm:divide-x sm:divide-y-0',
            showActiveUsers ? 'sm:grid-cols-3' : 'sm:grid-cols-2',
          )}
        >
          <div className="flex min-w-0 flex-col gap-1 px-5 py-3.5">
            <span className="text-[0.6875rem] font-semibold tracking-[0.06em] text-fg-muted uppercase">
              {t('nodes.overview.network')}
            </span>
            <span className="text-[1.125rem] leading-tight font-semibold text-fg tabular-nums">
              {hasNetworkMetrics ? formatBps(netRxBps + netTxBps) : '—'}
            </span>
            <span className="type-mono-sm truncate text-fg-secondary tabular-nums">
              {hasNetworkMetrics
                ? t('nodes.overview.networkBreakdown', {
                    rx: formatBps(netRxBps),
                    tx: formatBps(netTxBps),
                  })
                : t('nodes.overview.awaitingMetrics')}
            </span>
          </div>

          <div data-testid="overview-active-sockets" className="flex min-w-0 flex-col gap-1 px-5 py-3.5">
            <span className="text-[0.6875rem] font-semibold tracking-[0.06em] text-fg-muted uppercase">
              {t('nodes.host.sockets')}
            </span>
            <span className="text-[1.125rem] leading-tight font-semibold text-fg tabular-nums">
              {hostInfo?.connections ? String(hostInfo.connections.total) : '—'}
            </span>
            <span className="type-mono-sm truncate text-fg-secondary tabular-nums">
              {hostInfo?.connections
                ? `TCP ${hostInfo.connections.tcp} · UDP ${hostInfo.connections.udp}${
                    hostInfo.connections.tcp_time_wait !== undefined
                      ? ` · TW ${hostInfo.connections.tcp_time_wait}`
                      : ''
                  }`
                : t('nodes.header.hostUnavailable')}
            </span>
          </div>

          {showActiveUsers ? (
            <div className="flex min-w-0 flex-col gap-1 px-5 py-3.5">
              <span className="text-[0.6875rem] font-semibold tracking-[0.06em] text-fg-muted uppercase">
                {t('nodes.overview.activeUsers')}
              </span>
              <span className="text-[1.125rem] leading-tight font-semibold text-fg tabular-nums">
                {latest_metrics ? String(latest_metrics.active_users) : String(xray_status.active_users)}
              </span>
              <span className="type-meta truncate text-fg-secondary">
                {isCoreLive ? t('nodes.overview.activeUsersLive') : t('nodes.overview.activeUsersCoreDown')}
              </span>
            </div>
          ) : null}
        </div>
      </section>

      {/* 4. Symmetric Filesystems + Network Interfaces Row */}
      {onRefreshHostInfo ? (
        <NodeHostTablesSection
          info={hostInfo}
          isLoading={hostInfoLoading}
          isFetching={hostInfoFetching}
          errorInfo={hostInfoError}
          onRefresh={onRefreshHostInfo}
        />
      ) : null}

      {canRevokeCert && onRevokeCert ? (
        <section
          aria-label={t('nodes.mtls.revokeButton')}
          className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-crit/30 bg-crit-tint/15 px-5 py-3.5"
        >
          <div className="flex min-w-0 flex-col gap-0.5">
            <span className="type-table font-semibold text-fg">{t('nodes.mtls.revokeButton')}</span>
            <span className="type-meta text-fg-secondary">{t('nodes.mtls.revokeDialogSubtitle')}</span>
          </div>
          <Button
            type="button"
            variant="danger-outline"
            size="sm"
            leftIcon={<Key size={13} />}
            data-testid="node-revoke-cert-btn"
            onClick={onRevokeCert}
          >
            {t('nodes.mtls.revokeButton')}
          </Button>
        </section>
      ) : null}
    </div>
  );
}
