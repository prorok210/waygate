import type { CloudServerDTO, NodeProviderInfoDTO } from '@/api/types';
import { Button, InlineAlertBanner, InsetMiniTile, Pill, Refresh, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { getCloudVmStatusTone } from '../model/serverDiscovery';

export interface NodeCloudStatusCardProps {
  providerName: string;
  serverId: string;
  data?: NodeProviderInfoDTO;
  loading?: boolean;
  fetching?: boolean;
  error?: string | null;
  syncingIp?: boolean;
  onRefresh: () => void;
  onSyncIp: (server: CloudServerDTO) => void;
}

const KNOWN_STATUS_KEYS = new Set([
  'running',
  'off',
  'stopped',
  'starting',
  'stopping',
  'rebuilding',
  'initializing',
  'migrating',
  'deleting',
  'unknown',
]);

export function NodeCloudStatusCard({
  providerName,
  serverId,
  data,
  loading = false,
  fetching = false,
  error = null,
  syncingIp = false,
  onRefresh,
  onSyncIp,
}: NodeCloudStatusCardProps) {
  const { t } = useI18n();
  const server = data?.server ?? null;
  const rawStatus = (server?.status ?? 'unknown').trim().toLowerCase();
  const statusKey = KNOWN_STATUS_KEYS.has(rawStatus) ? rawStatus : 'unknown';
  const statusLabel =
    statusKey === 'unknown' && server?.status
      ? server.status
      : t(`nodes.cloudStatus.statusLabels.${statusKey}` as 'nodes.cloudStatus.statusLabels.running');
  const hasDrift = Boolean(data?.ipv4_drift || data?.ipv6_drift);

  return (
    <section
      data-testid="node-cloud-status-card"
      className="waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <h3 className="type-heading text-fg">{t('nodes.cloudStatus.title')}</h3>
          {providerName ? (
            <Pill size="sm" className="border-line-control bg-input text-fg-secondary">
              {providerName}
            </Pill>
          ) : null}
          {server ? (
            <StatusBadge tone={getCloudVmStatusTone(server.status)} label={statusLabel} size="sm" />
          ) : null}
        </div>

        <Button
          type="button"
          variant="secondary"
          size="sm"
          leftIcon={<Refresh size={14} />}
          loading={fetching}
          onClick={onRefresh}
        >
          {t('nodes.cloudStatus.refresh')}
        </Button>
      </div>

      {loading && !data ? (
        <div
          role="status"
          className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4"
          aria-busy="true"
          aria-label={t('nodes.cloudStatus.loading')}
        >
          <Skeleton height="68px" />
          <Skeleton height="68px" />
          <Skeleton height="68px" />
          <Skeleton height="68px" />
        </div>
      ) : null}

      {error ? (
        <InlineAlertBanner
          severity="error"
          title={t('nodes.cloudStatus.errorPrefix')}
          message={error}
          action={{
            label: t('nodes.cloudStatus.refresh'),
            onClick: onRefresh,
            loading: fetching,
          }}
        />
      ) : null}

      {!loading && !error && server ? (
        <>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <InsetMiniTile
              label={t('nodes.cloudStatus.nameLabel')}
              value={server.name}
              secondary={`#${server.id || serverId}`}
            />
            <InsetMiniTile
              label={t('nodes.cloudStatus.locationLabel')}
              value={server.datacenter || server.location || server.server_type || '—'}
              secondary={
                server.datacenter || server.location
                  ? [server.location, server.server_type].filter(Boolean).join(' · ') || undefined
                  : undefined
              }
            />
            <InsetMiniTile
              label={t('nodes.cloudStatus.cloudIpv4Label')}
              value={server.public_ipv4 || '—'}
              tone={data?.ipv4_drift ? 'warn' : server.public_ipv4 ? 'ok' : 'default'}
              secondary={
                data?.ipv4_drift
                  ? t('nodes.cloudStatus.nodeIpCompare', { ip: data.node_public_ipv4 || '—' })
                  : undefined
              }
            />
            <InsetMiniTile
              label={t('nodes.cloudStatus.cloudIpv6Label')}
              value={server.public_ipv6 || '—'}
              tone={data?.ipv6_drift ? 'warn' : server.public_ipv6 ? 'ok' : 'default'}
              secondary={
                data?.ipv6_drift
                  ? t('nodes.cloudStatus.nodeIpCompare', { ip: data.node_public_ipv6 || '—' })
                  : undefined
              }
            />
          </div>

          {hasDrift ? (
            <InlineAlertBanner
              severity="warning"
              title={t('nodes.cloudStatus.driftTitle')}
              message={t('nodes.cloudStatus.driftMessage')}
              action={{
                label: t('nodes.cloudStatus.syncIpAction'),
                onClick: () => onSyncIp(server),
                loading: syncingIp,
              }}
            />
          ) : null}
        </>
      ) : null}
    </section>
  );
}
