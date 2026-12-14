import type { ReactNode } from 'react';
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
import {
  type LoadedProviderServersResult,
  providerHasDnsCapabilities,
  providerHasServerCapabilities,
} from '../hooks/useNodeProviderBindings';
import { DERIVED_VM_META_KEY_SET, type BoundServerInfo } from '../model/serverDiscovery';
import { NodeDnsProviderEditor } from './NodeDnsProviderEditor';
import { ProviderMetaFieldsEditor } from './ProviderMetaFieldsEditor';
import { ProviderServerPicker } from './ProviderServerPicker';

export interface NodeServerDiscoveryState {
  supported: boolean;
  hasRequested?: boolean;
  servers: CloudServerDTO[];
  boundServers?: ReadonlyMap<string, BoundServerInfo>;
  selectedServerFallback?: CloudServerDTO | null;
  isLoading: boolean;
  isFetching: boolean;
  error: string | null;
  fillingIps?: boolean;
  requestLoad?: () => void;
  loadServers?: () => Promise<LoadedProviderServersResult | null>;
  refresh: () => void;
  onSelectServer: (server: CloudServerDTO) => void;
  onClearServer?: () => void;
  onFillNodeIps?: (ips: { public_ipv4?: string; public_ipv6?: string }) => void;
}

export interface NodeDnsZonesState {
  supported: boolean;
  hasRequested?: boolean;
  zones: readonly ProviderZoneDTO[];
  isLoading: boolean;
  isFetching: boolean;
  error: string | null;
  requestLoad?: () => void;
  refresh: () => void;
}

export interface AddNodeProvidersSectionProps {
  idPrefix?: string;
  disabled?: boolean;
  embedded?: boolean;
  headerActions?: ReactNode;
  showIpMatchActions?: boolean;
  showManualOverride?: boolean;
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

function BoundProviderHeader({
  provider,
  descriptor,
  fallbackId,
}: {
  provider?: ProviderDTO;
  descriptor?: ProviderDescriptorDTO;
  fallbackId: string;
}) {
  const name = provider?.name ?? `#${fallbackId}`;
  const kindLabel = descriptor?.display_name ?? provider?.kind ?? '';
  return (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      <ProviderLogo
        kind={provider?.kind ?? descriptor?.kind ?? ''}
        category={provider?.category}
        source={descriptor?.source}
        size="xs"
        className="shrink-0"
      />
      <span translate="no" className="truncate text-[0.8125rem] font-medium text-fg">
        {name}
      </span>
      {kindLabel ? (
        <span translate="no" className="type-mono-sm truncate text-fg-muted">
          {kindLabel}
        </span>
      ) : null}
    </div>
  );
}

function UnbindProviderButton({
  testId,
  label,
  disabled,
  onClick,
}: {
  testId: string;
  label: string;
  disabled: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      disabled={disabled}
      data-testid={testId}
      aria-label={label}
      title={label}
      onClick={onClick}
      className="inline-flex items-center justify-center rounded-sm p-1 text-fg-secondary transition-colors hover:bg-crit-tint hover:text-crit focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring disabled:opacity-45"
    >
      <CloseIcon size={13} />
    </button>
  );
}

export function AddNodeProvidersSection({
  idPrefix = 'add-node',
  disabled = false,
  embedded = false,
  headerActions,
  showIpMatchActions = false,
  showManualOverride = false,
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
  const dnsProviderName = selectedDnsProvider?.name ?? `#${dnsProviderId}`;

  const vmHeaderLeft = (
    <BoundProviderHeader
      provider={selectedIpProvider}
      descriptor={selectedIpDescriptor}
      fallbackId={ipProviderId}
    />
  );

  const vmUnbindButton = (
    <UnbindProviderButton
      testId={`${idPrefix}-unbind-vm-provider`}
      label={t('nodes.addDrawer.unbindProvider', { name: vmProviderName })}
      disabled={disabled}
      onClick={() => onIpProviderChange('')}
    />
  );

  const dnsHeaderLeft = (
    <BoundProviderHeader
      provider={selectedDnsProvider}
      descriptor={selectedDnsDescriptor}
      fallbackId={dnsProviderId}
    />
  );

  const dnsUnbindButton = (
    <UnbindProviderButton
      testId={`${idPrefix}-unbind-dns-provider`}
      label={t('nodes.addDrawer.unbindProvider', { name: dnsProviderName })}
      disabled={disabled}
      onClick={() => onDnsProviderChange('')}
    />
  );

  const bindDisabledHint = !hasAnyConfigured
    ? t('nodes.addDrawer.bindProviderEmpty')
    : t('nodes.addDrawer.bindProviderAllBoundHint');

  return (
    <section
      aria-label={t('nodes.addDrawer.providersHeading')}
      className={
        embedded
          ? 'flex flex-col gap-3'
          : 'flex flex-col gap-3 rounded-lg border border-line-rim bg-surface/60 p-4'
      }
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex min-w-0 items-start gap-2.5">
          {!embedded ? <NavProviders size={16} className="mt-0.5 shrink-0 text-accent-signal" /> : null}
          <div className="flex min-w-0 flex-col gap-0.5">
            <span className={embedded ? 'type-heading text-fg' : 'text-[0.875rem] font-medium text-fg'}>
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

        <div className="flex flex-wrap items-center gap-2">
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
          {headerActions}
        </div>
      </div>

      {hasAnyBound ? (
        <div className="divide-y divide-line-hairline rounded-md border border-line-hairline bg-canvas/45">
          {ipProviderId ? (
            <div data-testid={`${idPrefix}-bound-vm-provider`}>
              {serverDiscovery.supported ? (
                <ProviderServerPicker
                  key={`add-ip-picker-${ipProviderId}`}
                  idPrefix={idPrefix}
                  variant="embedded"
                  showIpMatchActions={showIpMatchActions}
                  headerLeft={vmHeaderLeft}
                  headerTrailingAction={vmUnbindButton}
                  servers={serverDiscovery.servers}
                  boundServers={serverDiscovery.boundServers}
                  selectedServerId={ipProviderMeta.server_id ?? ''}
                  selectedServerFallback={serverDiscovery.selectedServerFallback}
                  hasRequested={serverDiscovery.hasRequested}
                  nodePublicIpv4={nodePublicIpv4}
                  nodePublicIpv6={nodePublicIpv6}
                  loading={serverDiscovery.isLoading}
                  refreshing={serverDiscovery.isFetching}
                  error={serverDiscovery.error}
                  fillingIps={serverDiscovery.fillingIps}
                  onRequestLoad={serverDiscovery.requestLoad}
                  onLoadServers={serverDiscovery.loadServers}
                  onRefresh={serverDiscovery.refresh}
                  onSelectServer={serverDiscovery.onSelectServer}
                  onClearServer={serverDiscovery.onClearServer}
                  onFillNodeIps={serverDiscovery.onFillNodeIps}
                  inlineOption={
                    selectedIpDescriptor?.node_fields?.some((f) => !DERIVED_VM_META_KEY_SET.has(f.key)) ? (
                      <ProviderMetaFieldsEditor
                        key={`${idPrefix}-ip-primary-${ipProviderId}`}
                        idPrefix={`${idPrefix}-ip-meta`}
                        label={t('nodes.addDrawer.ipProviderMeta')}
                        provider={selectedIpProvider}
                        descriptor={selectedIpDescriptor}
                        entries={ipProviderMeta}
                        hideDerivedServerFields
                        embedded
                        section="primary"
                        onChange={onIpMetaChange}
                      />
                    ) : undefined
                  }
                >
                  {showManualOverride ? (
                    <ProviderMetaFieldsEditor
                      key={`${idPrefix}-ip-override-${ipProviderId}`}
                      idPrefix={`${idPrefix}-ip-meta`}
                      label={t('nodes.addDrawer.ipProviderMeta')}
                      provider={selectedIpProvider}
                      descriptor={selectedIpDescriptor}
                      entries={ipProviderMeta}
                      hideDerivedServerFields
                      embedded
                      section="override"
                      onChange={onIpMetaChange}
                    />
                  ) : null}
                </ProviderServerPicker>
              ) : (
                <div className="flex flex-col gap-3 p-3.5">
                  <div className="flex items-center justify-between gap-2">
                    {vmHeaderLeft}
                    {vmUnbindButton}
                  </div>
                  <ProviderMetaFieldsEditor
                    key={`ip-${ipProviderId}`}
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
                  key={`dns-${dnsProviderId}`}
                  idPrefix={`${idPrefix}-dns`}
                  variant="embedded"
                  headerLeft={dnsHeaderLeft}
                  headerTrailingAction={dnsUnbindButton}
                  provider={selectedDnsProvider}
                  descriptor={selectedDnsDescriptor}
                  zones={dnsZones.zones}
                  hasRequestedZones={dnsZones.hasRequested}
                  loadingZones={dnsZones.isLoading}
                  refreshingZones={dnsZones.isFetching}
                  zonesError={dnsZones.error}
                  entries={dnsProviderMeta}
                  publicDomain={nodePublicDomain}
                  nodeNameHint={nodeNameHint}
                  onOpenZones={dnsZones.requestLoad}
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
                    key={`dns-${dnsProviderId}`}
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
