import type {
  NodeBoundProviderDTO,
  NodeDNSSyncResponse,
  NodeDTO,
  ProviderCapabilitiesDTO,
  ProviderDTO,
  ProviderDescriptorDTO,
} from '@/api/types';
import { Button, EditIcon, Plus, Refresh } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ProviderCapabilityBadges, ProviderLogo } from '@/modules/providers';
import type { UseNodeCloudProviderInfoResult } from '../hooks/useNodeCloudProviderInfo';
import type { NodeDnsSyncPreview } from '../model/dnsSync';
import { DERIVED_VM_META_KEY_SET } from '../model/serverDiscovery';
import {
  AddNodeProvidersSection,
  type NodeDnsZonesState,
  type NodeServerDiscoveryState,
} from './AddNodeProvidersSection';
import { NodeDnsSyncDialog } from './NodeDnsSyncDialog';
import { NodeDnsSyncResultBanner } from './NodeDnsSyncResultBanner';
import { InlineCloudVmStrip, ProviderMetaStrip } from './NodeProviderSummaryStrips';

export interface NodeProvidersDnsSyncState {
  preview: NodeDnsSyncPreview;
  disabledReason?: string;
  dialogOpen: boolean;
  isPending: boolean;
  lastResult: NodeDNSSyncResponse | null;
  lastError: string | null;
  syncOnSave: boolean;
  onSyncOnSaveChange: (checked: boolean) => void;
  onOpenDialog: () => void;
  onDialogOpenChange: (open: boolean) => void;
  onConfirmSync: () => void;
  onDismissResult: () => void;
}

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
  dnsSync?: NodeProvidersDnsSyncState;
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
  dnsSync,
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
          syncDnsOnSave={dnsSync?.syncOnSave}
          onSyncDnsOnSaveChange={dnsSync?.onSyncOnSaveChange}
          syncDnsDisabledReason={dnsSync?.disabledReason}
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

                  <div className="flex flex-wrap items-center gap-2">
                    <ProviderCapabilityBadges capabilities={capabilities} />
                    {dnsSync && capabilities.can_manage_dns ? (
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        leftIcon={<Refresh size={13} />}
                        loading={dnsSync.isPending}
                        disabled={Boolean(dnsSync.disabledReason)}
                        title={dnsSync.disabledReason}
                        data-testid="node-sync-dns-btn"
                        onClick={dnsSync.onOpenDialog}
                      >
                        {t('nodes.dnsSync.buttonLabel')}
                      </Button>
                    ) : null}
                  </div>
                </div>

                {isCloudVmRow && cloudInfo ? <InlineCloudVmStrip cloudInfo={cloudInfo} /> : null}

                <ProviderMetaStrip
                  providerId={provider.id}
                  pairs={visibleMetaPairs}
                  descriptor={descriptor}
                  dnsZones={dnsZones.zones}
                  showEmpty={!hasCloudStrip}
                />

                {dnsSync && capabilities.can_manage_dns && (dnsSync.lastResult || dnsSync.lastError) ? (
                  <NodeDnsSyncResultBanner
                    result={dnsSync.lastResult}
                    error={dnsSync.lastError}
                    retrying={dnsSync.isPending}
                    onRetry={dnsSync.onConfirmSync}
                    onDismiss={dnsSync.onDismissResult}
                  />
                ) : null}
              </div>
            );
          })}
        </div>
      )}

      {dnsSync && boundDnsProvider && boundDnsProvider.capabilities.can_manage_dns ? (
        <NodeDnsSyncDialog
          open={dnsSync.dialogOpen}
          onOpenChange={dnsSync.onDialogOpenChange}
          providerName={boundDnsProvider.name}
          providerKind={boundDnsProvider.kind}
          preview={dnsSync.preview}
          loading={dnsSync.isPending}
          onConfirm={dnsSync.onConfirmSync}
        />
      ) : null}
    </section>
  );
}
