import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import {
  Button,
  FormField,
  InlineAlertBanner,
  Pill,
  Refresh,
  Select,
  type SelectOption,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import type { MirrorRecordDTO } from '../api/mirrors.queries';
import {
  type MirrorFormErrors,
  type MirrorFormField,
  type MirrorFormValues,
  isACMETLSMode,
} from '../model/mirrorValidation';

export interface DnsProviderChoice {
  provider: Schemas['ProviderDTO'];
  canManageTxt: boolean;
}

export interface MirrorFormACMESectionProps {
  values: MirrorFormValues;
  fieldErrors: MirrorFormErrors;
  updateField: <K extends keyof MirrorFormValues>(field: K, value: MirrorFormValues[K]) => void;
  dnsProviders: readonly DnsProviderChoice[];
  editingMirror: MirrorRecordDTO | null;
  onRenew?: (mirror: MirrorRecordDTO) => void;
  renewBusy?: boolean;
}

export function MirrorFormACMESection({
  values,
  fieldErrors,
  updateField,
  dnsProviders,
  editingMirror,
  onRenew,
  renewBusy = false,
}: MirrorFormACMESectionProps) {
  const { t } = useI18n();
  const isAcme = isACMETLSMode(values.tls_mode);
  const isAlpn = values.tls_mode === 'acme_alpn01';
  const isZoneBound = values.domain_mode === 'zone' && Boolean(values.dns_zone_name);
  const requiresDnsProvider = values.tls_mode === 'acme_dns01' || values.auto_dns;
  const boundProvider = dnsProviders.find((entry) => String(entry.provider.id) === values.dns_provider_id);
  const isCloudflareProvider = boundProvider?.provider.kind === 'cloudflare';
  const canRenewEditing = Boolean(editingMirror && isACMETLSMode(editingMirror.tls_mode) && onRenew);

  const acmeProviderOptions: SelectOption[] = [
    { value: 'letsencrypt', label: t('mirrors.form.acmeProviderOptions.letsencrypt') },
    { value: 'letsencrypt_staging', label: t('mirrors.form.acmeProviderOptions.letsencrypt_staging') },
  ];

  const dnsProviderOptions: SelectOption[] = [
    { value: '', label: t('mirrors.form.dnsProviderNone') },
    ...dnsProviders.map(({ provider, canManageTxt }) => ({
      value: String(provider.id),
      label: provider.name,
      description: `${provider.kind} · ${
        canManageTxt ? t('mirrors.form.dnsProviderTxtTag') : t('mirrors.form.dnsProviderNoTxtTag')
      }`,
    })),
  ];

  return (
    <div className="flex flex-col gap-3">
      {editingMirror?.acme_last_error ? (
        <InlineAlertBanner
          severity="error"
          message={t('mirrors.form.acmeLastErrorBanner', { error: editingMirror.acme_last_error })}
          action={
            canRenewEditing && editingMirror && onRenew
              ? { label: t('mirrors.actions.renewTls'), onClick: () => onRenew(editingMirror) }
              : undefined
          }
        />
      ) : null}

      {isAcme ? (
        <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-input p-3">
          <div className="flex flex-col gap-3">
            <FormField id="mirror-acme-provider" label={t('mirrors.form.acmeProviderLabel')}>
              <Select
                id="mirror-acme-provider"
                value={values.acme_provider}
                onValueChange={(next) => updateField('acme_provider', next as Schemas['MirrorACMEProvider'])}
                options={acmeProviderOptions}
              />
            </FormField>

            <FormField
              id="mirror-acme-email"
              label={t('mirrors.form.acmeEmailLabel')}
              helperText={t('mirrors.form.acmeEmailHelper')}
              error={fieldErrors['acme_email' satisfies MirrorFormField]}
            >
              <TextInput
                id="mirror-acme-email"
                name="acme_email"
                type="email"
                value={values.acme_email}
                onChange={(e) => updateField('acme_email', e.target.value)}
                placeholder={t('mirrors.form.acmeEmailPlaceholder')}
                hasError={Boolean(fieldErrors.acme_email)}
              />
            </FormField>
          </div>

          {isAlpn ? <InlineAlertBanner severity="info" message={t('mirrors.form.acmeAlpnHint')} /> : null}

          {canRenewEditing && editingMirror && !editingMirror.acme_last_error && onRenew ? (
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-line-divider pt-2.5">
              <span className="type-meta text-fg-secondary">{t('mirrors.form.autoRenewNote')}</span>
              <Button
                type="button"
                variant="secondary"
                size="sm"
                leftIcon={<Refresh size={12} />}
                loading={renewBusy}
                disabled={!editingMirror.enabled || renewBusy}
                onClick={() => onRenew(editingMirror)}
                data-testid="mirror-drawer-renew-tls"
              >
                {t('mirrors.actions.renewTls')}
              </Button>
            </div>
          ) : null}
        </div>
      ) : null}

      <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-input p-3">
        {values.tls_mode !== 'custom_pem' || (isZoneBound && boundProvider) ? (
          <div className="flex flex-wrap items-center justify-between gap-2">
            {values.tls_mode !== 'custom_pem' ? (
              <span className="type-label text-fg">{t('mirrors.form.dnsSectionTitle')}</span>
            ) : null}
            {isZoneBound && boundProvider ? (
              <Pill size="sm" className="border-line-hairline bg-muted-tint text-fg-secondary">
                {`${boundProvider.provider.name} · ${boundProvider.provider.kind}`}
              </Pill>
            ) : null}
          </div>
        ) : null}

        {isZoneBound ? null : (
          <>
            {dnsProviders.length === 0 && requiresDnsProvider ? (
              <div className="flex flex-col gap-1.5">
                <InlineAlertBanner severity="warning" message={t('mirrors.form.noDnsProvidersHint')} />
                <Link
                  to="/settings"
                  search={{ tab: 'dns' }}
                  className="type-meta w-fit text-accent-signal hover:underline"
                >
                  {t('mirrors.form.manageProvidersLink')}
                </Link>
              </div>
            ) : null}

            <FormField
              id="mirror-dns-provider"
              label={t('mirrors.form.dnsProviderLabel')}
              required={requiresDnsProvider}
              error={fieldErrors['dns_provider_id' satisfies MirrorFormField]}
            >
              <Select
                id="mirror-dns-provider"
                value={values.dns_provider_id}
                onValueChange={(next) => {
                  updateField('dns_provider_id', next);
                  const nextProv = dnsProviders.find((e) => String(e.provider.id) === next);
                  if (nextProv?.provider.kind !== 'cloudflare') {
                    updateField('dns_proxied', false);
                  }
                }}
                options={dnsProviderOptions}
                placeholder={t('mirrors.form.dnsProviderPlaceholder')}
                hasError={Boolean(fieldErrors.dns_provider_id)}
              />
            </FormField>
          </>
        )}

        <label className="flex cursor-pointer items-start gap-2.5 text-fg">
          <input
            id="mirror-auto-dns"
            type="checkbox"
            checked={values.auto_dns}
            onChange={(e) => updateField('auto_dns', e.target.checked)}
            className="mt-0.5 size-4 accent-accent"
            data-testid="mirror-auto-dns-checkbox"
          />
          <span className="flex flex-col gap-0.5">
            <span className="type-table">{t('mirrors.form.autoDnsLabel')}</span>
            <span className="type-meta text-fg-secondary">{t('mirrors.form.autoDnsHelper')}</span>
          </span>
        </label>

        {isCloudflareProvider ? (
          <label
            className={`flex items-start gap-2.5 ${
              !values.auto_dns || isAlpn ? 'cursor-not-allowed opacity-60' : 'cursor-pointer'
            } text-fg`}
          >
            <input
              id="mirror-dns-proxied"
              type="checkbox"
              checked={values.dns_proxied}
              disabled={!values.auto_dns || isAlpn}
              onChange={(e) => updateField('dns_proxied', e.target.checked)}
              className="mt-0.5 size-4 accent-accent"
              data-testid="mirror-dns-proxied-checkbox"
            />
            <span className="flex flex-col gap-0.5">
              <span className="type-table">{t('mirrors.form.dnsProxiedLabel')}</span>
              {isAlpn ? (
                <span className="type-meta text-fg-secondary">{t('mirrors.form.dnsProxiedHelper')}</span>
              ) : null}
            </span>
          </label>
        ) : null}
      </div>
    </div>
  );
}
