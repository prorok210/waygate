import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Chevron } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { CloudflareZonesState } from '../hooks/useCloudflareZones';
import {
  isReadOnlyEndpointProviderField,
  isSecretProviderField,
  isSelectableEndpointProviderField,
} from '../model/providerHelpers';
import { CloudflareZoneField } from './CloudflareZoneField';
import { ProviderFieldInput } from './ProviderFieldInput';

export interface ProviderFieldsSectionProps {
  fields: readonly Schemas['ProviderFieldDTO'][];
  providerKind?: string;
  idPrefix: string;
  values: Record<string, string>;
  errors?: Record<string, string>;
  configuredKeys?: readonly string[];
  preserveConfiguredSecrets?: boolean;
  forceReplaceSecrets?: boolean;
  cloudflareZones?: CloudflareZonesState;
  onChange: (key: string, nextValue: string) => void;
}

export function ProviderFieldsSection({
  fields,
  providerKind,
  idPrefix,
  values,
  errors,
  configuredKeys,
  preserveConfiguredSecrets = false,
  forceReplaceSecrets = false,
  cloudflareZones,
  onChange,
}: ProviderFieldsSectionProps) {
  const { t } = useI18n();
  const visibleFields = fields.filter((f) => {
    if (!isReadOnlyEndpointProviderField(f)) return true;
    return preserveConfiguredSecrets && (values[f.key] ?? '').trim().length > 0;
  });
  const primaryFields = visibleFields.filter((f) => !f.advanced);
  const advancedFields = visibleFields.filter((f) => f.advanced);
  const configuredSet = new Set(configuredKeys ?? []);

  const [advancedOpen, setAdvancedOpen] = useState(() =>
    advancedFields.some(
      (f) =>
        (values[f.key] ?? '').trim().length > 0 ||
        Boolean(errors?.[f.key]) ||
        (preserveConfiguredSecrets && isSecretProviderField(f) && configuredSet.has(f.key)),
    ),
  );
  const hasAdvancedError = advancedFields.some((f) => Boolean(errors?.[f.key]));
  const isAdvancedExpanded = advancedOpen || hasAdvancedError;

  const renderField = (field: Schemas['ProviderFieldDTO']) => {
    if (providerKind?.toLowerCase() === 'cloudflare' && field.key === 'zone_id' && cloudflareZones) {
      return (
        <CloudflareZoneField
          key={field.key}
          field={field}
          idPrefix={idPrefix}
          value={values[field.key] ?? ''}
          error={errors?.[field.key]}
          zonesState={cloudflareZones}
          onChange={(val) => onChange(field.key, val)}
        />
      );
    }
    const preserveSecret =
      preserveConfiguredSecrets && isSecretProviderField(field) && configuredSet.has(field.key);
    const forceReplaceSecret =
      forceReplaceSecrets && isSecretProviderField(field) && (field.required || configuredSet.has(field.key));
    const readOnlyEndpoint = isReadOnlyEndpointProviderField(field);
    const selectableEndpoint = isSelectableEndpointProviderField(field);
    return (
      <ProviderFieldInput
        key={field.key}
        field={field}
        providerKind={providerKind}
        idPrefix={idPrefix}
        value={values[field.key] ?? ''}
        error={errors?.[field.key]}
        readOnly={readOnlyEndpoint}
        helperText={
          readOnlyEndpoint
            ? t('providers.customEndpointReadOnlyHint')
            : selectableEndpoint
              ? t('providers.customEndpointSelectHint')
              : undefined
        }
        preserveConfiguredSecret={preserveSecret}
        forceReplaceSecret={forceReplaceSecret}
        onChange={(val) => onChange(field.key, val)}
      />
    );
  };

  return (
    <div className="flex flex-col gap-3">
      {primaryFields.map(renderField)}

      {advancedFields.length > 0 ? (
        <div className="flex flex-col gap-2.5 pt-1">
          <button
            type="button"
            aria-expanded={isAdvancedExpanded}
            onClick={() => setAdvancedOpen((prev) => !prev)}
            className="inline-flex w-fit items-center gap-1.5 rounded-sm py-1 text-[0.75rem] font-medium text-fg-secondary transition-colors hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
          >
            <Chevron
              size={14}
              className={cn('transition-transform duration-150 ease-out', isAdvancedExpanded && 'rotate-180')}
            />
            <span>{t('providers.advancedSectionToggle', { count: advancedFields.length })}</span>
          </button>

          {isAdvancedExpanded ? (
            <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-elevated/45 p-3">
              {advancedFields.map(renderField)}
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
