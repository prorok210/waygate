import type { ProviderDescriptorDTO, ProviderZoneDTO } from '@/api/types';
import { Button, InlineAlertBanner, Refresh, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { UseNodeCloudProviderInfoResult } from '../hooks/useNodeCloudProviderInfo';
import { resolveProviderMetaDisplayItems } from '../model/providerMetaDisplay';
import { formatCloudVmStatusLabel, getCloudVmStatusTone } from '../model/serverDiscovery';

export function InlineCloudVmStrip({ cloudInfo }: { cloudInfo: UseNodeCloudProviderInfoResult }) {
  const { t } = useI18n();
  const server = cloudInfo.data?.server ?? null;
  const hasDrift = Boolean(cloudInfo.data?.ipv4_drift || cloudInfo.data?.ipv6_drift);

  if (cloudInfo.isLoading && !cloudInfo.data) {
    return <Skeleton className="h-[50px] w-full rounded-md" />;
  }

  if (cloudInfo.error) {
    return (
      <InlineAlertBanner
        severity="error"
        title={t('nodes.cloudStatus.errorPrefix')}
        message={cloudInfo.error}
        action={{
          label: t('nodes.cloudStatus.refresh'),
          onClick: cloudInfo.refresh,
          loading: cloudInfo.isFetching,
        }}
      />
    );
  }

  if (!server) return null;

  const statusLabel = formatCloudVmStatusLabel(server.status, t);
  const locationParts = [server.datacenter || server.location, server.server_type].filter(Boolean);

  return (
    <div data-testid="node-cloud-status-card" className="flex flex-col gap-2">
      <div className="flex min-h-[50px] flex-wrap items-center justify-between gap-2 rounded-md border border-line-hairline bg-input/60 px-3 py-2">
        <div className="flex flex-wrap items-center gap-2 text-[0.8125rem]">
          <StatusBadge tone={getCloudVmStatusTone(server.status)} label={statusLabel} size="sm" />
          <span translate="no" className="font-medium text-fg">
            {server.name}
          </span>
          <span translate="no" className="type-mono-sm text-fg-muted">
            #{server.id || cloudInfo.serverId}
          </span>
          {locationParts.length > 0 ? (
            <>
              <span aria-hidden="true" className="text-fg-muted">
                ·
              </span>
              <span translate="no" className="type-mono-sm text-fg-secondary">
                {locationParts.join(' · ')}
              </span>
            </>
          ) : null}
        </div>

        <Button
          type="button"
          variant="ghost"
          size="sm"
          leftIcon={<Refresh size={13} />}
          loading={cloudInfo.isFetching}
          onClick={cloudInfo.refresh}
        >
          {t('nodes.cloudStatus.refresh')}
        </Button>
      </div>

      {hasDrift ? (
        <InlineAlertBanner
          severity="warning"
          title={t('nodes.cloudStatus.driftTitle')}
          message={t('nodes.cloudStatus.driftMessage')}
          action={{
            label: t('nodes.cloudStatus.syncIpAction'),
            onClick: () => cloudInfo.syncIpFromProvider(server),
            loading: cloudInfo.isSyncingIp,
          }}
        />
      ) : null}
    </div>
  );
}

export function ProviderMetaStrip({
  providerId,
  pairs,
  descriptor,
  dnsZones,
  showEmpty,
}: {
  providerId: number;
  pairs: ReadonlyArray<{ key: string; value: string }>;
  descriptor?: ProviderDescriptorDTO;
  dnsZones: readonly ProviderZoneDTO[];
  showEmpty: boolean;
}) {
  const { t, lang } = useI18n();
  const items = resolveProviderMetaDisplayItems({
    pairs,
    descriptor,
    dnsZones,
    t,
    lang,
  });

  if (items.length === 0) {
    if (!showEmpty) return null;
    return (
      <div
        data-testid={`bound-provider-meta-${providerId}`}
        className="flex items-center rounded-md border border-line-hairline bg-input/60 px-3 py-2"
      >
        <span className="type-meta text-fg-muted">{t('nodes.ipTab.noProviderMeta')}</span>
      </div>
    );
  }

  return (
    <div
      data-testid={`bound-provider-meta-${providerId}`}
      className="rounded-md border border-line-hairline bg-input/60 px-3 py-2"
    >
      <dl className="m-0 flex flex-wrap items-baseline gap-x-5 gap-y-1.5 text-[0.8125rem]">
        {items.map((item) => (
          <div
            key={item.key}
            className="flex max-w-full min-w-0 flex-wrap items-baseline gap-x-1.5 gap-y-0.5"
          >
            <dt className="type-meta shrink-0 text-fg-muted">{item.label}:</dt>
            <dd className="m-0 flex min-w-0 flex-wrap items-baseline gap-x-1.5 gap-y-0.5">
              <span translate="no" className="type-mono-sm wrap-anywhere font-medium text-fg">
                {item.primaryValue}
              </span>
              {item.secondaryValue ? (
                <span translate="no" className="type-mono-sm wrap-anywhere text-fg-muted">
                  ({item.secondaryValue})
                </span>
              ) : null}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
