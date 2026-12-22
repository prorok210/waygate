import type { ProviderDescriptorDTO, ProviderZoneDTO } from '@/api/types';
import { useI18n } from '@/i18n';
import { resolveProviderMetaDisplayItems } from '../model/providerMetaDisplay';

export function ProviderMetaStrip({
  providerId,
  pairs,
  descriptor,
  dnsZones,
  showEmpty,
}: {
  providerId: number;
  pairs: ReadonlyArray<{ key: string; value: string }>;
  descriptor?: ProviderDescriptorDTO;
  dnsZones: readonly ProviderZoneDTO[];
  showEmpty: boolean;
}) {
  const { t, lang } = useI18n();
  const items = resolveProviderMetaDisplayItems({
    pairs,
    descriptor,
    dnsZones,
    t,
    lang,
  });

  if (items.length === 0) {
    if (!showEmpty) return null;
    return (
      <div
        data-testid={`bound-provider-meta-${providerId}`}
        className="flex items-center rounded-md border border-line-hairline bg-input/60 px-3 py-2"
      >
        <span className="type-meta text-fg-muted">{t('nodes.ipTab.noProviderMeta')}</span>
      </div>
    );
  }

  return (
    <div
      data-testid={`bound-provider-meta-${providerId}`}
      className="rounded-md border border-line-hairline bg-input/60 px-3 py-2"
    >
      <dl className="m-0 flex flex-wrap items-baseline gap-x-5 gap-y-1.5 text-[0.8125rem]">
        {items.map((item) => (
          <div
            key={item.key}
            className="flex max-w-full min-w-0 flex-wrap items-baseline gap-x-1.5 gap-y-0.5"
          >
            <dt className="type-meta shrink-0 text-fg-muted">{item.label}:</dt>
            <dd className="m-0 flex min-w-0 flex-wrap items-baseline gap-x-1.5 gap-y-0.5">
              <span translate="no" className="type-mono-sm wrap-anywhere font-medium text-fg">
                {item.primaryValue}
              </span>
              {item.secondaryValue ? (
                <span translate="no" className="type-mono-sm wrap-anywhere text-fg-muted">
                  ({item.secondaryValue})
                </span>
              ) : null}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
