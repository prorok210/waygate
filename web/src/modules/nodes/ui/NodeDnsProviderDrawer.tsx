import type { Schemas } from '@/api/types';
import { Drawer } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { NodeDnsZonesState } from './AddNodeProvidersSection';
import { NodeProvidersCard, type NodeProvidersDnsSyncState } from './NodeProvidersCard';

export interface NodeDnsProviderDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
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
  canMutate?: boolean;
}

export function NodeDnsProviderDrawer({
  open,
  onOpenChange,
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
  canMutate = true,
}: NodeDnsProviderDrawerProps) {
  const { t } = useI18n();

  return (
    <Drawer
      open={open}
      onOpenChange={(next) => {
        if (!next && editing) onCancelEdit();
        onOpenChange(next);
      }}
      width={520}
      title={t('nodes.ipTab.dnsProviderTitle')}
      subtitle={t('nodes.ipTab.dnsDrawerSubtitle', { name: node.name })}
      closeLabel={t('common.dialog.closeAria')}
    >
      <div data-testid="node-dns-provider-drawer">
        <NodeProvidersCard
          embedded
          renderSyncDialog={false}
          node={node}
          boundDnsProvider={boundDnsProvider}
          editing={editing}
          saving={saving}
          allProviders={allProviders}
          descriptorByKind={descriptorByKind}
          dnsProviderId={dnsProviderId}
          dnsMeta={dnsMeta}
          selectedDnsProvider={selectedDnsProvider}
          selectedDnsDescriptor={selectedDnsDescriptor}
          dnsZones={dnsZones}
          onStartEdit={onStartEdit}
          onCancelEdit={onCancelEdit}
          onSave={onSave}
          onDnsProviderChange={onDnsProviderChange}
          onDnsMetaChange={onDnsMetaChange}
          dnsSync={dnsSync}
          canMutate={canMutate}
        />
      </div>
    </Drawer>
  );
}
