import type { Schemas } from '@/api/types';
import { Button, FormField, InlineAlertBanner, Refresh, Select } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { CloudflareZonesState } from '../hooks/useCloudflareZones';

export interface CloudflareZoneFieldProps {
  field: Schemas['ProviderFieldDTO'];
  idPrefix: string;
  value: string;
  error?: string;
  zonesState: CloudflareZonesState;
  onChange: (next: string) => void;
}

export function CloudflareZoneField({
  field,
  idPrefix,
  value,
  error,
  zonesState,
  onChange,
}: CloudflareZoneFieldProps) {
  const { t } = useI18n();
  const id = `${idPrefix}-${field.key}`;
  const currentValue = value.trim();
  const hasCurrentInList = currentValue !== '' && zonesState.zones.some((z) => z.id === currentValue);
  const showSelect = zonesState.zones.length > 0 || currentValue !== '';
  const actionLabel = zonesState.isLoading
    ? t('providers.cloudflareZoneLoading')
    : zonesState.loaded || zonesState.zones.length > 0
      ? t('providers.cloudflareZoneReload')
      : t('providers.cloudflareZoneLoad');

  let helperText: string | undefined;
  if (!zonesState.canFetch) {
    helperText = t('providers.cloudflareZoneNeedToken');
  } else if (zonesState.loaded && zonesState.zones.length === 0) {
    helperText = t('providers.cloudflareZoneEmpty');
  } else if (zonesState.zones.length > 0) {
    helperText = t('providers.cloudflareZoneReadyHint', { count: zonesState.zones.length });
  }

  return (
    <div data-testid="cloudflare-zone-field" className="flex flex-col gap-2">
      <FormField
        id={id}
        label={t('providers.cloudflareZoneSelectLabel')}
        required={field.required}
        helperText={helperText}
        error={error}
      >
        <div className="flex flex-wrap items-center gap-2">
          <div className="min-w-0 flex-1">
            <Select
              id={id}
              value={currentValue}
              disabled={(!showSelect && !zonesState.isLoading) || zonesState.isLoading}
              hasError={Boolean(error)}
              onChange={(e) => onChange(e.target.value)}
            >
              <option value="">{t('providers.cloudflareZoneSelectNone')}</option>
              {currentValue !== '' && !hasCurrentInList ? (
                <option value={currentValue}>
                  {t('providers.cloudflareZoneCurrentFallback', { zoneId: currentValue })}
                </option>
              ) : null}
              {zonesState.zones.map((zone) => (
                <option key={zone.id} value={zone.id}>
                  {zone.status && zone.status !== 'active'
                    ? `${zone.name} (${zone.id} · ${zone.status})`
                    : `${zone.name} (${zone.id})`}
                </option>
              ))}
            </Select>
          </div>
          <Button
            type="button"
            variant="secondary"
            size="md"
            leftIcon={<Refresh size={14} />}
            loading={zonesState.isLoading}
            disabled={!zonesState.canFetch || zonesState.isLoading}
            onClick={zonesState.onLoadZones}
          >
            {actionLabel}
          </Button>
        </div>
      </FormField>

      {zonesState.error ? (
        <InlineAlertBanner
          severity="error"
          message={zonesState.error}
          action={
            zonesState.canFetch
              ? {
                  label: t('common.retry'),
                  onClick: zonesState.onLoadZones,
                }
              : undefined
          }
        />
      ) : null}
    </div>
  );
}
