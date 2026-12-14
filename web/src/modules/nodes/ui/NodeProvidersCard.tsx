import type {
  NodeBoundProviderDTO,
  NodeDTO,
  ProviderCapabilitiesDTO,
  ProviderDTO,
  ProviderDescriptorDTO,
  ProviderZoneDTO,
} from '@/api/types';
import { Button, EditIcon, InlineAlertBanner, Plus, Refresh, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ProviderCapabilityBadges, ProviderLogo } from '@/modules/providers';
import type { UseNodeCloudProviderInfoResult } from '../hooks/useNodeCloudProviderInfo';
import { resolveProviderMetaDisplayItems } from '../model/providerMetaDisplay';
import {
  DERIVED_VM_META_KEY_SET,
  formatCloudVmStatusLabel,
  getCloudVmStatusTone,
} from '../model/serverDiscovery';
import {
  AddNodeProvidersSection,
  type NodeDnsZonesState,
  type NodeServerDiscoveryState,
} from './AddNodeProvidersSection';

export interface NodeProvidersCardProps {
  node: NodeDTO;
  boundIpProvider: NodeBoundProviderDTO | null;
  boundDnsProvider: NodeBoundProviderDTO | null;
  cloudInfo?: UseNodeCloudProviderInfoResult;
  editing: boolean;
  saving: boolean;
  allProviders: ProviderDTO[];
  descriptorByKind: ReadonlyMap<string, ProviderDescriptorDTO>;
  ipProviderId: string;
  dnsProviderId: string;
  ipMeta: Record<string, string>;
  dnsMeta: Record<string, string>;
  selectedIpProvider?: ProviderDTO;
  selectedDnsProvider?: ProviderDTO;
  selectedIpDescriptor?: ProviderDescriptorDTO;
  selectedDnsDescriptor?: ProviderDescriptorDTO;
  serverDiscovery: NodeServerDiscoveryState;
  dnsZones: NodeDnsZonesState;
  onStartEdit: () => void;
  onCancelEdit: () => void;
  onSave: () => void;
  onIpProviderChange: (id: string) => void;
  onDnsProviderChange: (id: string) => void;
  onIpMetaChange: (meta: Record<string, string>) => void;
  onDnsMetaChange: (meta: Record<string, string>) => void;
}

interface UnifiedBoundProvider {
  provider: NodeBoundProviderDTO;
  descriptor?: ProviderDescriptorDTO;
  capabilities: ProviderCapabilitiesDTO;
  metaPairs: Array<{ key: string; value: string }>;
  isCloudVmRow: boolean;
}

function mergeCapabilities(
  primary: ProviderCapabilitiesDTO,
  secondary?: ProviderCapabilitiesDTO,
): ProviderCapabilitiesDTO {
  if (!secondary) return primary;
  return {
    can_allocate_ip: Boolean(primary.can_allocate_ip || secondary.can_allocate_ip),
    can_rotate_ip: Boolean(primary.can_rotate_ip || secondary.can_rotate_ip),
    can_reboot_server: Boolean(primary.can_reboot_server || secondary.can_reboot_server),
    can_discover_servers: Boolean(primary.can_discover_servers || secondary.can_discover_servers),
    can_manage_dns: Boolean(primary.can_manage_dns || secondary.can_manage_dns),
    can_manage_txt: Boolean(primary.can_manage_txt || secondary.can_manage_txt),
    requires_manual_ip: Boolean(primary.requires_manual_ip && secondary.requires_manual_ip),
  };
}

function collectMetaPairs(meta?: Record<string, string>): Array<{ key: string; value: string }> {
  if (!meta) return [];
  return Object.entries(meta)
    .filter(([k, v]) => k.trim().length > 0 && v.trim().length > 0)
    .map(([key, value]) => ({ key, value }));
}

function InlineCloudVmStrip({ cloudInfo }: { cloudInfo: UseNodeCloudProviderInfoResult }) {
  const { t } = useI18n();
  const server = cloudInfo.data?.server ?? null;
  const hasDrift = Boolean(cloudInfo.data?.ipv4_drift || cloudInfo.data?.ipv6_drift);

  if (cloudInfo.isLoading && !cloudInfo.data) {
    return <Skeleton className="h-9 w-full" />;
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
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line-hairline bg-input/60 px-3 py-2">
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

function ProviderMetaStrip({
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

export function NodeProvidersCard({
  node,
  boundIpProvider,
  boundDnsProvider,
  cloudInfo,
  editing,
  saving,
  allProviders,
  descriptorByKind,
  ipProviderId,
  dnsProviderId,
  ipMeta,
  dnsMeta,
  selectedIpProvider,
  selectedDnsProvider,
  selectedIpDescriptor,
  selectedDnsDescriptor,
  serverDiscovery,
  dnsZones,
  onStartEdit,
  onCancelEdit,
  onSave,
  onIpProviderChange,
  onDnsProviderChange,
  onIpMetaChange,
  onDnsMetaChange,
}: NodeProvidersCardProps) {
  const { t } = useI18n();

  const unifiedProviders: UnifiedBoundProvider[] = [];
  if (boundIpProvider) {
    const sameAsDns = Boolean(boundDnsProvider && boundDnsProvider.id === boundIpProvider.id);
    const metaPairs = collectMetaPairs(node.ip_provider_meta);
    if (sameAsDns) {
      for (const pair of collectMetaPairs(node.dns_provider_meta)) {
        if (!metaPairs.some((existing) => existing.key === pair.key)) {
          metaPairs.push(pair);
        }
      }
    }
    unifiedProviders.push({
      provider: boundIpProvider,
      descriptor: descriptorByKind.get(boundIpProvider.kind),
      capabilities: mergeCapabilities(
        boundIpProvider.capabilities,
        sameAsDns ? boundDnsProvider?.capabilities : undefined,
      ),
      metaPairs,
      isCloudVmRow: Boolean(cloudInfo?.enabled),
    });
  }
  if (boundDnsProvider && boundDnsProvider.id !== boundIpProvider?.id) {
    unifiedProviders.push({
      provider: boundDnsProvider,
      descriptor: descriptorByKind.get(boundDnsProvider.kind),
      capabilities: boundDnsProvider.capabilities,
      metaPairs: collectMetaPairs(node.dns_provider_meta),
      isCloudVmRow: false,
    });
  }

  if (editing) {
    return (
      <form
        data-testid="node-providers-card"
        className="waygate-card flex flex-col gap-4 rounded-lg border border-line-rim bg-surface p-5"
        onSubmit={(e) => {
          e.preventDefault();
          onSave();
        }}
      >
        <AddNodeProvidersSection
          idPrefix="node-detail-providers"
          embedded
          showIpMatchActions
          showManualOverride
          disabled={saving}
          headerActions={
            <>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={saving}
                data-testid="node-providers-cancel-btn"
                onClick={onCancelEdit}
              >
                {t('nodes.dialogs.cancel')}
              </Button>
              <Button
                type="submit"
                variant="primary"
                size="sm"
                loading={saving}
                data-testid="node-providers-save-btn"
              >
                {t('nodes.ipTab.saveBindings')}
              </Button>
            </>
          }
          allProviders={allProviders}
          descriptorByKind={descriptorByKind}
          ipProviderId={ipProviderId}
          dnsProviderId={dnsProviderId}
          ipProviderMeta={ipMeta}
          dnsProviderMeta={dnsMeta}
          selectedIpProvider={selectedIpProvider}
          selectedDnsProvider={selectedDnsProvider}
          selectedIpDescriptor={selectedIpDescriptor}
          selectedDnsDescriptor={selectedDnsDescriptor}
          nodeNameHint={node.name}
          nodePublicDomain={node.public_domain}
          nodePublicIpv4={node.public_ipv4}
          nodePublicIpv6={node.public_ipv6}
          serverDiscovery={serverDiscovery}
          dnsZones={dnsZones}
          onIpProviderChange={onIpProviderChange}
          onDnsProviderChange={onDnsProviderChange}
          onIpMetaChange={onIpMetaChange}
          onDnsMetaChange={(next) => onDnsMetaChange(next)}
        />
      </form>
    );
  }

  return (
    <section
      data-testid="node-providers-card"
      aria-label={t('nodes.tabs.ipProviders')}
      className="waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h3 className="type-heading text-fg">{t('nodes.tabs.ipProviders')}</h3>

        <Button
          type="button"
          variant={unifiedProviders.length === 0 ? 'primary' : 'secondary'}
          size="sm"
          leftIcon={unifiedProviders.length === 0 ? <Plus size={14} /> : <EditIcon size={14} />}
          data-testid="node-providers-edit-btn"
          onClick={onStartEdit}
        >
          {unifiedProviders.length === 0 ? t('nodes.addDrawer.bindProviderButton') : t('common.edit')}
        </Button>
      </div>

      {unifiedProviders.length === 0 ? (
        <p className="type-meta text-fg-muted">{t('nodes.ipTab.noProvidersBound')}</p>
      ) : (
        <div className="divide-y divide-line-divider rounded-md border border-line-hairline bg-canvas/35">
          {unifiedProviders.map(({ provider, descriptor, capabilities, metaPairs, isCloudVmRow }) => {
            const hasCloudStrip = Boolean(
              isCloudVmRow &&
              cloudInfo &&
              (cloudInfo.isLoading || Boolean(cloudInfo.error) || Boolean(cloudInfo.data?.server)),
            );
            const visibleMetaPairs = hasCloudStrip
              ? metaPairs.filter((pair) => !DERIVED_VM_META_KEY_SET.has(pair.key))
              : metaPairs;
            return (
              <div
                key={provider.id}
                data-testid={`bound-provider-summary-${provider.id}`}
                className="flex flex-col gap-2.5 px-4 py-3.5"
              >
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1">
                    <ProviderLogo
                      kind={provider.kind}
                      category={provider.category}
                      source={descriptor?.source}
                      size="sm"
                      className="shrink-0"
                    />
                    <span translate="no" className="type-table wrap-anywhere font-semibold text-fg">
                      {provider.name}
                    </span>
                    <span translate="no" className="type-mono-sm wrap-anywhere text-fg-muted">
                      {descriptor?.display_name ?? provider.kind}
                    </span>
                  </div>

                  <ProviderCapabilityBadges capabilities={capabilities} />
                </div>

                {isCloudVmRow && cloudInfo ? <InlineCloudVmStrip cloudInfo={cloudInfo} /> : null}

                <ProviderMetaStrip
                  providerId={provider.id}
                  pairs={visibleMetaPairs}
                  descriptor={descriptor}
                  dnsZones={dnsZones.zones}
                  showEmpty={!hasCloudStrip}
                />
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}
