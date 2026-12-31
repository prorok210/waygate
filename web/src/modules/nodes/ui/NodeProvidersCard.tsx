import type { Schemas } from '@/api/types';
import { Button, EditIcon, Plus, Refresh } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ProviderCapabilityBadges, ProviderLogo } from '@/modules/providers';
import type { NodeDnsSyncPreview } from '../model/dnsSync';
import { AddNodeProvidersSection, type NodeDnsZonesState } from './AddNodeProvidersSection';
import { NodeDnsSyncDialog } from './NodeDnsSyncDialog';
import { NodeDnsSyncResultBanner } from './NodeDnsSyncResultBanner';
import { ProviderMetaStrip } from './NodeProviderSummaryStrips';

export interface NodeProvidersDnsSyncState {
  preview: NodeDnsSyncPreview;
  disabledReason?: string;
  dialogOpen: boolean;
  isPending: boolean;
  lastResult: Schemas['NodeDNSSyncResponse'] | null;
  lastError: string | null;
  syncOnSave: boolean;
  onSyncOnSaveChange: (checked: boolean) => void;
  onOpenDialog: () => void;
  onDialogOpenChange: (open: boolean) => void;
  onConfirmSync: () => void;
  onDismissResult: () => void;
}

export interface NodeProvidersCardProps {
  node: Schemas['NodeDTO'];
  boundDnsProvider: Schemas['NodeBoundProviderDTO'] | null;
  editing: boolean;
  saving: boolean;
  allProviders: Schemas['ProviderDTO'][];
  descriptorByKind: ReadonlyMap<string, Schemas['ProviderDescriptorDTO']>;
  dnsProviderId: string;
  dnsMeta: Record<string, string>;
  selectedDnsProvider?: Schemas['ProviderDTO'];
  selectedDnsDescriptor?: Schemas['ProviderDescriptorDTO'];
  dnsZones: NodeDnsZonesState;
  onStartEdit: () => void;
  onCancelEdit: () => void;
  onSave: () => void;
  onDnsProviderChange: (id: string) => void;
  onDnsMetaChange: (meta: Record<string, string>) => void;
  dnsSync?: NodeProvidersDnsSyncState;
  embedded?: boolean;
  renderSyncDialog?: boolean;
  canMutate?: boolean;
}

function collectMetaPairs(meta?: Record<string, string>): Array<{ key: string; value: string }> {
  if (!meta) return [];
  return Object.entries(meta)
    .filter(([k, v]) => k.trim().length > 0 && v.trim().length > 0)
    .map(([key, value]) => ({ key, value }));
}

export function NodeProvidersCard({
  node,
  boundDnsProvider,
  editing,
  saving,
  allProviders,
  descriptorByKind,
  dnsProviderId,
  dnsMeta,
  selectedDnsProvider,
  selectedDnsDescriptor,
  dnsZones,
  onStartEdit,
  onCancelEdit,
  onSave,
  onDnsProviderChange,
  onDnsMetaChange,
  dnsSync,
  embedded = false,
  renderSyncDialog = true,
  canMutate = true,
}: NodeProvidersCardProps) {
  const { t } = useI18n();

  if (editing) {
    return (
      <form
        data-testid="node-providers-card"
        className={
          embedded
            ? 'flex flex-col gap-4'
            : 'waygate-card flex flex-col gap-4 rounded-lg border border-line-rim bg-surface p-5'
        }
        onSubmit={(e) => {
          e.preventDefault();
          onSave();
        }}
      >
        <AddNodeProvidersSection
          idPrefix="node-detail-providers"
          embedded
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
          dnsProviderId={dnsProviderId}
          dnsProviderMeta={dnsMeta}
          selectedDnsProvider={selectedDnsProvider}
          selectedDnsDescriptor={selectedDnsDescriptor}
          nodeNameHint={node.name}
          nodePublicDomain={node.public_domain}
          dnsZones={dnsZones}
          onDnsProviderChange={onDnsProviderChange}
          onDnsMetaChange={(next) => onDnsMetaChange(next)}
          syncDnsOnSave={dnsSync?.syncOnSave}
          onSyncDnsOnSaveChange={dnsSync?.onSyncOnSaveChange}
          syncDnsDisabledReason={dnsSync?.disabledReason}
        />
      </form>
    );
  }

  const descriptor = boundDnsProvider ? descriptorByKind.get(boundDnsProvider.kind) : undefined;
  const metaPairs = boundDnsProvider ? collectMetaPairs(node.dns_provider_meta) : [];

  return (
    <section
      data-testid="node-providers-card"
      aria-label={t('nodes.ipTab.dnsProviderTitle')}
      className={
        embedded
          ? 'flex flex-col gap-3'
          : 'waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-5'
      }
    >
      {!embedded ? (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h3 className="type-heading text-fg">{t('nodes.ipTab.dnsProviderTitle')}</h3>

          {canMutate ? (
            <Button
              type="button"
              variant={!boundDnsProvider ? 'primary' : 'secondary'}
              size="sm"
              leftIcon={!boundDnsProvider ? <Plus size={14} /> : <EditIcon size={14} />}
              data-testid="node-providers-edit-btn"
              onClick={onStartEdit}
            >
              {!boundDnsProvider ? t('nodes.addDrawer.bindProviderButton') : t('common.edit')}
            </Button>
          ) : null}
        </div>
      ) : null}

      {!boundDnsProvider ? (
        <div className="flex flex-col items-start gap-3">
          <p className="type-meta text-fg-muted">{t('nodes.ipTab.noProvidersBound')}</p>
          {embedded && canMutate ? (
            <Button
              type="button"
              variant="primary"
              size="sm"
              leftIcon={<Plus size={14} />}
              data-testid="node-providers-edit-btn"
              onClick={onStartEdit}
            >
              {t('nodes.addDrawer.bindProviderButton')}
            </Button>
          ) : null}
        </div>
      ) : (
        <div className="divide-y divide-line-divider rounded-md border border-line-hairline bg-canvas/35">
          <div
            data-testid={`bound-provider-summary-${boundDnsProvider.id}`}
            className="flex flex-col gap-3 px-4 py-3.5"
          >
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1">
                <ProviderLogo
                  kind={boundDnsProvider.kind}
                  category={boundDnsProvider.category}
                  source={descriptor?.source}
                  size="sm"
                  className="shrink-0"
                />
                <span translate="no" className="type-table wrap-anywhere font-semibold text-fg">
                  {boundDnsProvider.name}
                </span>
                <span translate="no" className="type-mono-sm wrap-anywhere text-fg-muted">
                  {descriptor?.display_name ?? boundDnsProvider.kind}
                </span>
              </div>

              {embedded && canMutate ? (
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  leftIcon={<EditIcon size={13} />}
                  data-testid="node-providers-edit-btn"
                  onClick={onStartEdit}
                >
                  {t('common.edit')}
                </Button>
              ) : null}
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2">
              <ProviderCapabilityBadges capabilities={boundDnsProvider.capabilities} />
              {canMutate && dnsSync && boundDnsProvider.capabilities.can_manage_dns ? (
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

            <ProviderMetaStrip
              providerId={boundDnsProvider.id}
              pairs={metaPairs}
              descriptor={descriptor}
              dnsZones={dnsZones.zones}
              showEmpty
            />

            {dnsSync &&
            boundDnsProvider.capabilities.can_manage_dns &&
            (dnsSync.lastResult || dnsSync.lastError) ? (
              <NodeDnsSyncResultBanner
                result={dnsSync.lastResult}
                error={dnsSync.lastError}
                retrying={dnsSync.isPending}
                onRetry={dnsSync.onConfirmSync}
                onDismiss={dnsSync.onDismissResult}
              />
            ) : null}
          </div>
        </div>
      )}

      {renderSyncDialog && dnsSync && boundDnsProvider && boundDnsProvider.capabilities.can_manage_dns ? (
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
