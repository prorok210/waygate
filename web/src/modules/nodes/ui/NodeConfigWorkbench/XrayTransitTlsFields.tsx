import { useState } from 'react';
import type {
  NodeDTO,
  ProviderDTO,
  ProviderZoneDTO,
  XrayTLSACMEChallenge,
  XrayTLSCertSource,
} from '@/api/types';
import { cn } from '@/common/cn';
import { parseOptionalUnsignedInt } from '@/common/numericInput';
import { FormField, InlineAlertBanner, SegmentedControl, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { composeFqdnForZone, findMatchingZoneForDomain, splitRecordNameForZone } from '../../model/dnsConfig';
import {
  XRAY_ALPN_OPTIONS,
  toggleAlpnList,
  updateTopConfigField,
  type XrayResolvedConfig,
} from '../../model/nodeCoreModel';
import { formatNodePortError } from '../../model/nodeNumericValidation';
import {
  isValidManagedTlsDomain,
  resolveDefaultManagedZone,
  resolveEffectiveManagedTlsDomain,
} from '../../model/tlsCertsModel';
import { UnsignedIntInput } from './NumericFieldInput';

export interface XrayTransitTlsFieldsProps {
  values: XrayResolvedConfig;
  node?: NodeDTO;
  dnsProvider?: Pick<ProviderDTO, 'id' | 'name' | 'kind'>;
  dnsZones?: readonly ProviderZoneDTO[];
  dnsZonesError?: string | null;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function XrayTransitTlsFields({
  values,
  node,
  dnsProvider,
  dnsZones = [],
  dnsZonesError,
  coreConfig,
  onChangeConfig,
}: XrayTransitTlsFieldsProps) {
  const { t } = useI18n();
  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));

  const isTls = values.transit_security_mode === 'tls';
  const isNone = values.transit_security_mode === 'none';
  const effectiveSource = values.transit_tls_cert_source;
  const effectiveChallenge: XrayTLSACMEChallenge =
    values.transit_tls_acme_challenge === 'tls_alpn01' ? 'tls_alpn01' : 'dns01';
  const effectiveDomain = resolveEffectiveManagedTlsDomain(values.transit_sni, node?.public_domain);
  const hasValidDomain = isValidManagedTlsDomain(effectiveDomain);
  const missingDnsProvider =
    isTls && effectiveSource === 'managed_acme' && effectiveChallenge === 'dns01' && !node?.dns_provider_id;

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
  const zoneDomainError = outsideOwnedZone
    ? t('cores.xrayForm.validationTransitTlsAcmeDomainOutsideZones')
    : undefined;

  const cdnPortErr =
    coreConfig.transit_cdn_port !== undefined && values.transit_cdn_port !== undefined
      ? formatNodePortError(values.transit_cdn_port, t)
      : undefined;

  return (
    <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-input/40 p-4">
      {isNone ? (
        <div className="flex flex-col gap-3" data-testid="xray-transit-none-fields">
          <InlineAlertBanner severity="info" message={t('cores.xrayForm.transitNoneNotice')} />
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField id="core-xray-transit-none-listen" label={t('cores.xrayForm.transitNoneListenAddr')}>
              <Select
                id="core-xray-transit-none-listen"
                value={values.transit_none_listen_addr}
                onChange={(e) => update('transit_none_listen_addr', e.target.value)}
              >
                <option value="127.0.0.1">127.0.0.1 (IPv4 loopback)</option>
                <option value="::1">::1 (IPv6 loopback)</option>
              </Select>
            </FormField>
            <FormField id="core-xray-transit-sni" label={t('cores.xrayForm.transitTlsSni')}>
              <TextInput
                id="core-xray-transit-sni"
                monospace
                placeholder={node?.public_domain || 'transit.example.com'}
                value={values.transit_sni}
                onChange={(e) => update('transit_sni', e.target.value)}
              />
            </FormField>
          </div>
        </div>
      ) : null}

      {isTls ? (
        <div className="flex flex-col gap-3" data-testid="xray-transit-tls-fields">
          <div className="grid grid-cols-1 items-start gap-3 sm:grid-cols-2">
            <FormField id="core-xray-transit-tls-source" label={t('cores.xrayForm.tlsCertSourceLabel')}>
              <div className="flex h-11 items-center md:h-9">
                <SegmentedControl<XrayTLSCertSource>
                  aria-label={t('cores.xrayForm.tlsCertSourceAria')}
                  size="sm"
                  className="w-fit"
                  value={effectiveSource}
                  onValueChange={(nextSource) => {
                    const next = {
                      ...coreConfig,
                      transit_tls_cert_source: nextSource,
                      ...(nextSource === 'managed_acme' && !coreConfig.transit_tls_acme_challenge
                        ? { transit_tls_acme_challenge: 'dns01' }
                        : {}),
                    };
                    onChangeConfig(next);
                  }}
                  options={[
                    { value: 'custom', label: t('cores.xrayForm.tlsCertSourceCustom') },
                    { value: 'managed_acme', label: t('cores.xrayForm.tlsCertSourceManagedAcme') },
                  ]}
                />
              </div>
            </FormField>

            {effectiveSource === 'custom' ? (
              <FormField id="core-xray-transit-sni" label={t('cores.xrayForm.transitTlsSni')}>
                <TextInput
                  id="core-xray-transit-sni"
                  monospace
                  placeholder={node?.public_domain || 'transit.example.com'}
                  value={values.transit_sni}
                  onChange={(e) => update('transit_sni', e.target.value)}
                />
              </FormField>
            ) : (
              <FormField
                id="core-xray-transit-acme-challenge"
                label={t('cores.xrayForm.tlsAcmeChallengeLabel')}
              >
                <Select
                  id="core-xray-transit-acme-challenge"
                  value={effectiveChallenge}
                  onChange={(e) =>
                    onChangeConfig({
                      ...coreConfig,
                      transit_tls_cert_source: 'managed_acme',
                      transit_tls_acme_challenge: e.target.value as XrayTLSACMEChallenge,
                    })
                  }
                >
                  <option value="dns01">{t('cores.xrayForm.tlsAcmeChallengeDns01')}</option>
                  <option value="tls_alpn01">{t('cores.xrayForm.tlsAcmeChallengeAlpn01')}</option>
                </Select>
              </FormField>
            )}
          </div>

          {effectiveSource === 'custom' ? (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <FormField
                id="core-xray-transit-tls-cert"
                label={t('cores.xrayForm.transitTlsCertFile')}
                required
              >
                <TextInput
                  id="core-xray-transit-tls-cert"
                  monospace
                  placeholder="/etc/ssl/waygate/fullchain.pem"
                  value={values.transit_tls_cert_file}
                  onChange={(e) => update('transit_tls_cert_file', e.target.value)}
                />
              </FormField>
              <FormField
                id="core-xray-transit-tls-key"
                label={t('cores.xrayForm.transitTlsKeyFile')}
                required
              >
                <TextInput
                  id="core-xray-transit-tls-key"
                  monospace
                  placeholder="/etc/ssl/waygate/privkey.pem"
                  value={values.transit_tls_key_file}
                  onChange={(e) => update('transit_tls_key_file', e.target.value)}
                />
              </FormField>
            </div>
          ) : (
            <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface/50 p-3">
              {showZonePicker && activeZone ? (
                <FormField
                  id="core-xray-transit-acme-subdomain"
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
                    data-testid="xray-transit-tls-acme-zone-picker"
                  >
                    <div className="flex min-w-0 flex-1 items-center gap-1.5">
                      <TextInput
                        id="core-xray-transit-acme-subdomain"
                        monospace
                        hasError={Boolean(zoneDomainError)}
                        placeholder="tr"
                        value={subdomainValue}
                        onChange={(e) => {
                          const nextSub = e.target.value;
                          setSubdomainDraft(nextSub);
                          update('transit_sni', composeFqdnForZone(nextSub, activeZone.name));
                        }}
                        className="min-w-0 flex-1"
                      />
                      <span
                        className="type-mono-sm hidden shrink-0 text-fg-muted sm:inline"
                        aria-hidden="true"
                      >
                        .
                      </span>
                    </div>
                    {dnsZones.length > 1 ? (
                      <div className="sm:w-52">
                        <Select
                          id="core-xray-transit-acme-zone"
                          aria-label={t('cores.xrayForm.tlsAcmeZoneSelectAria')}
                          value={activeZone.id}
                          onChange={(e) => {
                            const nextZ = dnsZones.find((z) => z.id === e.target.value);
                            if (!nextZ) return;
                            setSelectedZoneIdOverride(nextZ.id);
                            update('transit_sni', composeFqdnForZone(subdomainValue, nextZ.name));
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
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <FormField
                    id="core-xray-transit-sni"
                    label={t('cores.xrayForm.transitTlsSni')}
                    required={!isValidManagedTlsDomain(node?.public_domain ?? '')}
                  >
                    <TextInput
                      id="core-xray-transit-sni"
                      monospace
                      placeholder={node?.public_domain || 'transit.example.com'}
                      value={values.transit_sni}
                      onChange={(e) => update('transit_sni', e.target.value)}
                    />
                  </FormField>
                  <FormField
                    id="core-xray-transit-domain-preview"
                    label={t('cores.xrayForm.tlsAcmeDomainPreviewLabel')}
                  >
                    <div className="flex h-11 min-w-0 items-center rounded-md border border-line-hairline bg-surface px-3 md:h-9">
                      {hasValidDomain ? (
                        <span translate="no" className="type-mono-sm truncate text-fg">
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
      ) : null}

      <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-3 sm:grid-cols-3">
        <FormField
          id="core-xray-transit-cdn-host"
          label={t('cores.xrayForm.transitCdnHost')}
          helperText={t('cores.xrayForm.transitCdnHostHint')}
        >
          <TextInput
            id="core-xray-transit-cdn-host"
            monospace
            placeholder={t('cores.xrayForm.transitCdnHostPlaceholder')}
            value={values.transit_cdn_host}
            onChange={(e) => update('transit_cdn_host', e.target.value)}
          />
        </FormField>
        <FormField
          id="core-xray-transit-cdn-port"
          label={t('cores.xrayForm.transitCdnPort')}
          helperText={t('cores.xrayForm.transitCdnPortHint')}
          error={cdnPortErr}
        >
          <UnsignedIntInput
            id="core-xray-transit-cdn-port"
            allowClearToDefault
            maxLength={5}
            placeholder={isNone ? '443' : String(values.transit_port)}
            hasError={Boolean(cdnPortErr)}
            value={values.transit_cdn_port ? String(values.transit_cdn_port) : ''}
            onValueChange={(digits) => update('transit_cdn_port', parseOptionalUnsignedInt(digits))}
          />
        </FormField>
        <FormField id="core-xray-transit-alpn" label={t('cores.xrayForm.transitTlsAlpn')}>
          <div className="flex flex-wrap items-center gap-1.5 pt-1">
            {XRAY_ALPN_OPTIONS.map((token) => {
              const active = values.transit_alpn.includes(token);
              return (
                <button
                  key={token}
                  type="button"
                  onClick={() => {
                    const next = toggleAlpnList(values.transit_alpn, token);
                    update('transit_alpn', next.length > 0 ? next : undefined);
                  }}
                  className={cn(
                    'type-mono-sm cursor-pointer rounded-md border px-2.5 py-1 transition-colors',
                    active
                      ? 'border-accent-signal bg-accent-tint text-accent-signal'
                      : 'border-line-control bg-surface text-fg-secondary hover:text-fg',
                  )}
                >
                  {token}
                </button>
              );
            })}
          </div>
        </FormField>
      </div>
    </div>
  );
}
