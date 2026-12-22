import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { FormField, InlineAlertBanner, SegmentedControl, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { composeFqdnForZone, findMatchingZoneForDomain, splitRecordNameForZone } from '@/modules/nodes';
import {
  isValidManagedTlsDomain,
  normalizeTlsCertSource,
  resolveDefaultManagedZone,
  resolveEffectiveInboundTlsCertSource,
  resolveEffectiveManagedTlsDomain,
} from '../../model/tlsCertsModel';

export interface TlsCertSourceDraftFields {
  tls_cert_source: '' | Schemas['XrayTLSCertSource'];
  tls_acme_challenge: '' | Schemas['XrayTLSACMEChallenge'];
  tls_sni: string;
  tls_cert_file: string;
  tls_key_file: string;
}

export interface TlsCertSourceFieldErrors {
  tls_sni?: string;
  tls_cert_file?: string;
  tls_key_file?: string;
}

export interface XrayTlsCertSourceFieldsProps<T extends TlsCertSourceDraftFields> {
  idPrefix: string;
  isPrimary: boolean;
  draft: T;
  errors: TlsCertSourceFieldErrors;
  node?: Schemas['NodeDTO'];
  dnsProvider?: Pick<Schemas['ProviderDTO'], 'id' | 'name' | 'kind'>;
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
  dnsZonesError?: string | null;
  coreConfig: Record<string, unknown>;
  certPathPlaceholder?: string;
  keyPathPlaceholder?: string;
  testIdPrefix?: string;
  isUdpProtocol?: boolean;
  onChange: (updater: (prev: T) => T) => void;
}

export function XrayTlsCertSourceFields<T extends TlsCertSourceDraftFields>({
  idPrefix,
  isPrimary,
  draft,
  errors,
  node,
  dnsProvider,
  dnsZones = [],
  dnsZonesError,
  coreConfig,
  certPathPlaceholder,
  keyPathPlaceholder,
  testIdPrefix = 'xray-inbound-tls-acme',
  isUdpProtocol = false,
  onChange,
}: XrayTlsCertSourceFieldsProps<T>) {
  const { t } = useI18n();

  const parentSource = normalizeTlsCertSource(coreConfig.tls_cert_source);
  const effectiveSource: Schemas['XrayTLSCertSource'] = isPrimary
    ? draft.tls_cert_source === 'managed_acme'
      ? 'managed_acme'
      : 'custom'
    : resolveEffectiveInboundTlsCertSource({
        inboundSource: draft.tls_cert_source,
        inboundCertFile: draft.tls_cert_file,
        inboundKeyFile: draft.tls_key_file,
        parentSource,
      });

  const inheritedCert =
    !isPrimary && parentSource !== 'managed_acme' && typeof coreConfig.tls_cert_file === 'string'
      ? coreConfig.tls_cert_file.trim()
      : '';
  const inheritedKey =
    !isPrimary && parentSource !== 'managed_acme' && typeof coreConfig.tls_key_file === 'string'
      ? coreConfig.tls_key_file.trim()
      : '';

  const effectiveDomain = resolveEffectiveManagedTlsDomain(draft.tls_sni, node?.public_domain);
  const hasValidDomain = isValidManagedTlsDomain(effectiveDomain);
  const effectiveChallenge: Schemas['XrayTLSACMEChallenge'] =
    draft.tls_acme_challenge === 'tls_alpn01' ? 'tls_alpn01' : 'dns01';
  const missingDnsProvider =
    effectiveSource === 'managed_acme' && effectiveChallenge === 'dns01' && !node?.dns_provider_id;

  const matchedZone =
    dnsZones.length > 0 && effectiveDomain ? findMatchingZoneForDomain(effectiveDomain, dnsZones) : null;
  const defaultZone = resolveDefaultManagedZone({ domain: effectiveDomain, node, dnsZones });
  const [selectedZoneIdOverride, setSelectedZoneIdOverride] = useState<string>('');
  const activeZone =
    matchedZone ??
    (selectedZoneIdOverride ? dnsZones.find((z) => z.id === selectedZoneIdOverride) : undefined) ??
    defaultZone;
  const showZonePicker =
    effectiveChallenge === 'dns01' && Boolean(node?.dns_provider_id) && activeZone !== null;
  const derivedSubdomain =
    activeZone && matchedZone ? splitRecordNameForZone(effectiveDomain, matchedZone.name).subdomain : '';
  const [subdomainDraft, setSubdomainDraft] = useState<string | null>(null);
  const syncKey = `${activeZone?.id ?? ''}::${effectiveDomain}`;
  const [prevSyncKey, setPrevSyncKey] = useState(syncKey);
  if (syncKey !== prevSyncKey) {
    setPrevSyncKey(syncKey);
    const draftComposed =
      subdomainDraft !== null && activeZone ? composeFqdnForZone(subdomainDraft, activeZone.name) : null;
    if (draftComposed === null || draftComposed !== effectiveDomain) {
      setSubdomainDraft(null);
    }
  }
  const subdomainValue = subdomainDraft ?? derivedSubdomain;
  const outsideOwnedZone = Boolean(showZonePicker && effectiveDomain && !matchedZone);
  const zoneDomainError =
    errors.tls_sni ||
    (outsideOwnedZone ? t('cores.xrayForm.validationTlsAcmeDomainOutsideZones') : undefined);
  const manualSniHint =
    effectiveChallenge === 'tls_alpn01'
      ? t('cores.xrayForm.tlsAcmeAlpnSniHint')
      : node?.dns_provider_id
        ? t('cores.xrayForm.tlsAcmeManualSniHint')
        : t('cores.xrayForm.tlsAcmeNoDnsProviderSniHint');

  return (
    <div className="flex flex-col gap-3">
      <div className="grid grid-cols-1 items-start gap-3 sm:grid-cols-2">
        <FormField id={`${idPrefix}-tls-cert-source`} label={t('cores.xrayForm.tlsCertSourceLabel')}>
          <div className="flex h-11 items-center md:h-9">
            <SegmentedControl<Schemas['XrayTLSCertSource']>
              aria-label={t('cores.xrayForm.tlsCertSourceAria')}
              size="sm"
              className="w-fit"
              value={effectiveSource}
              onValueChange={(nextSource) =>
                onChange((prev) => ({
                  ...prev,
                  tls_cert_source: nextSource,
                  ...(nextSource === 'managed_acme' && !prev.tls_acme_challenge
                    ? { tls_acme_challenge: 'dns01' }
                    : {}),
                }))
              }
              options={[
                { value: 'custom', label: t('cores.xrayForm.tlsCertSourceCustom') },
                { value: 'managed_acme', label: t('cores.xrayForm.tlsCertSourceManagedAcme') },
              ]}
            />
          </div>
        </FormField>

        {effectiveSource === 'custom' ? (
          <FormField id={`${idPrefix}-tls-sni`} label={t('cores.xrayForm.tlsSni')} error={errors.tls_sni}>
            <TextInput
              id={`${idPrefix}-tls-sni`}
              monospace
              hasError={Boolean(errors.tls_sni)}
              placeholder={node?.public_domain || t('cores.xrayForm.tlsSniPlaceholder')}
              value={draft.tls_sni}
              onChange={(e) => onChange((p) => ({ ...p, tls_sni: e.target.value }))}
            />
          </FormField>
        ) : (
          <FormField id={`${idPrefix}-tls-acme-challenge`} label={t('cores.xrayForm.tlsAcmeChallengeLabel')}>
            <Select
              id={`${idPrefix}-tls-acme-challenge`}
              value={effectiveChallenge}
              onChange={(e) =>
                onChange((prev) => ({
                  ...prev,
                  tls_cert_source: 'managed_acme',
                  tls_acme_challenge: e.target.value as Schemas['XrayTLSACMEChallenge'],
                }))
              }
            >
              <option value="dns01">{t('cores.xrayForm.tlsAcmeChallengeDns01')}</option>
              <option value="tls_alpn01">{t('cores.xrayForm.tlsAcmeChallengeAlpn01')}</option>
            </Select>
          </FormField>
        )}
      </div>

      {effectiveSource === 'custom' ? (
        <div className="flex flex-col gap-1.5">
          <div className="grid grid-cols-1 items-start gap-3 sm:grid-cols-2">
            <FormField
              id={`${idPrefix}-tls-cert`}
              label={t('cores.xrayForm.tlsCertFile')}
              required={isPrimary || !inheritedCert}
              error={errors.tls_cert_file}
            >
              <TextInput
                id={`${idPrefix}-tls-cert`}
                monospace
                hasError={Boolean(errors.tls_cert_file)}
                placeholder={
                  inheritedCert || certPathPlaceholder || t('cores.xrayForm.tlsCertFilePlaceholder')
                }
                value={draft.tls_cert_file}
                onChange={(e) => onChange((p) => ({ ...p, tls_cert_file: e.target.value }))}
              />
            </FormField>

            <FormField
              id={`${idPrefix}-tls-key`}
              label={t('cores.xrayForm.tlsKeyFile')}
              required={isPrimary || !inheritedKey}
              error={errors.tls_key_file}
            >
              <TextInput
                id={`${idPrefix}-tls-key`}
                monospace
                hasError={Boolean(errors.tls_key_file)}
                placeholder={inheritedKey || keyPathPlaceholder || t('cores.xrayForm.tlsKeyFilePlaceholder')}
                value={draft.tls_key_file}
                onChange={(e) => onChange((p) => ({ ...p, tls_key_file: e.target.value }))}
              />
            </FormField>
          </div>
          <p className="type-meta text-fg-muted">{t('cores.xrayForm.tlsPathsHint')}</p>
        </div>
      ) : (
        <div
          className="flex flex-col gap-3 rounded-md border border-line-hairline bg-input/40 p-3"
          data-testid={`${testIdPrefix}-challenge`}
        >
          {showZonePicker && activeZone ? (
            <FormField
              id={`${idPrefix}-tls-acme-subdomain`}
              label={t('cores.xrayForm.tlsAcmeDomainPickerLabel')}
              required
              error={zoneDomainError}
              helperText={
                effectiveDomain && matchedZone
                  ? t('cores.xrayForm.tlsAcmeDomainFqdnHint', { domain: effectiveDomain })
                  : t('cores.xrayForm.tlsAcmeManualSniHint')
              }
            >
              <div
                className="flex min-w-0 flex-col gap-2 sm:flex-row sm:items-center"
                data-testid={`${testIdPrefix}-zone-picker`}
              >
                <div className="flex min-w-0 flex-1 items-center gap-1.5">
                  <TextInput
                    id={`${idPrefix}-tls-acme-subdomain`}
                    monospace
                    hasError={Boolean(zoneDomainError)}
                    placeholder="@"
                    value={subdomainValue}
                    onChange={(e) => {
                      const nextSub = e.target.value;
                      setSubdomainDraft(nextSub);
                      const nextFqdn = composeFqdnForZone(nextSub, activeZone.name);
                      onChange((p) => ({ ...p, tls_sni: nextFqdn }));
                    }}
                    className="min-w-0 flex-1"
                  />
                  <span className="type-mono-sm hidden shrink-0 text-fg-muted sm:inline" aria-hidden="true">
                    .
                  </span>
                </div>

                {dnsZones.length > 1 ? (
                  <div className="sm:w-52">
                    <Select
                      id={`${idPrefix}-tls-acme-zone`}
                      aria-label={t('cores.xrayForm.tlsAcmeZoneSelectAria')}
                      value={activeZone.id}
                      onChange={(e) => {
                        const nextZ = dnsZones.find((z) => z.id === e.target.value);
                        if (!nextZ) return;
                        setSelectedZoneIdOverride(nextZ.id);
                        const nextFqdn = composeFqdnForZone(subdomainValue, nextZ.name);
                        onChange((p) => ({ ...p, tls_sni: nextFqdn }));
                      }}
                    >
                      {dnsZones.map((zone) => (
                        <option key={zone.id} value={zone.id}>
                          {zone.name}
                        </option>
                      ))}
                    </Select>
                  </div>
                ) : (
                  <div className="flex h-11 shrink-0 items-center rounded-md border border-line-hairline bg-surface px-3 md:h-9">
                    <span translate="no" className="type-mono-sm text-fg">
                      {activeZone.name}
                    </span>
                  </div>
                )}
              </div>
            </FormField>
          ) : (
            <div className="grid grid-cols-1 items-start gap-3 sm:grid-cols-2">
              <FormField
                id={`${idPrefix}-tls-sni`}
                label={t('cores.xrayForm.tlsSni')}
                required={!isValidManagedTlsDomain(node?.public_domain ?? '')}
                helperText={manualSniHint}
                error={errors.tls_sni}
              >
                <TextInput
                  id={`${idPrefix}-tls-sni`}
                  monospace
                  hasError={Boolean(errors.tls_sni)}
                  placeholder={node?.public_domain || t('cores.xrayForm.tlsSniPlaceholder')}
                  value={draft.tls_sni}
                  onChange={(e) => onChange((p) => ({ ...p, tls_sni: e.target.value }))}
                />
              </FormField>

              <FormField
                id={`${idPrefix}-tls-domain-preview`}
                label={t('cores.xrayForm.tlsAcmeDomainPreviewLabel')}
                helperText={t('cores.xrayForm.tlsAcmeDomainPreviewHint')}
              >
                <div
                  id={`${idPrefix}-tls-domain-preview`}
                  className="flex h-11 min-w-0 items-center rounded-md border border-line-hairline bg-surface px-3 md:h-9"
                >
                  {hasValidDomain ? (
                    <span translate="no" className="type-mono-sm truncate text-fg" title={effectiveDomain}>
                      {effectiveDomain}
                    </span>
                  ) : (
                    <span className="type-meta truncate text-warn">
                      {t('cores.xrayForm.tlsAcmeDomainMissingShort')}
                    </span>
                  )}
                </div>
              </FormField>
            </div>
          )}

          <p className="type-meta text-fg-muted">{t('cores.xrayForm.tlsAcmeManagedHint')}</p>

          {effectiveChallenge === 'tls_alpn01' ? (
            <InlineAlertBanner
              severity="info"
              message={t(
                isUdpProtocol
                  ? 'cores.xrayForm.tlsAcmeUdpAlpnNotice'
                  : 'cores.xrayForm.tlsAcmeAlpnPort443Notice',
              )}
            />
          ) : null}

          {missingDnsProvider ? (
            <InlineAlertBanner
              severity="warning"
              message={t('cores.xrayForm.tlsAcmeMissingDnsProviderWarn')}
            />
          ) : null}

          {effectiveChallenge === 'dns01' && node?.dns_provider_id && dnsZonesError ? (
            <InlineAlertBanner
              severity="warning"
              message={t('cores.xrayForm.tlsAcmeZonesLoadWarn', {
                error: dnsZonesError,
                provider: dnsProvider?.name || dnsProvider?.kind || 'DNS',
              })}
            />
          ) : null}
        </div>
      )}
    </div>
  );
}
