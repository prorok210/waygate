import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import {
  Button,
  Check,
  CloseIcon,
  FormField,
  Globe,
  InlineAlertBanner,
  Pill,
  Plus,
  Refresh,
  RowActionButton,
  RowActionsGroup,
  Select,
  type SelectOption,
  Star,
  StatusBadge,
  TextInput,
  Trash,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import type { DnsProviderOption } from '../hooks/useMirrorSettings';
import { zoneSelectionKey } from '../model/mirrorSettings';

export interface BoundZonesSectionProps {
  zones: readonly Schemas['BoundMirrorZoneDTO'][];
  dnsProviders: readonly DnsProviderOption[];
  pickerOpen: boolean;
  onTogglePicker: (open: boolean) => void;
  selectedProviderId: string;
  onSelectProviderId: (id: string) => void;
  selectedProviderEntry?: DnsProviderOption;
  providerZones: readonly Schemas['ProviderZoneDTO'][];
  providerZonesLoading: boolean;
  providerZonesError: string | null;
  onRefetchProviderZones: () => void;
  manualZoneName: string;
  onManualZoneNameChange: (val: string) => void;
  manualZoneId: string;
  onManualZoneIdChange: (val: string) => void;
  manualZoneError: string | null;
  onBindProviderZone: (zone: Schemas['ProviderZoneDTO']) => void;
  onBindManualZone: () => void;
  onSetDefaultZone: (key: string) => void;
  onRemoveZone: (key: string) => void;
  canMutate?: boolean;
}

export function BoundZonesSection({
  zones,
  dnsProviders,
  pickerOpen,
  onTogglePicker,
  selectedProviderId,
  onSelectProviderId,
  selectedProviderEntry,
  providerZones,
  providerZonesLoading,
  providerZonesError,
  onRefetchProviderZones,
  manualZoneName,
  onManualZoneNameChange,
  manualZoneId,
  onManualZoneIdChange,
  manualZoneError,
  onBindProviderZone,
  onBindManualZone,
  onSetDefaultZone,
  onRemoveZone,
  canMutate = true,
}: BoundZonesSectionProps) {
  const { t } = useI18n();
  const boundKeys = new Set(zones.map((z) => zoneSelectionKey(z)));

  const providerOptions: SelectOption[] = dnsProviders.map(({ provider, canManageTxt }) => ({
    value: String(provider.id),
    label: provider.name,
    description: `${provider.kind} · ${
      canManageTxt ? t('mirrors.form.dnsProviderTxtTag') : t('mirrors.form.dnsProviderNoTxtTag')
    }`,
  }));

  return (
    <section
      data-testid="mirror-bound-zones-section"
      className="waygate-card flex flex-col gap-4 rounded-xl border border-line-hairline bg-surface p-4 sm:p-5"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex max-w-2xl flex-col gap-1">
          <h2 className="type-heading-display text-fg">{t('mirrors.settings.zonesHeading')}</h2>
          <p className="type-body text-fg-secondary">{t('mirrors.settings.zonesDescription')}</p>
        </div>
        {canMutate && dnsProviders.length > 0 ? (
          <Button
            type="button"
            variant={pickerOpen ? 'ghost' : 'primary'}
            size="sm"
            leftIcon={pickerOpen ? <CloseIcon size={14} /> : <Plus size={14} />}
            onClick={() => onTogglePicker(!pickerOpen)}
            data-testid="toggle-zone-picker-button"
          >
            {pickerOpen ? t('mirrors.settings.closeZonePicker') : t('mirrors.settings.bindZoneButton')}
          </Button>
        ) : null}
      </div>

      {dnsProviders.length === 0 ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-line-hairline bg-input px-3.5 py-3">
          <span className="type-meta text-fg-secondary">{t('mirrors.settings.noDnsProvidersHint')}</span>
          <Link
            to="/settings"
            search={{ tab: 'infrastructure', section: 'dns' }}
            className="type-meta font-medium text-accent-signal hover:underline"
          >
            {t('mirrors.form.manageProvidersLink')} →
          </Link>
        </div>
      ) : null}

      {canMutate && pickerOpen && dnsProviders.length > 0 ? (
        <div
          data-testid="mirror-zone-picker"
          className="flex flex-col gap-3 rounded-lg border border-line-control bg-input p-3.5"
        >
          <div className="flex flex-wrap items-end gap-3">
            <FormField
              id="mirror-bind-provider"
              label={t('mirrors.form.dnsProviderLabel')}
              className="min-w-[220px] flex-1"
            >
              <Select
                id="mirror-bind-provider"
                value={selectedProviderId}
                onValueChange={onSelectProviderId}
                options={providerOptions}
              />
            </FormField>

            {selectedProviderEntry?.supportsZoneListing ? (
              <Button
                type="button"
                variant="secondary"
                size="md"
                leftIcon={<Refresh size={14} />}
                loading={providerZonesLoading}
                onClick={onRefetchProviderZones}
              >
                {t('mirrors.settings.refreshZones')}
              </Button>
            ) : null}
          </div>

          {selectedProviderEntry?.supportsZoneListing ? (
            <div className="flex flex-col gap-2">
              {providerZonesError ? (
                <InlineAlertBanner
                  severity="error"
                  message={providerZonesError}
                  action={{ label: t('mirrors.retry'), onClick: onRefetchProviderZones }}
                />
              ) : providerZonesLoading ? (
                <span className="type-meta text-fg-secondary">{t('mirrors.settings.loadingZones')}</span>
              ) : providerZones.length === 0 ? (
                <span className="type-meta text-fg-secondary">{t('mirrors.settings.noProviderZones')}</span>
              ) : (
                <div className="flex flex-col gap-1.5">
                  <span className="type-meta text-fg-secondary">
                    {t('mirrors.settings.availableZonesHint', { count: providerZones.length })}
                  </span>
                  <div className="flex flex-wrap gap-2">
                    {providerZones.map((zone) => {
                      const zKey = zoneSelectionKey({
                        dns_provider_id: selectedProviderEntry.provider.id,
                        zone_id: zone.id,
                        zone_name: zone.name,
                      });
                      const alreadyBound = boundKeys.has(zKey);
                      return (
                        <Button
                          key={zone.id}
                          type="button"
                          variant={alreadyBound ? 'ghost' : 'secondary'}
                          size="sm"
                          disabled={alreadyBound}
                          leftIcon={alreadyBound ? <Check size={13} /> : <Plus size={13} />}
                          onClick={() => onBindProviderZone(zone)}
                          data-testid={`bind-zone-option-${zone.name}`}
                        >
                          <span translate="no">{zone.name}</span>
                        </Button>
                      );
                    })}
                  </div>
                </div>
              )}
            </div>
          ) : null}

          {selectedProviderEntry &&
          (!selectedProviderEntry.supportsZoneListing || Boolean(providerZonesError)) ? (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end">
              <FormField
                id="mirror-manual-zone-name"
                label={t('mirrors.settings.manualZoneNameLabel')}
                error={manualZoneError ?? undefined}
                required
              >
                <TextInput
                  id="mirror-manual-zone-name"
                  value={manualZoneName}
                  onChange={(e) => onManualZoneNameChange(e.target.value)}
                  placeholder="example.com"
                  monospace
                  hasError={Boolean(manualZoneError)}
                />
              </FormField>
              <FormField
                id="mirror-manual-zone-id"
                label={t('mirrors.settings.manualZoneIdLabel')}
                optional
                optionalLabel={t('common.optional')}
              >
                <TextInput
                  id="mirror-manual-zone-id"
                  value={manualZoneId}
                  onChange={(e) => onManualZoneIdChange(e.target.value)}
                  placeholder="zone-id"
                  monospace
                />
              </FormField>
              <Button
                type="button"
                variant="secondary"
                size="md"
                onClick={onBindManualZone}
                data-testid="bind-manual-zone-button"
              >
                {t('mirrors.settings.addZoneConfirm')}
              </Button>
            </div>
          ) : null}
        </div>
      ) : null}

      {zones.length === 0 ? (
        <div className="rounded-lg border border-dashed border-line-control bg-input/60 px-4 py-5 text-center">
          <p className="type-table text-fg">{t('mirrors.settings.emptyZonesTitle')}</p>
          <p className="type-meta mt-1 text-fg-secondary">{t('mirrors.settings.emptyZonesDescription')}</p>
        </div>
      ) : (
        <div className="flex flex-col gap-2">
          {zones.map((zone) => {
            const key = zoneSelectionKey(zone);
            return (
              <div
                key={key}
                data-testid={`bound-zone-row-${zone.zone_name}`}
                className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-line-hairline bg-input px-3.5 py-2.5"
              >
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                  <Globe size={15} className="shrink-0 text-fg-secondary" />
                  <span translate="no" className="type-mono-sm font-medium text-fg">
                    *.{zone.zone_name}
                  </span>
                  {zone.is_default ? (
                    <StatusBadge tone="info" size="sm" label={t('mirrors.settings.defaultZoneBadge')} />
                  ) : null}
                  {zone.provider_missing ? (
                    <StatusBadge tone="crit" size="sm" label={t('mirrors.settings.providerMissingBadge')} />
                  ) : (
                    <>
                      <Pill size="sm" className="border-line-hairline bg-muted-tint text-fg-secondary">
                        {zone.provider_name
                          ? `${zone.provider_name} · ${zone.provider_kind ?? 'dns'}`
                          : `#${zone.dns_provider_id}`}
                      </Pill>
                      {zone.can_manage_txt ? <StatusBadge tone="ok" size="sm" label="ACME DNS-01" /> : null}
                    </>
                  )}
                </div>

                {canMutate ? (
                  <RowActionsGroup className="gap-1.5">
                    {!zone.is_default && !zone.provider_missing ? (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        leftIcon={<Star size={13} />}
                        onClick={() => onSetDefaultZone(key)}
                      >
                        {t('mirrors.settings.makeDefaultZone')}
                      </Button>
                    ) : null}
                    <RowActionButton
                      tone="danger"
                      icon={<Trash size={14} />}
                      label={t('mirrors.settings.removeZoneAria', { zone: zone.zone_name })}
                      title={t('common.delete')}
                      onClick={() => onRemoveZone(key)}
                    />
                  </RowActionsGroup>
                ) : null}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}
