import type { Schemas } from '@/api/types';
import {
  Button,
  FormField,
  InlineAlertBanner,
  Refresh,
  Select,
  type SelectOption,
  Skeleton,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useMirrorSettings } from '../hooks/useMirrorSettings';
import { BoundZonesSection } from './BoundZonesSection';

export interface MirrorDefaultsSettingsTabProps {
  onDirtyChange?: (dirty: boolean) => void;
  canMutate?: boolean;
}

export function MirrorDefaultsSettingsTab({
  onDirtyChange,
  canMutate = true,
}: MirrorDefaultsSettingsTabProps) {
  const { t } = useI18n();
  const state = useMirrorSettings(onDirtyChange);

  if (state.isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <div className="waygate-card flex flex-col gap-3 rounded-xl border border-line-hairline bg-surface p-5">
          <Skeleton variant="text" className="w-56" />
          <Skeleton variant="row" />
          <Skeleton variant="row" />
        </div>
      </div>
    );
  }

  if (state.loadError) {
    return (
      <InlineAlertBanner
        severity="error"
        message={state.loadError}
        action={{ label: t('mirrors.retry'), onClick: state.retryLoad }}
      />
    );
  }

  const strategyOptions: SelectOption[] = [
    {
      value: 'word_pair',
      label: t('mirrors.settings.strategyOptions.word_pair'),
      description: t('mirrors.settings.strategyDescriptions.word_pair'),
    },
    {
      value: 'word_number',
      label: t('mirrors.settings.strategyOptions.word_number'),
      description: t('mirrors.settings.strategyDescriptions.word_number'),
    },
    {
      value: 'prefix_word',
      label: t('mirrors.settings.strategyOptions.prefix_word'),
      description: t('mirrors.settings.strategyDescriptions.prefix_word'),
    },
  ];

  const tlsModeOptions: SelectOption[] = [
    {
      value: 'auto',
      label: t('mirrors.settings.tlsDefaultOptions.auto'),
      description: t('mirrors.settings.tlsDefaultDescriptions.auto'),
    },
    { value: 'acme_dns01', label: t('mirrors.tlsModes.acme_dns01') },
    { value: 'acme_alpn01', label: t('mirrors.tlsModes.acme_alpn01') },
    { value: 'custom_pem', label: t('mirrors.tlsModes.custom_pem') },
  ];

  const acmeProviderOptions: SelectOption[] = [
    { value: 'letsencrypt', label: t('mirrors.form.acmeProviderOptions.letsencrypt') },
    { value: 'letsencrypt_staging', label: t('mirrors.form.acmeProviderOptions.letsencrypt_staging') },
  ];

  const prefixError =
    state.validationErrors.subdomain_prefix === 'prefixRequired'
      ? t('mirrors.settings.validation.prefixRequired')
      : state.validationErrors.subdomain_prefix === 'invalidPrefix'
        ? t('mirrors.settings.validation.invalidPrefix')
        : undefined;

  const emailError =
    state.validationErrors.default_acme_email === 'invalidEmail'
      ? t('mirrors.form.validation.acmeEmailInvalid')
      : undefined;

  const isCustomPem = state.form.default_tls_mode === 'custom_pem';
  const isAlpn = state.form.default_tls_mode === 'acme_alpn01';
  const hasCloudflareZone = state.form.zones.some(
    (z) => !z.provider_missing && z.provider_kind === 'cloudflare',
  );

  return (
    <form
      data-testid="settings-mirror-defaults-tab"
      className="flex flex-col gap-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (!canMutate) return;
        state.handleSave();
      }}
    >
      {state.apiError ? <InlineAlertBanner severity="error" message={state.apiError} /> : null}

      <BoundZonesSection
        canMutate={canMutate}
        zones={state.form.zones}
        dnsProviders={state.dnsProviders}
        pickerOpen={state.pickerOpen}
        onTogglePicker={state.setPickerOpen}
        selectedProviderId={state.selectedProviderId}
        onSelectProviderId={state.setSelectedProviderId}
        selectedProviderEntry={state.selectedProviderEntry}
        providerZones={state.providerZones}
        providerZonesLoading={state.providerZonesLoading}
        providerZonesError={state.providerZonesError}
        onRefetchProviderZones={state.refetchProviderZones}
        manualZoneName={state.manualZoneName}
        onManualZoneNameChange={state.setManualZoneName}
        manualZoneId={state.manualZoneId}
        onManualZoneIdChange={state.setManualZoneId}
        manualZoneError={state.manualZoneError}
        onBindProviderZone={state.bindProviderZone}
        onBindManualZone={state.bindManualZone}
        onSetDefaultZone={state.setDefaultZone}
        onRemoveZone={state.removeZone}
      />

      <section className="waygate-card flex flex-col gap-4 rounded-xl border border-line-hairline bg-surface p-4 sm:p-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex max-w-2xl flex-col gap-1">
            <h2 className="type-heading-display text-fg">{t('mirrors.settings.defaultsHeading')}</h2>
            <p className="type-body text-fg-secondary">{t('mirrors.settings.defaultsDescription')}</p>
          </div>
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <FormField
            id="mirror-defaults-strategy"
            label={t('mirrors.settings.strategyLabel')}
            helperText={t('mirrors.settings.strategyHelper')}
          >
            <Select
              id="mirror-defaults-strategy"
              disabled={!canMutate}
              value={state.form.subdomain_strategy}
              onValueChange={(next) => state.setStrategy(next as Schemas['MirrorSubdomainStrategy'])}
              options={strategyOptions}
            />
          </FormField>

          {state.form.subdomain_strategy === 'prefix_word' ? (
            <FormField
              id="mirror-defaults-prefix"
              label={t('mirrors.settings.prefixLabel')}
              helperText={t('mirrors.settings.prefixHelper')}
              error={prefixError}
              required
            >
              <TextInput
                id="mirror-defaults-prefix"
                disabled={!canMutate}
                value={state.form.subdomain_prefix}
                onChange={(e) => state.setPrefix(e.target.value)}
                placeholder="cdn"
                monospace
                hasError={Boolean(prefixError)}
              />
            </FormField>
          ) : (
            <div className="flex flex-col justify-end gap-1.5">
              <span className="type-table text-fg">{t('mirrors.settings.previewLabel')}</span>
              <div className="flex h-11 items-center justify-between gap-2 rounded-md border border-line-hairline bg-input px-3 md:h-10">
                <span
                  translate="no"
                  data-testid="mirror-subdomain-preview"
                  className="type-mono-sm truncate text-fg"
                >
                  https://{state.previewDomain}
                </span>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={!canMutate}
                  aria-label={t('mirrors.form.regenerateSubdomain')}
                  title={t('mirrors.form.regenerateSubdomain')}
                  onClick={state.regeneratePreview}
                >
                  <Refresh size={13} />
                </Button>
              </div>
              <span className="type-meta text-fg-secondary">{t('mirrors.settings.previewHelper')}</span>
            </div>
          )}

          {state.form.subdomain_strategy === 'prefix_word' ? (
            <div className="flex items-center justify-between gap-2 rounded-md border border-line-hairline bg-input px-3 py-2 md:col-span-2">
              <span className="type-meta text-fg-secondary">{t('mirrors.settings.previewLabel')}:</span>
              <div className="flex items-center gap-2">
                <span translate="no" data-testid="mirror-subdomain-preview" className="type-mono-sm text-fg">
                  https://{state.previewDomain}
                </span>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={!canMutate}
                  aria-label={t('mirrors.form.regenerateSubdomain')}
                  onClick={state.regeneratePreview}
                >
                  <Refresh size={13} />
                </Button>
              </div>
            </div>
          ) : null}

          <FormField
            id="mirror-defaults-tls-mode"
            label={t('mirrors.settings.defaultTlsLabel')}
            helperText={t('mirrors.settings.defaultTlsHelper')}
          >
            <Select
              id="mirror-defaults-tls-mode"
              disabled={!canMutate}
              value={state.form.default_tls_mode}
              onValueChange={(next) => state.setDefaultTlsMode(next as Schemas['MirrorDefaultTLSMode'])}
              options={tlsModeOptions}
            />
          </FormField>

          {!isCustomPem ? (
            <FormField id="mirror-defaults-acme-provider" label={t('mirrors.form.acmeProviderLabel')}>
              <Select
                id="mirror-defaults-acme-provider"
                disabled={!canMutate}
                value={state.form.default_acme_provider}
                onValueChange={(next) => state.setDefaultAcmeProvider(next as Schemas['MirrorACMEProvider'])}
                options={acmeProviderOptions}
              />
            </FormField>
          ) : null}

          {!isCustomPem ? (
            <FormField
              id="mirror-defaults-acme-email"
              label={t('mirrors.form.acmeEmailLabel')}
              helperText={t('mirrors.form.acmeEmailHelper')}
              error={emailError}
              className="md:col-span-2"
            >
              <TextInput
                id="mirror-defaults-acme-email"
                type="email"
                disabled={!canMutate}
                value={state.form.default_acme_email}
                onChange={(e) => state.setDefaultAcmeEmail(e.target.value)}
                placeholder={t('mirrors.form.acmeEmailPlaceholder')}
                hasError={Boolean(emailError)}
              />
            </FormField>
          ) : null}
        </div>

        <div className="flex flex-col gap-3 rounded-lg border border-line-hairline bg-input p-3.5">
          <label
            className={`flex items-start gap-2.5 text-fg ${!canMutate ? 'cursor-not-allowed opacity-60' : 'cursor-pointer'}`}
          >
            <input
              id="mirror-defaults-auto-dns"
              type="checkbox"
              checked={state.form.default_auto_dns}
              disabled={!canMutate}
              onChange={(e) => state.setDefaultAutoDns(e.target.checked)}
              className="mt-0.5 size-4 accent-accent disabled:cursor-not-allowed"
            />
            <span className="flex flex-col gap-0.5">
              <span className="type-table">{t('mirrors.form.autoDnsLabel')}</span>
              <span className="type-meta text-fg-secondary">{t('mirrors.form.autoDnsHelper')}</span>
            </span>
          </label>

          {hasCloudflareZone ? (
            <label
              className={`flex items-start gap-2.5 ${
                !canMutate || !state.form.default_auto_dns || isAlpn
                  ? 'cursor-not-allowed opacity-60'
                  : 'cursor-pointer'
              } text-fg`}
            >
              <input
                id="mirror-defaults-dns-proxied"
                type="checkbox"
                checked={state.form.default_dns_proxied}
                disabled={!canMutate || !state.form.default_auto_dns || isAlpn}
                onChange={(e) => state.setDefaultDnsProxied(e.target.checked)}
                className="mt-0.5 size-4 accent-accent disabled:cursor-not-allowed"
              />
              <span className="flex flex-col gap-0.5">
                <span className="type-table">{t('mirrors.form.dnsProxiedLabel')}</span>
                <span className="type-meta text-fg-secondary">
                  {isAlpn
                    ? t('mirrors.form.dnsProxiedHelper')
                    : t('mirrors.settings.cloudflareProxyOnlyHint')}
                </span>
              </span>
            </label>
          ) : null}
        </div>

        {canMutate ? (
          <div className="flex flex-wrap items-center justify-end gap-2 border-t border-line-divider pt-4">
            {state.isDirty ? (
              <Button
                type="button"
                variant="secondary"
                size="md"
                disabled={state.isSaving}
                onClick={state.handleDiscard}
              >
                {t('settings.discardChanges')}
              </Button>
            ) : null}
            <Button
              type="submit"
              variant="primary"
              size="md"
              loading={state.isSaving}
              disabled={state.isSaving || !state.isDirty}
              data-testid="save-mirror-settings-button"
            >
              {t('mirrors.settings.saveButton')}
            </Button>
          </div>
        ) : null}
      </section>
    </form>
  );
}
