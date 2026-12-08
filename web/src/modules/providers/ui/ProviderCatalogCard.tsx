import type { ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { Button, Plus, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { listProviderCapabilities } from '../model/providerHelpers';
import { ProviderLogo } from './ProviderLogo';

export interface ProviderCatalogCardProps {
  descriptor: ProviderDescriptorDTO;
  configuredInstances?: readonly ProviderDTO[];
  onCreate: (descriptor: ProviderDescriptorDTO) => void;
  onUpdate: (provider: ProviderDTO, descriptor: ProviderDescriptorDTO) => void;
}

function formatPublicHint(provider: ProviderDTO, descriptor: ProviderDescriptorDTO): string | null {
  const publicCfg = provider.public_config ?? {};
  const orderedKeys = [
    ...descriptor.fields.filter((f) => !f.advanced).map((f) => f.key),
    ...descriptor.fields.filter((f) => f.advanced).map((f) => f.key),
    ...Object.keys(publicCfg),
  ];
  for (const key of orderedKeys) {
    const val = publicCfg[key]?.trim();
    if (val) return `${key}=${val}`;
  }
  return null;
}

export function ProviderCatalogCard({
  descriptor,
  configuredInstances = [],
  onCreate,
  onUpdate,
}: ProviderCatalogCardProps) {
  const { t } = useI18n();
  const capabilities = listProviderCapabilities(descriptor.capabilities);
  const count = configuredInstances.length;
  const singleInstance = count === 1 ? configuredInstances[0] : undefined;
  const singleHint = singleInstance ? formatPublicHint(singleInstance, descriptor) : null;

  return (
    <article
      data-testid={`provider-catalog-card-${descriptor.kind}`}
      className="flex h-full flex-col justify-between gap-4 rounded-lg border border-line-hairline bg-surface p-5 transition-[border-color] duration-150 ease-out hover:border-line-rim"
    >
      <div className="flex flex-col gap-3.5">
        <div className="flex items-start gap-3">
          <ProviderLogo
            kind={descriptor.kind}
            category={descriptor.category}
            source={descriptor.source}
            size="md"
          />
          <div className="flex min-w-0 flex-1 flex-col gap-1.5">
            <h2 className="type-section truncate text-fg" title={descriptor.display_name}>
              {descriptor.display_name}
            </h2>
            <div className="flex flex-wrap items-center gap-1.5">
              <StatusBadge
                tone={descriptor.category === 'vm' ? 'teal' : 'violet'}
                label={descriptor.category === 'vm' ? t('providers.categoryVm') : t('providers.categoryDns')}
                size="sm"
              />
              {descriptor.source === 'plugin' ? (
                <StatusBadge tone="info" label={t('providers.sourcePlugin')} size="sm" />
              ) : null}
              {count === 1 ? (
                <StatusBadge variant="up" label={t('providers.cardConfigured')} size="sm" />
              ) : count > 1 ? (
                <StatusBadge tone="ok" label={t('providers.cardConfiguredCount', { count })} size="sm" />
              ) : null}
            </div>
          </div>
        </div>

        <p className="type-meta text-fg-secondary">{descriptor.description}</p>

        {capabilities.length > 0 ? (
          <div className="flex flex-col gap-2">
            <span className="type-header text-fg-muted">{t('providers.cardCapabilitiesLabel')}</span>
            <ul aria-label={t('providers.cardCapabilitiesLabel')} className="flex flex-wrap gap-1.5">
              {capabilities.map((cap) => (
                <li key={cap.id}>
                  <StatusBadge tone={cap.tone} label={t(cap.labelKey)} size="sm" />
                </li>
              ))}
            </ul>
          </div>
        ) : null}
      </div>

      <div className="flex flex-col gap-2.5 border-t border-line-divider pt-3.5">
        {count === 0 ? (
          <Button
            variant="primary"
            size="md"
            leftIcon={<Plus size={14} />}
            className="w-full"
            onClick={() => onCreate(descriptor)}
          >
            {t('providers.cardCreateAction')}
          </Button>
        ) : singleInstance ? (
          <>
            <div className="flex min-w-0 items-center justify-between gap-2 rounded-md border border-line-divider bg-input/70 px-2.5 py-1.5">
              <span
                translate="no"
                title={singleInstance.name}
                className="type-mono-sm min-w-0 shrink truncate text-fg"
              >
                {singleInstance.name}
              </span>
              {singleHint ? (
                <span
                  translate="no"
                  title={singleHint}
                  className="type-mono-sm min-w-0 max-w-[65%] truncate text-right text-fg-muted"
                >
                  {singleHint}
                </span>
              ) : null}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Button
                variant="primary"
                size="sm"
                className="min-h-9 flex-1"
                onClick={() => onUpdate(singleInstance, descriptor)}
              >
                {t('providers.cardUpdateAction')}
              </Button>
              <Button
                variant="secondary"
                size="sm"
                leftIcon={<Plus size={13} />}
                className="min-h-9"
                onClick={() => onCreate(descriptor)}
              >
                {t('providers.cardCreateAnotherAction')}
              </Button>
            </div>
          </>
        ) : (
          <>
            <ul className="flex max-h-32 flex-col gap-1.5 overflow-y-auto pr-0.5">
              {configuredInstances.map((inst) => (
                <li
                  key={inst.id}
                  className="flex min-w-0 items-center justify-between gap-2 rounded-md border border-line-divider bg-input/70 px-2.5 py-1"
                >
                  <span
                    translate="no"
                    title={inst.name}
                    className="type-mono-sm min-w-0 flex-1 truncate text-fg"
                  >
                    {inst.name}
                  </span>
                  <Button
                    variant="ghost"
                    size="sm"
                    className="shrink-0"
                    aria-label={t('providers.cardUpdateInstanceAria', { name: inst.name })}
                    onClick={() => onUpdate(inst, descriptor)}
                  >
                    {t('providers.cardUpdateAction')}
                  </Button>
                </li>
              ))}
            </ul>
            <Button
              variant="secondary"
              size="sm"
              leftIcon={<Plus size={13} />}
              className="min-h-9 w-full"
              onClick={() => onCreate(descriptor)}
            >
              {t('providers.cardCreateAnotherAction')}
            </Button>
          </>
        )}
      </div>
    </article>
  );
}
