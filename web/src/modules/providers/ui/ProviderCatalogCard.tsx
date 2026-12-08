import type { ProviderDescriptorDTO } from '@/api/types';
import { Button, Plus } from '@/common/ui';
import { useI18n } from '@/i18n';
import { listProviderCapabilities } from '../model/providerHelpers';
import { ProviderCapabilityBadges } from './ProviderCapabilityBadges';
import { ProviderLogo } from './ProviderLogo';

export interface ProviderCatalogCardProps {
  descriptor: ProviderDescriptorDTO;
  onCreate: (descriptor: ProviderDescriptorDTO) => void;
}

export function ProviderCatalogCard({ descriptor, onCreate }: ProviderCatalogCardProps) {
  const { t } = useI18n();
  const hasCapabilities = listProviderCapabilities(descriptor.capabilities).length > 0;

  return (
    <article
      data-testid={`provider-catalog-card-${descriptor.kind}`}
      className="flex h-full flex-col justify-between gap-4 rounded-lg border border-line-hairline bg-surface p-5 transition-[border-color] duration-150 ease-out hover:border-line-rim"
    >
      <div className="flex flex-col gap-3.5">
        <div className="flex items-center gap-3">
          <ProviderLogo
            kind={descriptor.kind}
            category={descriptor.category}
            source={descriptor.source}
            size="md"
          />
          <h2 className="type-section min-w-0 flex-1 truncate text-fg" title={descriptor.display_name}>
            {descriptor.display_name}
          </h2>
        </div>

        <p className="type-meta text-fg-secondary">{descriptor.description}</p>

        {hasCapabilities ? (
          <div className="flex flex-col gap-2">
            <span className="type-header text-fg-muted">{t('providers.cardCapabilitiesLabel')}</span>
            <ProviderCapabilityBadges capabilities={descriptor.capabilities} />
          </div>
        ) : null}
      </div>

      <div className="border-t border-line-divider pt-3.5">
        <Button
          variant="primary"
          size="md"
          leftIcon={<Plus size={14} />}
          className="w-full"
          onClick={() => onCreate(descriptor)}
        >
          {t('providers.cardCreateAction')}
        </Button>
      </div>
    </article>
  );
}
