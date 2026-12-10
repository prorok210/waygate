import type { CloudServerDTO, ProviderDTO, ProviderDescriptorDTO, ProviderZoneDTO } from '@/api/types';
import {
  Button,
  CloseIcon,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
  NavProviders,
  Plus,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { ProviderLogo } from '@/modules/providers';
import { providerHasDnsCapabilities, providerHasServerCapabilities } from '../hooks/useNodeProviderBindings';
import type { BoundServerInfo } from '../model/serverDiscovery';
import { NodeDnsProviderEditor } from './NodeDnsProviderEditor';
import { ProviderMetaFieldsEditor } from './ProviderMetaFieldsEditor';
import { ProviderServerPicker } from './ProviderServerPicker';

export interface NodeServerDiscoveryState {
  supported: boolean;
  servers: CloudServerDTO[];
  boundServers?: ReadonlyMap<string, BoundServerInfo>;
  isLoading: boolean;
  isFetching: boolean;
  error: string | null;
  fillingIps?: boolean;
  refresh: () => void;
  onSelectServer: (server: CloudServerDTO) => void;
  onClearServer?: () => void;
  onFillNodeIps?: (ips: { public_ipv4?: string; public_ipv6?: string }) => void;
}

export interface NodeDnsZonesState {
  supported: boolean;
  zones: readonly ProviderZoneDTO[];
  isLoading: boolean;
  isFetching: boolean;
  error: string | null;
  refresh: () => void;
}

export interface AddNodeProvidersSectionProps {
  idPrefix?: string;
  disabled?: boolean;
  allProviders: ProviderDTO[];
  descriptorByKind: ReadonlyMap<string, ProviderDescriptorDTO>;
  ipProviderId: string;
  dnsProviderId: string;
  ipProviderMeta: Record<string, string>;
  dnsProviderMeta: Record<string, string>;
  selectedIpProvider?: ProviderDTO;
  selectedDnsProvider?: ProviderDTO;
  selectedIpDescriptor?: ProviderDescriptorDTO;
  selectedDnsDescriptor?: ProviderDescriptorDTO;
  nodeNameHint?: string;
  nodePublicDomain?: string;
  nodePublicIpv4?: string;
  nodePublicIpv6?: string;
  serverDiscovery: NodeServerDiscoveryState;
  dnsZones: NodeDnsZonesState;
  onIpProviderChange: (id: string) => void;
  onDnsProviderChange: (id: string) => void;
  onIpMetaChange: (meta: Record<string, string>) => void;
  onDnsMetaChange: (meta: Record<string, string>, opts?: { fqdn?: string }) => void;
}

export function AddNodeProvidersSection({
  idPrefix = 'add-node',
  disabled = false,
  allProviders,
  descriptorByKind,
  ipProviderId,
  dnsProviderId,
  ipProviderMeta,
  dnsProviderMeta,
  selectedIpProvider,
  selectedDnsProvider,
  selectedIpDescriptor,
  selectedDnsDescriptor,
  nodeNameHint,
  nodePublicDomain,
  nodePublicIpv4,
  nodePublicIpv6,
  serverDiscovery,
  dnsZones,
  onIpProviderChange,
  onDnsProviderChange,
  onIpMetaChange,
  onDnsMetaChange,
}: AddNodeProvidersSectionProps) {
  const { t } = useI18n();

  const availableProviders = allProviders.filter((p) => {
    const idStr = String(p.id);
    if (idStr === ipProviderId || idStr === dnsProviderId) return false;
    const desc = descriptorByKind.get(p.kind);
    const canFillServerSlot = !ipProviderId && providerHasServerCapabilities(p, desc);
    const canFillDnsSlot = !dnsProviderId && providerHasDnsCapabilities(p, desc);
    return canFillServerSlot || canFillDnsSlot;
  });

  const canBindMore = !disabled && availableProviders.length > 0;
  const hasAnyConfigured = allProviders.length > 0;
  const hasAnyBound = Boolean(ipProviderId || dnsProviderId);

  const handleBindProvider = (provider: ProviderDTO) => {
    const desc = descriptorByKind.get(provider.kind);
    const idStr = String(provider.id);
    if (!ipProviderId && providerHasServerCapabilities(provider, desc)) {
      onIpProviderChange(idStr);
    }
    if (!dnsProviderId && providerHasDnsCapabilities(provider, desc)) {
      onDnsProviderChange(idStr);
    }
  };

  const vmProviderName = selectedIpProvider?.name ?? `#${ipProviderId}`;
  const vmProviderKind = selectedIpDescriptor?.display_name ?? selectedIpProvider?.kind ?? '';
  const dnsProviderName = selectedDnsProvider?.name ?? `#${dnsProviderId}`;
  const dnsProviderKind = selectedDnsDescriptor?.display_name ?? selectedDnsProvider?.kind ?? '';

  const vmHeaderLeft = (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      <ProviderLogo
        kind={selectedIpProvider?.kind ?? selectedIpDescriptor?.kind ?? ''}
        category={selectedIpProvider?.category}
        source={selectedIpDescriptor?.source}
        size="xs"
        className="shrink-0"
      />
      <span translate="no" className="truncate text-[0.8125rem] font-medium text-fg">
        {vmProviderName}
      </span>
      {vmProviderKind ? (
        <span translate="no" className="type-mono-sm truncate text-fg-muted">
          {vmProviderKind}
        </span>
      ) : null}
    </div>
  );

  const sameBoundProvider = Boolean(ipProviderId && dnsProviderId && ipProviderId === dnsProviderId);

  const vmUnbindButton = (
    <button
      type="button"
      disabled={disabled}
      data-testid={`${idPrefix}-unbind-vm-provider`}
      aria-label={t('nodes.addDrawer.unbindProvider', { name: vmProviderName })}
      title={t('nodes.addDrawer.unbindProvider', { name: vmProviderName })}
      onClick={() => {
        onIpProviderChange('');
        if (sameBoundProvider) {
          onDnsProviderChange('');
        }
      }}
      className="inline-flex items-center justify-center rounded-sm p-1 text-fg-secondary transition-colors hover:bg-crit-tint hover:text-crit focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring disabled:opacity-45"
    >
      <CloseIcon size={13} />
    </button>
  );

  const dnsHeaderLeft = (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      <ProviderLogo
        kind={selectedDnsProvider?.kind ?? selectedDnsDescriptor?.kind ?? ''}
        category={selectedDnsProvider?.category}
        source={selectedDnsDescriptor?.source}
        size="xs"
        className="shrink-0"
      />
      <span translate="no" className="truncate text-[0.8125rem] font-medium text-fg">
        {dnsProviderName}
      </span>
      {dnsProviderKind ? (
        <span translate="no" className="type-mono-sm truncate text-fg-muted">
          {dnsProviderKind}
        </span>
      ) : null}
    </div>
  );

  const dnsUnbindButton = (
    <button
      type="button"
      disabled={disabled}
      data-testid={`${idPrefix}-unbind-dns-provider`}
      aria-label={t('nodes.addDrawer.unbindProvider', { name: dnsProviderName })}
      title={t('nodes.addDrawer.unbindProvider', { name: dnsProviderName })}
      onClick={() => onDnsProviderChange('')}
      className="inline-flex items-center justify-center rounded-sm p-1 text-fg-secondary transition-colors hover:bg-crit-tint hover:text-crit focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring disabled:opacity-45"
    >
      <CloseIcon size={13} />
    </button>
  );

  const bindDisabledHint = !hasAnyConfigured
    ? t('nodes.addDrawer.bindProviderEmpty')
    : t('nodes.addDrawer.bindProviderAllBoundHint');

  return (
    <section
      aria-label={t('nodes.addDrawer.providersHeading')}
      className="flex flex-col gap-3 rounded-lg border border-line-rim bg-surface/60 p-4"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex min-w-0 items-start gap-2.5">
          <NavProviders size={16} className="mt-0.5 shrink-0 text-accent-signal" />
          <div className="flex min-w-0 flex-col gap-0.5">
            <span className="text-[0.875rem] font-medium text-fg">
              {t('nodes.addDrawer.providersHeading')}
            </span>
            {!hasAnyBound ? (
              <span className="type-meta text-fg-secondary">
                {hasAnyConfigured
                  ? t('nodes.addDrawer.providersSubtitle')
                  : t('nodes.addDrawer.bindProviderEmpty')}
              </span>
            ) : null}
          </div>
        </div>

        {canBindMore ? (
          <DropdownMenuRoot>
            <DropdownMenuTrigger asChild>
              <Button
                type="button"
                variant="secondary"
                size="sm"
                data-testid={`${idPrefix}-bind-provider-btn`}
                leftIcon={<Plus size={13} />}
              >
                {t('nodes.addDrawer.bindProviderButton')}
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="min-w-[256px]">
              {availableProviders.map((p) => {
                const desc = descriptorByKind.get(p.kind);
                return (
                  <DropdownMenuItem
                    key={p.id}
                    value={String(p.id)}
                    data-provider-id={String(p.id)}
                    icon={
                      <ProviderLogo kind={p.kind} category={p.category} source={desc?.source} size="xs" />
                    }
                    onSelect={() => handleBindProvider(p)}
                  >
                    <span className="flex items-center justify-between gap-3">
                      <span translate="no" className="truncate font-medium text-fg">
                        {p.name}
                      </span>
                      <span translate="no" className="type-mono-sm shrink-0 text-fg-muted">
                        {desc?.display_name ?? p.kind}
                      </span>
                    </span>
                  </DropdownMenuItem>
                );
              })}
            </DropdownMenuContent>
          </DropdownMenuRoot>
        ) : (
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled
            title={bindDisabledHint}
            data-testid={`${idPrefix}-bind-provider-btn`}
            leftIcon={<Plus size={13} />}
          >
            {t('nodes.addDrawer.bindProviderButton')}
          </Button>
        )}
      </div>

      {hasAnyBound ? (
        <div className="divide-y divide-line-hairline rounded-md border border-line-hairline bg-canvas/45">
          {ipProviderId ? (
            <div data-testid={`${idPrefix}-bound-vm-provider`}>
              {serverDiscovery.supported ? (
                <ProviderServerPicker
                  idPrefix={idPrefix}
                  variant="embedded"
                  showIpMatchActions={false}
                  headerLeft={vmHeaderLeft}
                  headerTrailingAction={vmUnbindButton}
                  servers={serverDiscovery.servers}
                  boundServers={serverDiscovery.boundServers}
                  selectedServerId={ipProviderMeta.server_id ?? ''}
                  nodePublicIpv4={nodePublicIpv4}
                  nodePublicIpv6={nodePublicIpv6}
                  loading={serverDiscovery.isLoading}
                  refreshing={serverDiscovery.isFetching}
                  error={serverDiscovery.error}
                  fillingIps={serverDiscovery.fillingIps}
                  onRefresh={serverDiscovery.refresh}
                  onSelectServer={serverDiscovery.onSelectServer}
                  onClearServer={serverDiscovery.onClearServer}
                  onFillNodeIps={serverDiscovery.onFillNodeIps}
                />
              ) : (
                <div className="flex flex-col gap-3 p-3.5">
                  <div className="flex items-center justify-between gap-2">
                    {vmHeaderLeft}
                    {vmUnbindButton}
                  </div>
                  <ProviderMetaFieldsEditor
                    key={`ip-${selectedIpProvider?.kind ?? ipProviderId}`}
                    idPrefix={`${idPrefix}-ip-meta`}
                    label={t('nodes.addDrawer.ipProviderMeta')}
                    provider={selectedIpProvider}
                    descriptor={selectedIpDescriptor}
                    entries={ipProviderMeta}
                    embedded
                    onChange={onIpMetaChange}
                  />
                </div>
              )}
            </div>
          ) : null}

          {dnsProviderId ? (
            <div data-testid={`${idPrefix}-bound-dns-provider`}>
              {dnsZones.supported ? (
                <NodeDnsProviderEditor
                  key={`dns-${selectedDnsProvider?.kind ?? dnsProviderId}`}
                  idPrefix={`${idPrefix}-dns`}
                  variant="embedded"
                  headerLeft={dnsHeaderLeft}
                  headerTrailingAction={dnsUnbindButton}
                  provider={selectedDnsProvider}
                  descriptor={selectedDnsDescriptor}
                  zones={dnsZones.zones}
                  loadingZones={dnsZones.isLoading}
                  refreshingZones={dnsZones.isFetching}
                  zonesError={dnsZones.error}
                  entries={dnsProviderMeta}
                  publicDomain={nodePublicDomain}
                  nodeNameHint={nodeNameHint}
                  onRefreshZones={dnsZones.refresh}
                  onChange={onDnsMetaChange}
                />
              ) : (
                <div className="flex flex-col gap-3 p-3.5">
                  <div className="flex items-center justify-between gap-2">
                    {dnsHeaderLeft}
                    {dnsUnbindButton}
                  </div>
                  <ProviderMetaFieldsEditor
                    key={`dns-${selectedDnsProvider?.kind ?? dnsProviderId}`}
                    idPrefix={`${idPrefix}-dns-meta`}
                    label={t('nodes.addDrawer.dnsProviderMeta')}
                    provider={selectedDnsProvider}
                    descriptor={selectedDnsDescriptor}
                    entries={dnsProviderMeta}
                    embedded
                    onChange={(next) => onDnsMetaChange(next)}
                  />
                </div>
              )}
            </div>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
