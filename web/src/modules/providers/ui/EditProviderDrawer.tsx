import type { NodeDTO, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import type { ProviderConnectionTestState } from '../model/providerHelpers';
import { ProviderConfigDialog } from './ProviderConfigDialog';

export interface EditProviderDrawerProps {
  provider: ProviderDTO | null;
  descriptor?: ProviderDescriptorDTO;
  catalogLoading?: boolean;
  catalogError?: string | null;
  onRetryCatalog?: () => void;
  boundNodes?: readonly NodeDTO[];
  onSelectNode?: (node: NodeDTO) => void;
  onUpdated?: (updated: ProviderDTO) => void;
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
