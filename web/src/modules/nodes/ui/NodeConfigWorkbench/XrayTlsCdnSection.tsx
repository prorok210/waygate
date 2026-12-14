import { cn } from '@/common/cn';
import { FormField, InlineAlertBanner, Select, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  XRAY_ALPN_OPTIONS,
  parseOptionalInt,
  toggleAlpnList,
  updateTopConfigField,
  type XrayAlpnToken,
  type XrayResolvedConfig,
} from '../../model/nodeCoreModel';

export interface XrayTlsCdnSectionProps {
  mode: 'tls' | 'none';
  values: XrayResolvedConfig;
  nodePublicDomain?: string;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function XrayTlsCdnSection({
  mode,
  values,
  nodePublicDomain,
  coreConfig,
  onChangeConfig,
}: XrayTlsCdnSectionProps) {
  const { t } = useI18n();
  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));

  const handleToggleAlpn = (token: XrayAlpnToken) => {
    const next = toggleAlpnList(values.tls_alpn, token);
    update('tls_alpn', next.length > 0 ? next : undefined);
  };

  const missingNoneExternalHost =
    mode === 'none' && !values.cdn_host.trim() && !(nodePublicDomain ?? '').trim();

  return (
    <div className="flex flex-col gap-4">
      {mode === 'none' ? (
        <InlineAlertBanner
          severity="info"
          code={t('cores.xrayForm.noneLoopbackBannerTitle')}
          message={t('cores.xrayForm.noneLoopbackBannerBody')}
        />
      ) : null}

      {mode === 'tls' ? (
        <div className="flex flex-col gap-1.5">
          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
            <FormField id="core-xray-tls-cert-file" label={t('cores.xrayForm.tlsCertFile')} required>
              <TextInput
                id="core-xray-tls-cert-file"
                monospace
                placeholder={t('cores.xrayForm.tlsCertFilePlaceholder')}
                value={values.tls_cert_file}
                onChange={(e) => update('tls_cert_file', e.target.value)}
              />
            </FormField>
            <FormField id="core-xray-tls-key-file" label={t('cores.xrayForm.tlsKeyFile')} required>
              <TextInput
                id="core-xray-tls-key-file"
                monospace
                placeholder={t('cores.xrayForm.tlsKeyFilePlaceholder')}
                value={values.tls_key_file}
                onChange={(e) => update('tls_key_file', e.target.value)}
              />
            </FormField>
          </div>
          <p className="type-meta text-fg-muted">{t('cores.xrayForm.tlsPathsHint')}</p>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
          <FormField id="core-xray-none-listen-addr" label={t('cores.xrayForm.noneListenAddr')}>
            <Select
              id="core-xray-none-listen-addr"
              value={values.none_listen_addr}
              onChange={(e) => update('none_listen_addr', e.target.value)}
            >
              <option value="127.0.0.1">{t('cores.xrayForm.noneListenIpv4')}</option>
              <option value="::1">{t('cores.xrayForm.noneListenIpv6')}</option>
            </Select>
          </FormField>
        </div>
      )}

      <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-input/40 p-4">
        <span className="text-[0.8125rem] font-medium text-fg">{t('cores.xrayForm.cdnGroupTitle')}</span>

        {missingNoneExternalHost ? (
          <InlineAlertBanner severity="warning" message={t('cores.xrayForm.noneExternalHostMissingWarn')} />
        ) : null}

        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
          <FormField
            id="core-xray-cdn-host"
            label={t('cores.xrayForm.cdnHost')}
            helperText={t('cores.xrayForm.cdnHostHint')}
          >
            <TextInput
              id="core-xray-cdn-host"
              monospace
              placeholder={t('cores.xrayForm.cdnHostPlaceholder')}
              value={values.cdn_host}
              onChange={(e) => update('cdn_host', e.target.value)}
            />
          </FormField>

          <FormField id="core-xray-cdn-port" label={t('cores.xrayForm.cdnPort')}>
            <TextInput
              id="core-xray-cdn-port"
              type="text"
              inputMode="numeric"
              monospace
              placeholder={t('cores.xrayForm.cdnPortPlaceholder')}
              value={values.cdn_port !== undefined ? String(values.cdn_port) : ''}
              onChange={(e) => update('cdn_port', parseOptionalInt(e.target.value))}
            />
          </FormField>

          <FormField id="core-xray-tls-sni" label={t('cores.xrayForm.tlsSni')}>
            <TextInput
              id="core-xray-tls-sni"
              monospace
              placeholder={nodePublicDomain || t('cores.xrayForm.tlsSniPlaceholder')}
              value={values.tls_sni}
              onChange={(e) => update('tls_sni', e.target.value)}
            />
          </FormField>
        </div>

        <div className="flex flex-col gap-1.5">
          <span className="text-[0.75rem] font-medium text-fg-secondary">{t('cores.xrayForm.tlsAlpn')}</span>
          <div
            className="flex flex-wrap items-center gap-2"
            role="group"
            aria-label={t('cores.xrayForm.tlsAlpn')}
          >
            {XRAY_ALPN_OPTIONS.map((token) => {
              const active = values.tls_alpn.includes(token);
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
          <span className="type-meta text-fg-muted">{t('cores.xrayForm.tlsAlpnHint')}</span>
        </div>
      </div>

      {mode === 'tls' ? (
        <div className="flex items-center justify-between gap-4 rounded-md border border-line-hairline bg-input/60 px-4 py-3">
          <div className="flex flex-col gap-0.5">
            <label
              htmlFor="core-xray-tls-reject-unknown-sni"
              className="cursor-pointer text-[0.8125rem] font-medium text-fg"
            >
              {t('cores.xrayForm.tlsRejectUnknownSni')}
            </label>
            <p className="type-meta text-fg-muted">{t('cores.xrayForm.tlsRejectUnknownSniHint')}</p>
          </div>
          <Switch
            id="core-xray-tls-reject-unknown-sni"
            aria-label={t('cores.xrayForm.tlsRejectUnknownSni')}
            checked={values.tls_reject_unknown_sni}
            onCheckedChange={(checked) => update('tls_reject_unknown_sni', checked || undefined)}
          />
        </div>
      ) : null}
    </div>
  );
}
