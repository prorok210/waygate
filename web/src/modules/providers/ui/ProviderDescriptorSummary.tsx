import type { ProviderDescriptorDTO } from '@/api/types';
import { StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { listProviderCapabilities } from '../model/providerHelpers';
import { ProviderLogo } from './ProviderLogo';

export interface ProviderDescriptorSummaryProps {
  descriptor: ProviderDescriptorDTO;
  subtitle?: string;
  showLogo?: boolean;
}

export function ProviderDescriptorSummary({
  descriptor,
  subtitle,
  showLogo = true,
}: ProviderDescriptorSummaryProps) {
  const { t } = useI18n();
  const capabilities = listProviderCapabilities(descriptor.capabilities);

  return (
    <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface p-3.5">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex min-w-0 items-center gap-2.5">
          {showLogo ? (
            <ProviderLogo
              kind={descriptor.kind}
              category={descriptor.category}
              source={descriptor.source}
              size="sm"
            />
          ) : null}
          <div className="flex min-w-0 flex-col">
            <span className="type-table truncate text-fg">{descriptor.display_name}</span>
            <span translate="no" className="type-mono-sm text-fg-muted">
              {descriptor.kind}
            </span>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <StatusBadge
            tone={descriptor.category === 'vm' ? 'teal' : 'violet'}
            label={descriptor.category === 'vm' ? t('providers.categoryVm') : t('providers.categoryDns')}
            size="sm"
          />
          <StatusBadge
            tone={descriptor.source === 'plugin' ? 'info' : 'muted'}
            label={
              descriptor.source === 'plugin' ? t('providers.sourcePlugin') : t('providers.sourceBuiltin')
            }
            size="sm"
          />
        </div>
      </div>
      <p className="type-meta text-fg-secondary">{subtitle ?? descriptor.description}</p>
      {capabilities.length > 0 ? (
        <div className="flex flex-wrap gap-1.5">
          {capabilities.map((cap) => (
            <StatusBadge key={cap.id} tone={cap.tone} label={t(cap.labelKey)} size="sm" />
          ))}
        </div>
      ) : null}
    </div>
  );
}
