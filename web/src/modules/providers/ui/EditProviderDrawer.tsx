import type { NodeDTO, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { ProviderConfigDialog } from './ProviderConfigDialog';

export interface EditProviderDrawerProps {
  provider: ProviderDTO | null;
  descriptor?: ProviderDescriptorDTO;
  catalogLoading?: boolean;
  catalogError?: string | null;
  onRetryCatalog?: () => void;
  boundNodes?: readonly NodeDTO[];
  onUpdated?: (updated: ProviderDTO) => void;
  onClose: () => void;
}

export function EditProviderDrawer({
  provider,
  descriptor,
  catalogLoading = false,
  catalogError = null,
  onRetryCatalog,
  boundNodes,
  onUpdated,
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
      onUpdated={onUpdated}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    />
  );
}
