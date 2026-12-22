import type { Schemas } from '@/api/types';
import type { ProviderConnectionTestState } from '../model/providerHelpers';
import { ProviderConfigDialog } from './ProviderConfigDialog';

export interface EditProviderDrawerProps {
  provider: Schemas['ProviderDTO'] | null;
  descriptor?: Schemas['ProviderDescriptorDTO'];
  catalogLoading?: boolean;
  catalogError?: string | null;
  onRetryCatalog?: () => void;
  boundNodes?: readonly Schemas['NodeDTO'][];
  onSelectNode?: (node: Schemas['NodeDTO']) => void;
  onUpdated?: (updated: Schemas['ProviderDTO']) => void;
  onConnectionTested?: (providerId: number, state: ProviderConnectionTestState, persisted: boolean) => void;
  onClose: () => void;
}

export function EditProviderDrawer({
  provider,
  descriptor,
  catalogLoading = false,
  catalogError = null,
  onRetryCatalog,
  boundNodes,
  onSelectNode,
  onUpdated,
  onConnectionTested,
  onClose,
}: EditProviderDrawerProps) {
  return (
    <ProviderConfigDialog
      mode="edit"
      open={Boolean(provider)}
      provider={provider}
      descriptor={descriptor}
      catalogLoading={catalogLoading}
      catalogError={catalogError}
      onRetryCatalog={onRetryCatalog}
      boundNodes={boundNodes}
      onSelectNode={onSelectNode}
      onUpdated={onUpdated}
      onConnectionTested={onConnectionTested}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    />
  );
}
