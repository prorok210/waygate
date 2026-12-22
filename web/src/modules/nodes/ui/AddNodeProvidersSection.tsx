import type { ReactNode } from 'react';
import type { Schemas } from '@/api/types';
import {
  Button,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
  NavProviders,
  Plus,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { ProviderLogo } from '@/modules/providers';
import { providerHasDnsCapabilities } from '../hooks/useNodeProviderBindings';
import { BoundProviderHeader, UnbindProviderButton } from './NodeBoundProviderChrome';
import { NodeDnsProviderEditor } from './NodeDnsProviderEditor';
import { NodeSyncDnsOnSaveField } from './NodeSyncDnsOnSaveField';
import { ProviderMetaFieldsEditor } from './ProviderMetaFieldsEditor';

export interface NodeDnsZonesState {
  supported: boolean;
  hasRequested?: boolean;
  zones: readonly Schemas['ProviderZoneDTO'][];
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
  allProviders: Schemas['ProviderDTO'][];
  descriptorByKind: ReadonlyMap<string, Schemas['ProviderDescriptorDTO']>;
  dnsProviderId: string;
  dnsProviderMeta: Record<string, string>;
  selectedDnsProvider?: Schemas['ProviderDTO'];
  selectedDnsDescriptor?: Schemas['ProviderDescriptorDTO'];
  nodeNameHint?: string;
  nodePublicDomain?: string;
  dnsZones: NodeDnsZonesState;
  onDnsProviderChange: (id: string) => void;
  onDnsMetaChange: (meta: Record<string, string>, opts?: { fqdn?: string }) => void;
  syncDnsOnSave?: boolean;
  onSyncDnsOnSaveChange?: (checked: boolean) => void;
  syncDnsDisabledReason?: string;
}

export function AddNodeProvidersSection({
  idPrefix = 'add-node',
  disabled = false,
  embedded = false,
  headerActions,
  allProviders,
  descriptorByKind,
  dnsProviderId,
  dnsProviderMeta,
  selectedDnsProvider,
  selectedDnsDescriptor,
  nodeNameHint,
  nodePublicDomain,
  dnsZones,
  onDnsProviderChange,
  onDnsMetaChange,
  syncDnsOnSave,
  onSyncDnsOnSaveChange,
  syncDnsDisabledReason,
}: AddNodeProvidersSectionProps) {
  const { t } = useI18n();
  const canShowSyncDnsOnSave =
    Boolean(onSyncDnsOnSaveChange) &&
    Boolean(selectedDnsProvider && providerHasDnsCapabilities(selectedDnsProvider, selectedDnsDescriptor));

  const availableProviders = allProviders.filter((p) => {
    const idStr = String(p.id);
    if (idStr === dnsProviderId) return false;
    const desc = descriptorByKind.get(p.kind);
    return !dnsProviderId && providerHasDnsCapabilities(p, desc);
  });

  const canBindMore = !disabled && availableProviders.length > 0;
  const hasAnyConfigured = allProviders.length > 0;
  const hasAnyBound = Boolean(dnsProviderId);

  const handleBindProvider = (provider: Schemas['ProviderDTO']) => {
    const desc = descriptorByKind.get(provider.kind);
    if (!dnsProviderId && providerHasDnsCapabilities(provider, desc)) {
      onDnsProviderChange(String(provider.id));
    }
  };

  const dnsProviderName = selectedDnsProvider?.name ?? `#${dnsProviderId}`;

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
            {canShowSyncDnsOnSave && onSyncDnsOnSaveChange ? (
              <NodeSyncDnsOnSaveField
                idPrefix={idPrefix}
                checked={Boolean(syncDnsOnSave)}
                disabled={disabled}
                disabledReason={syncDnsDisabledReason}
                onChange={onSyncDnsOnSaveChange}
              />
            ) : null}
          </div>
        </div>
      ) : null}
    </section>
  );
}
