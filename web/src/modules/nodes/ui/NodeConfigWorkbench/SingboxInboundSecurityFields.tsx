import { useState } from 'react';
import type { NodeDTO } from '@/api/types';
import { FormField, InlineAlertBanner, SegmentedControl, Select, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { parseShortIdsInput } from '../../model/nodeCoreModel';
import type { SingboxInboundDraft, SingboxInboundFieldErrors } from '../../model/singboxInboundDraft';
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
  { value: 'chrome', label: 'chrome' },
  { value: 'firefox', label: 'firefox' },
  { value: 'safari', label: 'safari' },
  { value: 'ios', label: 'ios' },
  { value: 'android', label: 'android' },
  { value: 'edge', label: 'edge' },
  { value: '360', label: '360' },
  { value: 'qq', label: 'qq' },
  { value: 'random', label: 'random' },
  { value: 'randomized', label: 'randomized' },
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
  const effectiveSec = isVless ? draft.security_mode : 'tls';

  return (
    <div className="flex flex-col gap-3">
      {isVless ? (
        <div className="flex flex-col gap-1.5">
          <span className="type-table text-fg">{t('cores.xrayForm.securityModeLabel')}</span>
          <SegmentedControl<'reality' | 'tls' | 'none'>
            aria-label={t('cores.xrayForm.securityModeAria')}
            size="md"
            className="w-fit"
            value={effectiveSec}
            onValueChange={(security_mode) => onChange((p) => ({ ...p, security_mode }))}
            options={[
              { value: 'reality', label: t('cores.xrayForm.securityModeReality') },
              { value: 'tls', label: t('cores.xrayForm.securityModeTls') },
              { value: 'none', label: t('cores.xrayForm.securityModeNone') },
            ]}
          />
        </div>
      ) : (
        <InlineAlertBanner severity="info" message={t('cores.singboxForm.tlsRequiredNotice')} />
      )}

      {effectiveSec === 'tls' ? (
        <div className="flex flex-col gap-3">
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

            <FormField id={`${idPrefix}-tls-sni`} label={t('cores.xrayForm.tlsSni')}>
              <TextInput
                id={`${idPrefix}-tls-sni`}
                monospace
                placeholder={node?.public_domain || 'edge.example.com'}
                value={draft.tls_sni}
                onChange={(e) => onChange((p) => ({ ...p, tls_sni: e.target.value }))}
              />
            </FormField>

            <FormField id={`${idPrefix}-tls-alpn`} label={t('cores.singboxForm.tlsAlpnLabel')}>
              <TextInput
                id={`${idPrefix}-tls-alpn`}
                monospace
                placeholder={t('cores.singboxForm.tlsAlpnPlaceholder')}
                value={draft.tls_alpn_text}
                onChange={(e) => onChange((p) => ({ ...p, tls_alpn_text: e.target.value }))}
              />
            </FormField>
          </div>

          <div className="flex items-center gap-2.5">
            <Switch
              id={`${idPrefix}-tls-insecure`}
              aria-label={t('cores.singboxForm.tlsInsecureLabel')}
              checked={draft.tls_insecure}
              onCheckedChange={(tls_insecure) => onChange((p) => ({ ...p, tls_insecure }))}
            />
            <label htmlFor={`${idPrefix}-tls-insecure`} className="cursor-pointer text-[0.8125rem] text-fg">
              {t('cores.singboxForm.tlsInsecureLabel')}
            </label>
          </div>
        </div>
      ) : null}

      {effectiveSec === 'reality' ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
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

          <FormField id={`${idPrefix}-reality-sni`} label={t('cores.xrayForm.realitySni')}>
            <TextInput
              id={`${idPrefix}-reality-sni`}
              monospace
              placeholder={node?.reality_sni || 'cdn.example.com'}
              value={draft.reality_sni}
              onChange={(e) => onChange((p) => ({ ...p, reality_sni: e.target.value }))}
            />
          </FormField>

          {draft.reality_mode === 'external' ? (
            <FormField id={`${idPrefix}-reality-dest`} label={t('cores.xrayForm.realityDest')}>
              <TextInput
                id={`${idPrefix}-reality-dest`}
                monospace
                placeholder="127.0.0.1:9443"
                value={draft.reality_dest}
                onChange={(e) => onChange((p) => ({ ...p, reality_dest: e.target.value }))}
              />
            </FormField>
          ) : (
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
          )}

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

          <FormField id={`${idPrefix}-fingerprint`} label={t('cores.singboxForm.clientFingerprintLabel')}>
            <Select
              id={`${idPrefix}-fingerprint`}
              value={draft.client_fingerprint}
              onValueChange={(client_fingerprint) => onChange((p) => ({ ...p, client_fingerprint }))}
              options={FINGERPRINT_OPTIONS}
            />
          </FormField>
        </div>
      ) : null}

      <details
        data-testid="singbox-inbound-cdn-details"
        open={Boolean(draft.cdn_host.trim() || draft.cdn_port.trim() || errors.cdn_port) || undefined}
        className="rounded-md border border-line-divider bg-input/40 px-3.5 py-2.5"
      >
        <summary className="type-meta cursor-pointer font-medium text-fg-secondary select-none">
          {t('cores.xrayForm.inboundsAdvancedSecuritySummary')}
        </summary>
        <div className="mt-3 grid grid-cols-1 gap-3 border-t border-line-divider pt-3 sm:grid-cols-2">
          <FormField id={`${idPrefix}-cdn-host`} label={t('cores.xrayForm.cdnHost')}>
            <TextInput
              id={`${idPrefix}-cdn-host`}
              monospace
              placeholder={node?.public_domain || t('cores.xrayForm.cdnHostPlaceholder')}
              value={draft.cdn_host}
              onChange={(e) => onChange((p) => ({ ...p, cdn_host: e.target.value }))}
            />
          </FormField>

          <FormField id={`${idPrefix}-cdn-port`} label={t('cores.xrayForm.cdnPort')} error={errors.cdn_port}>
            <UnsignedIntInput
              id={`${idPrefix}-cdn-port`}
              maxLength={5}
              hasError={Boolean(errors.cdn_port)}
              placeholder="443"
              value={draft.cdn_port}
              onValueChange={(cdn_port) => onChange((p) => ({ ...p, cdn_port }))}
            />
          </FormField>
        </div>
      </details>
    </div>
  );
}
