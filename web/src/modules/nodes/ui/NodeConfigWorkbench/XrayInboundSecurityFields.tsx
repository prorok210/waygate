import { useState } from 'react';
import type { NodeDTO, XraySecurityMode } from '@/api/types';
import { cn } from '@/common/cn';
import { FormField, InlineAlertBanner, SegmentedControl, Select, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { InboundFieldErrors, XrayClientInboundDraft } from '../../model/clientInboundsModel';
import {
  XRAY_ALPN_OPTIONS,
  parseShortIdsInput,
  toggleAlpnList,
  type XrayAlpnToken,
} from '../../model/nodeCoreModel';
import { UnsignedIntInput } from './NumericFieldInput';
import { XrayInboundSplitFields } from './XrayInboundSplitFields';

export interface XrayInboundSecurityFieldsProps {
  idPrefix: string;
  isPrimary?: boolean;
  draft: XrayClientInboundDraft;
  errors: InboundFieldErrors;
  node?: NodeDTO;
  nodes?: readonly NodeDTO[];
  coreConfig: Record<string, unknown>;
  onChange: (updater: (prev: XrayClientInboundDraft) => XrayClientInboundDraft) => void;
}

export function XrayInboundSecurityFields({
  idPrefix,
  isPrimary = false,
  draft,
  errors,
  node,
  nodes = [],
  coreConfig,
  onChange,
}: XrayInboundSecurityFieldsProps) {
  const { t } = useI18n();
  const [shortIdsRaw, setShortIdsRaw] = useState<string | null>(null);
  const shortIdsDisplay = shortIdsRaw ?? draft.short_ids.join(', ');

  const inheritedCert =
    !isPrimary && typeof coreConfig.tls_cert_file === 'string' ? coreConfig.tls_cert_file.trim() : '';
  const inheritedKey =
    !isPrimary && typeof coreConfig.tls_key_file === 'string' ? coreConfig.tls_key_file.trim() : '';
  const inheritedSni =
    (typeof coreConfig.reality_sni === 'string' && coreConfig.reality_sni.trim()) ||
    node?.reality_sni ||
    'cdn.example.com';

  const handleToggleAlpn = (token: XrayAlpnToken) => {
    onChange((prev) => ({ ...prev, tls_alpn: toggleAlpnList(prev.tls_alpn, token) }));
  };

  const showSplitDetails = draft.transport === 'xhttp' || draft.xhttp_download.enabled;
  const missingNoneExternalHost =
    draft.security_mode === 'none' && !draft.cdn_host.trim() && !(node?.public_domain ?? '').trim();
  const hasTlsAdvancedValues =
    draft.security_mode === 'tls' &&
    Boolean(
      draft.cdn_host.trim() ||
      draft.cdn_port.trim() ||
      draft.tls_alpn.length > 0 ||
      draft.tls_reject_unknown_sni,
    );

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-1.5">
        <span className="type-table text-fg">{t('cores.xrayForm.securityModeLabel')}</span>
        <SegmentedControl<XraySecurityMode>
          aria-label={t('cores.xrayForm.securityModeAria')}
          size="md"
          className="w-fit"
          value={draft.security_mode}
          onValueChange={(mode) =>
            onChange((prev) => ({
              ...prev,
              security_mode: mode,
              behind_sni_mux: mode === 'none' ? false : prev.behind_sni_mux,
            }))
          }
          options={[
            { value: 'reality', label: t('cores.xrayForm.securityModeReality') },
            { value: 'tls', label: t('cores.xrayForm.securityModeTls') },
            { value: 'none', label: t('cores.xrayForm.securityModeNone') },
          ]}
        />
      </div>

      {draft.security_mode === 'reality' ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField
            id={`${idPrefix}-reality-sni`}
            label={t('cores.xrayForm.realitySni')}
            helperText={
              isPrimary
                ? t('cores.xrayForm.inboundsPrimarySniSharedHint')
                : t('cores.xrayForm.inboundsInheritNodeHint')
            }
          >
            <TextInput
              id={`${idPrefix}-reality-sni`}
              monospace
              placeholder={inheritedSni}
              value={draft.reality_sni}
              onChange={(e) => onChange((p) => ({ ...p, reality_sni: e.target.value }))}
            />
          </FormField>

          <FormField id={`${idPrefix}-reality-mode`} label={t('cores.xrayForm.realityMode')}>
            <Select
              id={`${idPrefix}-reality-mode`}
              value={isPrimary ? draft.reality_mode || 'self_steal' : draft.reality_mode}
              onChange={(e) =>
                onChange((p) => ({
                  ...p,
                  reality_mode: e.target.value as '' | 'self_steal' | 'external',
                }))
              }
            >
              {!isPrimary ? <option value="">{t('nodes.coreTab.defaultValue')}</option> : null}
              <option value="self_steal">{t('cores.xrayForm.realitySelfSteal')}</option>
              <option value="external">{t('cores.xrayForm.realityExternal')}</option>
            </Select>
          </FormField>
        </div>
      ) : null}

      {draft.security_mode === 'tls' ? (
        <div className="flex flex-col gap-3">
          <div className="flex flex-col gap-1.5">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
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
                  placeholder={inheritedCert || t('cores.xrayForm.tlsCertFilePlaceholder')}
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
                  placeholder={inheritedKey || t('cores.xrayForm.tlsKeyFilePlaceholder')}
                  value={draft.tls_key_file}
                  onChange={(e) => onChange((p) => ({ ...p, tls_key_file: e.target.value }))}
                />
              </FormField>
            </div>
            <p className="type-meta text-fg-muted">{t('cores.xrayForm.tlsPathsHint')}</p>
          </div>

          <FormField id={`${idPrefix}-tls-sni`} label={t('cores.xrayForm.tlsSni')}>
            <TextInput
              id={`${idPrefix}-tls-sni`}
              monospace
              placeholder={node?.public_domain || t('cores.xrayForm.tlsSniPlaceholder')}
              value={draft.tls_sni}
              onChange={(e) => onChange((p) => ({ ...p, tls_sni: e.target.value }))}
            />
          </FormField>
        </div>
      ) : null}

      {draft.security_mode === 'none' ? (
        <div className="flex flex-col gap-3">
          <InlineAlertBanner
            severity="info"
            code={t('cores.xrayForm.noneLoopbackBannerTitle')}
            message={t('cores.xrayForm.noneLoopbackBannerBody')}
          />

          {missingNoneExternalHost ? (
            <InlineAlertBanner severity="warning" message={t('cores.xrayForm.noneExternalHostMissingWarn')} />
          ) : null}

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField id={`${idPrefix}-none-listen`} label={t('cores.xrayForm.noneListenAddr')}>
              <Select
                id={`${idPrefix}-none-listen`}
                value={draft.none_listen_addr}
                onChange={(e) =>
                  onChange((p) => ({
                    ...p,
                    none_listen_addr: e.target.value === '::1' ? '::1' : '127.0.0.1',
                  }))
                }
              >
                <option value="127.0.0.1">{t('cores.xrayForm.noneListenIpv4')}</option>
                <option value="::1">{t('cores.xrayForm.noneListenIpv6')}</option>
              </Select>
            </FormField>

            <FormField id={`${idPrefix}-none-cdn-host`} label={t('cores.xrayForm.cdnHost')}>
              <TextInput
                id={`${idPrefix}-none-cdn-host`}
                monospace
                placeholder={node?.public_domain || t('cores.xrayForm.cdnHostPlaceholder')}
                value={draft.cdn_host}
                onChange={(e) => onChange((p) => ({ ...p, cdn_host: e.target.value }))}
              />
            </FormField>

            <FormField
              id={`${idPrefix}-none-cdn-port`}
              label={t('cores.xrayForm.cdnPort')}
              error={errors.cdn_port}
            >
              <UnsignedIntInput
                id={`${idPrefix}-none-cdn-port`}
                maxLength={5}
                hasError={Boolean(errors.cdn_port)}
                placeholder="443"
                value={draft.cdn_port}
                onValueChange={(cdn_port) => onChange((p) => ({ ...p, cdn_port }))}
              />
            </FormField>
          </div>
        </div>
      ) : null}

      <details
        data-testid="xray-inbound-advanced-security"
        open={hasTlsAdvancedValues || Boolean(errors.cover_tls_port || errors.cdn_port) || undefined}
        className="rounded-md border border-line-divider bg-input/40 px-3.5 py-2.5"
      >
        <summary className="type-meta cursor-pointer font-medium text-fg-secondary select-none">
          {t('cores.xrayForm.inboundsAdvancedSecuritySummary')}
        </summary>
        <div className="mt-3 flex flex-col gap-3 border-t border-line-divider pt-3">
          {draft.security_mode === 'reality' ? (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <FormField id={`${idPrefix}-reality-dest`} label={t('cores.xrayForm.realityDest')}>
                <TextInput
                  id={`${idPrefix}-reality-dest`}
                  monospace
                  placeholder="127.0.0.1:9443"
                  value={draft.reality_dest}
                  onChange={(e) => onChange((p) => ({ ...p, reality_dest: e.target.value }))}
                />
              </FormField>

              {!isPrimary ? (
                <FormField
                  id={`${idPrefix}-cover-port`}
                  label={t('cores.xrayForm.coverTlsPort')}
                  error={errors.cover_tls_port}
                >
                  <UnsignedIntInput
                    id={`${idPrefix}-cover-port`}
                    maxLength={5}
                    hasError={Boolean(errors.cover_tls_port)}
                    placeholder="9443"
                    value={draft.cover_tls_port}
                    onValueChange={(cover_tls_port) => onChange((p) => ({ ...p, cover_tls_port }))}
                  />
                </FormField>
              ) : null}

              <FormField id={`${idPrefix}-short-ids`} label={t('cores.xrayForm.shortIds')}>
                <TextInput
                  id={`${idPrefix}-short-ids`}
                  monospace
                  placeholder="01020304"
                  value={shortIdsDisplay}
                  onChange={(e) => {
                    setShortIdsRaw(e.target.value);
                    onChange((p) => ({ ...p, short_ids: parseShortIdsInput(e.target.value) }));
                  }}
                  onBlur={() => setShortIdsRaw(null)}
                />
              </FormField>

              <FormField id={`${idPrefix}-spider-x`} label={t('cores.xrayForm.spiderX')}>
                <TextInput
                  id={`${idPrefix}-spider-x`}
                  monospace
                  placeholder="/"
                  value={draft.spider_x}
                  onChange={(e) => onChange((p) => ({ ...p, spider_x: e.target.value }))}
                />
              </FormField>
            </div>
          ) : (
            <>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                {draft.security_mode === 'tls' ? (
                  <>
                    <FormField id={`${idPrefix}-tls-cdn-host`} label={t('cores.xrayForm.cdnHost')}>
                      <TextInput
                        id={`${idPrefix}-tls-cdn-host`}
                        monospace
                        placeholder={t('cores.xrayForm.cdnHostPlaceholder')}
                        value={draft.cdn_host}
                        onChange={(e) => onChange((p) => ({ ...p, cdn_host: e.target.value }))}
                      />
                    </FormField>
                    <FormField
                      id={`${idPrefix}-tls-cdn-port`}
                      label={t('cores.xrayForm.cdnPort')}
                      error={errors.cdn_port}
                    >
                      <UnsignedIntInput
                        id={`${idPrefix}-tls-cdn-port`}
                        maxLength={5}
                        hasError={Boolean(errors.cdn_port)}
                        placeholder="443"
                        value={draft.cdn_port}
                        onValueChange={(cdn_port) => onChange((p) => ({ ...p, cdn_port }))}
                      />
                    </FormField>
                  </>
                ) : (
                  <FormField id={`${idPrefix}-none-sni`} label={t('cores.xrayForm.tlsSni')}>
                    <TextInput
                      id={`${idPrefix}-none-sni`}
                      monospace
                      placeholder={node?.public_domain || t('cores.xrayForm.tlsSniPlaceholder')}
                      value={draft.tls_sni}
                      onChange={(e) => onChange((p) => ({ ...p, tls_sni: e.target.value }))}
                    />
                  </FormField>
                )}
              </div>

              <div className="flex flex-col gap-1.5">
                <span className="text-[0.75rem] font-medium text-fg-secondary">
                  {t('cores.xrayForm.tlsAlpn')}
                </span>
                <div
                  className="flex flex-wrap items-center gap-2"
                  role="group"
                  aria-label={t('cores.xrayForm.tlsAlpn')}
                >
                  {XRAY_ALPN_OPTIONS.map((token) => {
                    const active = draft.tls_alpn.includes(token);
                    return (
                      <button
                        key={token}
                        type="button"
                        data-testid={`tls-alpn-${token}`}
                        aria-pressed={active}
                        onClick={() => handleToggleAlpn(token)}
                        translate="no"
                        className={cn(
                          'type-mono-sm inline-flex h-7 cursor-pointer items-center rounded-sm border px-2.5 transition-colors focus-visible:outline-2 focus-visible:outline-focus-ring',
                          active
                            ? 'border-series-teal/50 bg-teal-tint text-series-teal'
                            : 'border-line-hairline bg-surface text-fg-secondary hover:border-line-control hover:text-fg',
                        )}
                      >
                        {token}
                      </button>
                    );
                  })}
                </div>
              </div>

              {draft.security_mode === 'tls' ? (
                <div className="flex items-center justify-between gap-3">
                  <label
                    htmlFor={`${idPrefix}-reject-unknown-sni`}
                    className="cursor-pointer text-[0.8125rem] text-fg"
                  >
                    {t('cores.xrayForm.tlsRejectUnknownSni')}
                  </label>
                  <Switch
                    id={`${idPrefix}-reject-unknown-sni`}
                    aria-label={t('cores.xrayForm.tlsRejectUnknownSni')}
                    checked={draft.tls_reject_unknown_sni}
                    onCheckedChange={(checked) =>
                      onChange((p) => ({ ...p, tls_reject_unknown_sni: checked }))
                    }
                  />
                </div>
              ) : null}
            </>
          )}

          <FormField id={`${idPrefix}-fingerprint`} label={t('cores.xrayForm.clientFingerprint')}>
            <Select
              id={`${idPrefix}-fingerprint`}
              value={draft.client_fingerprint}
              onChange={(e) => onChange((p) => ({ ...p, client_fingerprint: e.target.value }))}
            >
              {!isPrimary ? <option value="">{t('cores.xrayForm.splitFingerprintInherit')}</option> : null}
              <option value="firefox">Firefox</option>
              <option value="chrome">Chrome</option>
              <option value="safari">Safari</option>
              <option value="ios">iOS</option>
              <option value="android">Android</option>
              <option value="edge">Edge</option>
              <option value="random">Random</option>
              <option value="randomized">Randomized</option>
            </Select>
          </FormField>
        </div>
      </details>

      {showSplitDetails ? (
        <XrayInboundSplitFields
          idPrefix={idPrefix}
          draft={draft}
          error={errors.xhttp_download}
          nodes={nodes}
          onChange={onChange}
        />
      ) : null}
    </div>
  );
}
