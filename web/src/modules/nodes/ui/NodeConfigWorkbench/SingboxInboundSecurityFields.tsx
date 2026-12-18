import { useState } from 'react';
import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { FormField, InlineAlertBanner, SegmentedControl, Select, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { parseShortIdsInput } from '../../model/nodeCoreModel';
import type { SingboxInboundDraft, SingboxInboundFieldErrors } from '../../model/singboxInboundDraft';
import {
  SINGBOX_ALPN_OPTIONS,
  type SingboxAlpnToken,
  isSingboxInboundUDP,
  toggleSingboxAlpn,
} from '../../model/singboxModel';
import { UnsignedIntInput } from './NumericFieldInput';

export interface SingboxInboundSecurityFieldsProps {
  idPrefix: string;
  draft: SingboxInboundDraft;
  errors: SingboxInboundFieldErrors;
  node?: NodeDTO;
  onChange: (updater: (prev: SingboxInboundDraft) => SingboxInboundDraft) => void;
}

const FINGERPRINT_OPTIONS = [
  { value: '', label: 'Default (chrome)' },
  { value: 'chrome', label: 'Chrome' },
  { value: 'firefox', label: 'Firefox' },
  { value: 'safari', label: 'Safari' },
  { value: 'ios', label: 'iOS' },
  { value: 'android', label: 'Android' },
  { value: 'edge', label: 'Edge' },
  { value: 'random', label: 'Random' },
  { value: 'randomized', label: 'Randomized' },
];

export function SingboxInboundSecurityFields({
  idPrefix,
  draft,
  errors,
  node,
  onChange,
}: SingboxInboundSecurityFieldsProps) {
  const { t } = useI18n();
  const [shortIdsRaw, setShortIdsRaw] = useState<string | null>(null);
  const shortIdsDisplay = shortIdsRaw ?? draft.short_ids.join(', ');
  const isVless = draft.protocol === 'vless';
  const isTcp = !isSingboxInboundUDP(draft.protocol);
  const effectiveSec = isVless ? draft.security_mode : 'tls';

  const handleToggleAlpn = (token: SingboxAlpnToken) => {
    onChange((prev) => ({ ...prev, tls_alpn: toggleSingboxAlpn(prev.tls_alpn, token) }));
  };

  const missingNoneExternalHost =
    effectiveSec === 'none' && !draft.cdn_host.trim() && !(node?.public_domain ?? '').trim();

  const hasAdvancedValues = Boolean(
    (effectiveSec !== 'none' && draft.listen.trim()) ||
    (isTcp && draft.accept_proxy_protocol) ||
    (effectiveSec !== 'none' && (draft.cdn_host.trim() || draft.cdn_port.trim())) ||
    (effectiveSec !== 'reality' && draft.tls_alpn.length > 0) ||
    (effectiveSec === 'tls' && draft.tls_insecure) ||
    (effectiveSec === 'none' && draft.tls_sni.trim()) ||
    (effectiveSec === 'reality' &&
      (draft.reality_dest.trim() || draft.cover_tls_port.trim() || draft.short_ids.length > 0)) ||
    (isVless && draft.client_fingerprint.trim()),
  );
  const hasAdvancedErrors = Boolean(
    errors.cover_tls_port || errors.cdn_port || (effectiveSec !== 'none' && errors.listen),
  );

  return (
    <div className="flex flex-col gap-4">
      {isVless ? (
        <div className="flex flex-col gap-1.5">
          <span className="type-table text-fg">{t('cores.xrayForm.securityModeLabel')}</span>
          <SegmentedControl<'reality' | 'tls' | 'none'>
            aria-label={t('cores.xrayForm.securityModeAria')}
            size="md"
            className="w-fit"
            value={effectiveSec}
            onValueChange={(security_mode) =>
              onChange((p) => ({
                ...p,
                security_mode,
                listen:
                  security_mode === 'none' && p.listen.trim() !== '::1' && p.listen.trim() !== '127.0.0.1'
                    ? '127.0.0.1'
                    : p.listen,
              }))
            }
            options={[
              { value: 'reality', label: t('cores.xrayForm.securityModeReality') },
              { value: 'tls', label: t('cores.xrayForm.securityModeTls') },
              { value: 'none', label: t('cores.xrayForm.securityModeNone') },
            ]}
          />
        </div>
      ) : null}

      {effectiveSec === 'reality' ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField
            id={`${idPrefix}-reality-sni`}
            label={t('cores.xrayForm.realitySni')}
            helperText={t('cores.xrayForm.inboundsInheritNodeHint')}
          >
            <TextInput
              id={`${idPrefix}-reality-sni`}
              monospace
              placeholder={node?.reality_sni || 'cdn.example.com'}
              value={draft.reality_sni}
              onChange={(e) => onChange((p) => ({ ...p, reality_sni: e.target.value }))}
            />
          </FormField>

          <FormField id={`${idPrefix}-reality-mode`} label={t('cores.xrayForm.realityMode')}>
            <Select
              id={`${idPrefix}-reality-mode`}
              value={draft.reality_mode || 'self_steal'}
              onValueChange={(next) =>
                onChange((p) => ({
                  ...p,
                  reality_mode: next === 'external' ? 'external' : 'self_steal',
                }))
              }
              options={[
                { value: 'self_steal', label: t('cores.xrayForm.realitySelfSteal') },
                { value: 'external', label: t('cores.xrayForm.realityExternal') },
              ]}
            />
          </FormField>
        </div>
      ) : null}

      {effectiveSec === 'tls' ? (
        <div className="flex flex-col gap-3">
          <div className="flex flex-col gap-1.5">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <FormField
                id={`${idPrefix}-tls-cert`}
                label={t('cores.xrayForm.tlsCertFile')}
                required
                error={errors.tls_cert_file}
              >
                <TextInput
                  id={`${idPrefix}-tls-cert`}
                  monospace
                  hasError={Boolean(errors.tls_cert_file)}
                  placeholder="/etc/sing-box/cert.pem"
                  value={draft.tls_cert_file}
                  onChange={(e) => onChange((p) => ({ ...p, tls_cert_file: e.target.value }))}
                />
              </FormField>

              <FormField
                id={`${idPrefix}-tls-key`}
                label={t('cores.xrayForm.tlsKeyFile')}
                required
                error={errors.tls_key_file}
              >
                <TextInput
                  id={`${idPrefix}-tls-key`}
                  monospace
                  hasError={Boolean(errors.tls_key_file)}
                  placeholder="/etc/sing-box/key.pem"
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

      {effectiveSec === 'none' ? (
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
            <FormField
              id={`${idPrefix}-none-listen`}
              label={t('cores.xrayForm.noneListenAddr')}
              error={errors.listen}
            >
              <Select
                id={`${idPrefix}-none-listen`}
                hasError={Boolean(errors.listen)}
                value={draft.listen === '::1' ? '::1' : '127.0.0.1'}
                onValueChange={(listen) => onChange((p) => ({ ...p, listen }))}
                options={[
                  { value: '127.0.0.1', label: t('cores.xrayForm.noneListenIpv4') },
                  { value: '::1', label: t('cores.xrayForm.noneListenIpv6') },
                ]}
              />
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
        data-testid="singbox-inbound-advanced-security"
        open={hasAdvancedValues || hasAdvancedErrors || undefined}
        className="rounded-md border border-line-divider bg-input/40 px-3.5 py-2.5"
      >
        <summary className="type-meta cursor-pointer font-medium text-fg-secondary select-none">
          {t('cores.xrayForm.inboundsAdvancedSecuritySummary')}
        </summary>
        <div className="mt-3 flex flex-col gap-3 border-t border-line-divider pt-3">
          {effectiveSec !== 'none' ? (
            <div className="grid grid-cols-1 items-start gap-3 sm:grid-cols-2">
              <FormField
                id={`${idPrefix}-listen`}
                label={t('cores.singboxForm.listenLabel')}
                helperText={t('cores.singboxForm.listenHelper')}
                error={errors.listen}
              >
                <TextInput
                  id={`${idPrefix}-listen`}
                  monospace
                  hasError={Boolean(errors.listen)}
                  placeholder={t('cores.singboxForm.listenPlaceholder')}
                  value={draft.listen}
                  onChange={(e) => onChange((p) => ({ ...p, listen: e.target.value }))}
                />
              </FormField>

              {isTcp ? (
                <div className="sm:pt-[22px]">
                  <div className="flex h-10 items-center justify-between gap-3 rounded-md border border-line-hairline bg-input/50 px-3">
                    <label
                      htmlFor={`${idPrefix}-accept-proxy`}
                      className="cursor-pointer text-[0.8125rem] font-medium text-fg"
                    >
                      {t('cores.singboxForm.acceptProxyProtocolLabel')}
                    </label>
                    <Switch
                      id={`${idPrefix}-accept-proxy`}
                      aria-label={t('cores.singboxForm.acceptProxyProtocolLabel')}
                      checked={draft.accept_proxy_protocol}
                      onCheckedChange={(accept_proxy_protocol) =>
                        onChange((p) => ({ ...p, accept_proxy_protocol }))
                      }
                    />
                  </div>
                </div>
              ) : null}
            </div>
          ) : null}

          {effectiveSec === 'reality' ? (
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
            </div>
          ) : (
            <>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                {effectiveSec === 'tls' ? (
                  <>
                    <FormField id={`${idPrefix}-cdn-host`} label={t('cores.xrayForm.cdnHost')}>
                      <TextInput
                        id={`${idPrefix}-cdn-host`}
                        monospace
                        placeholder={node?.public_domain || t('cores.xrayForm.cdnHostPlaceholder')}
                        value={draft.cdn_host}
                        onChange={(e) => onChange((p) => ({ ...p, cdn_host: e.target.value }))}
                      />
                    </FormField>

                    <FormField
                      id={`${idPrefix}-cdn-port`}
                      label={t('cores.xrayForm.cdnPort')}
                      error={errors.cdn_port}
                    >
                      <UnsignedIntInput
                        id={`${idPrefix}-cdn-port`}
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
                  {SINGBOX_ALPN_OPTIONS.map((token) => {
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

              {effectiveSec === 'tls' ? (
                <div className="flex items-center justify-between gap-3">
                  <label
                    htmlFor={`${idPrefix}-tls-insecure`}
                    className="cursor-pointer text-[0.8125rem] text-fg"
                  >
                    {t('cores.singboxForm.tlsInsecureLabel')}
                  </label>
                  <Switch
                    id={`${idPrefix}-tls-insecure`}
                    aria-label={t('cores.singboxForm.tlsInsecureLabel')}
                    checked={draft.tls_insecure}
                    onCheckedChange={(tls_insecure) => onChange((p) => ({ ...p, tls_insecure }))}
                  />
                </div>
              ) : null}
            </>
          )}

          {isVless ? (
            <FormField id={`${idPrefix}-fingerprint`} label={t('cores.singboxForm.clientFingerprintLabel')}>
              <Select
                id={`${idPrefix}-fingerprint`}
                value={draft.client_fingerprint}
                onValueChange={(client_fingerprint) => onChange((p) => ({ ...p, client_fingerprint }))}
                options={FINGERPRINT_OPTIONS}
              />
            </FormField>
          ) : null}
        </div>
      </details>
    </div>
  );
}
