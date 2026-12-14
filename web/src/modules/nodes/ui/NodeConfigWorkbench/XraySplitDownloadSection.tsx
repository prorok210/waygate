import type { NodeDTO, XrayXHTTPDownloadTargetMode } from '@/api/types';
import { cn } from '@/common/cn';
import { FormField, Select, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  XRAY_ALPN_OPTIONS,
  parseOptionalInt,
  setXhttpDownloadEnabledConfig,
  setXhttpDownloadTargetModeConfig,
  toggleAlpnList,
  updateXhttpDownloadFieldConfig,
  type XrayAlpnToken,
  type XrayResolvedConfig,
} from '../../model/nodeCoreModel';
import { OptionCardGroup } from './OptionCardGroup';

export interface XraySplitDownloadSectionProps {
  values: XrayResolvedConfig;
  nodes?: readonly NodeDTO[];
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function XraySplitDownloadSection({
  values,
  nodes = [],
  coreConfig,
  onChangeConfig,
}: XraySplitDownloadSectionProps) {
  const { t } = useI18n();
  const dl = values.xhttp_download;

  const updateField = (key: string, val: unknown) =>
    onChangeConfig(updateXhttpDownloadFieldConfig(coreConfig, key, val));

  const handleToggleAlpn = (token: XrayAlpnToken) => {
    const next = toggleAlpnList(dl.alpn, token);
    updateField('alpn', next.length > 0 ? next : undefined);
  };

  const selectableNodes = nodes.filter((n) => n.enabled && n.core_type !== 'none');
  const showRealityFields = dl.security === 'reality';
  const showAlpnFields = dl.security !== 'reality';

  return (
    <section id="sec-xhttp-split" className="flex flex-col gap-4 px-6 py-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <h3 className="type-heading text-fg">{t('cores.xrayForm.splitTitle')}</h3>
          <p className="type-meta text-fg-secondary">{t('cores.xrayForm.splitSubtitle')}</p>
        </div>
        <Switch
          id="core-xray-xhttp-split-enabled"
          aria-label={t('cores.xrayForm.splitEnableLabel')}
          checked={dl.enabled}
          onCheckedChange={(checked) => onChangeConfig(setXhttpDownloadEnabledConfig(coreConfig, checked))}
        />
      </div>

      {dl.enabled ? (
        <div
          data-testid="xray-split-download-panel"
          className="flex flex-col gap-4 rounded-md border border-line-hairline bg-input/40 p-4"
        >
          <OptionCardGroup<XrayXHTTPDownloadTargetMode>
            aria-label={t('cores.xrayForm.splitTargetModeAria')}
            value={dl.target_mode}
            onValueChange={(mode) => onChangeConfig(setXhttpDownloadTargetModeConfig(coreConfig, mode))}
            columns={2}
            options={[
              {
                value: 'explicit',
                label: t('cores.xrayForm.splitTargetExplicit'),
                description: t('cores.xrayForm.splitTargetExplicitDesc'),
              },
              {
                value: 'node',
                label: t('cores.xrayForm.splitTargetNode'),
                description: t('cores.xrayForm.splitTargetNodeDesc'),
              },
            ]}
          />

          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-4">
            {dl.target_mode === 'node' ? (
              <FormField id="core-xray-split-node-id" label={t('cores.xrayForm.splitNodeLabel')} required>
                <Select
                  id="core-xray-split-node-id"
                  value={dl.node_id ? String(dl.node_id) : ''}
                  onChange={(e) => updateField('node_id', parseOptionalInt(e.target.value))}
                >
                  <option value="">{t('cores.xrayForm.splitNodePlaceholder')}</option>
                  {selectableNodes.map((n) => {
                    const addr = n.public_domain || n.public_ipv4 || n.public_ipv6 || '';
                    return (
                      <option key={n.id} value={String(n.id)}>
                        {addr ? `${n.name} (${addr})` : n.name}
                      </option>
                    );
                  })}
                </Select>
              </FormField>
            ) : (
              <FormField id="core-xray-split-address" label={t('cores.xrayForm.splitAddress')} required>
                <TextInput
                  id="core-xray-split-address"
                  monospace
                  placeholder={t('cores.xrayForm.splitAddressPlaceholder')}
                  value={dl.address}
                  onChange={(e) => updateField('address', e.target.value)}
                />
              </FormField>
            )}

            <FormField id="core-xray-split-port" label={t('cores.xrayForm.splitPort')}>
              <TextInput
                id="core-xray-split-port"
                type="text"
                inputMode="numeric"
                monospace
                placeholder="443"
                value={dl.port !== undefined ? String(dl.port) : ''}
                onChange={(e) => updateField('port', parseOptionalInt(e.target.value))}
              />
            </FormField>

            <FormField id="core-xray-split-security" label={t('cores.xrayForm.splitSecurity')}>
              <Select
                id="core-xray-split-security"
                value={dl.security}
                onChange={(e) => updateField('security', e.target.value || undefined)}
              >
                {dl.target_mode === 'node' ? (
                  <option value="">{t('cores.xrayForm.splitSecurityAuto')}</option>
                ) : null}
                <option value="tls">{t('cores.xrayForm.securityModeTls')}</option>
                <option value="reality">{t('cores.xrayForm.securityModeReality')}</option>
              </Select>
            </FormField>

            <FormField id="core-xray-split-sni" label={t('cores.xrayForm.splitSni')}>
              <TextInput
                id="core-xray-split-sni"
                monospace
                placeholder={t('cores.xrayForm.splitSniPlaceholder')}
                value={dl.sni}
                onChange={(e) => updateField('sni', e.target.value)}
              />
            </FormField>
          </div>

          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-4">
            <FormField id="core-xray-split-xhttp-host" label={t('cores.xrayForm.splitXhttpHost')}>
              <TextInput
                id="core-xray-split-xhttp-host"
                monospace
                placeholder={t('cores.xrayForm.splitSniPlaceholder')}
                value={dl.xhttp_host}
                onChange={(e) => updateField('xhttp_host', e.target.value)}
              />
            </FormField>

            <FormField id="core-xray-split-xhttp-path" label={t('cores.xrayForm.splitXhttpPath')}>
              <TextInput
                id="core-xray-split-xhttp-path"
                monospace
                placeholder={values.xhttp_path || '/xhttp'}
                value={dl.xhttp_path}
                onChange={(e) => updateField('xhttp_path', e.target.value)}
              />
            </FormField>

            <FormField id="core-xray-split-xhttp-mode" label={t('cores.xrayForm.splitXhttpMode')}>
              <Select
                id="core-xray-split-xhttp-mode"
                value={dl.xhttp_mode}
                onChange={(e) => updateField('xhttp_mode', e.target.value || undefined)}
              >
                <option value="">auto</option>
                <option value="packet-up">packet-up</option>
                <option value="stream-up">stream-up</option>
                <option value="stream-one">stream-one</option>
              </Select>
            </FormField>

            <FormField id="core-xray-split-fingerprint" label={t('cores.xrayForm.splitFingerprint')}>
              <Select
                id="core-xray-split-fingerprint"
                value={dl.fingerprint}
                onChange={(e) => updateField('fingerprint', e.target.value || undefined)}
              >
                <option value="">{t('cores.xrayForm.splitFingerprintInherit')}</option>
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

          {showAlpnFields ? (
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
                  const active = dl.alpn.includes(token);
                  return (
                    <button
                      key={token}
                      type="button"
                      data-testid={`split-alpn-${token}`}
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
          ) : null}

          {showRealityFields ? (
            <div className="flex flex-col gap-2">
              <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
                <FormField id="core-xray-split-reality-pbk" label={t('cores.xrayForm.splitRealityPublicKey')}>
                  <TextInput
                    id="core-xray-split-reality-pbk"
                    monospace
                    value={dl.reality_public_key}
                    onChange={(e) => updateField('reality_public_key', e.target.value)}
                  />
                </FormField>
                <FormField id="core-xray-split-reality-sid" label={t('cores.xrayForm.splitRealityShortId')}>
                  <TextInput
                    id="core-xray-split-reality-sid"
                    monospace
                    value={dl.reality_short_id}
                    onChange={(e) => updateField('reality_short_id', e.target.value)}
                  />
                </FormField>
                <FormField id="core-xray-split-reality-spx" label={t('cores.xrayForm.splitRealitySpiderX')}>
                  <TextInput
                    id="core-xray-split-reality-spx"
                    monospace
                    placeholder="/"
                    value={dl.reality_spider_x}
                    onChange={(e) => updateField('reality_spider_x', e.target.value)}
                  />
                </FormField>
              </div>
              <span className="type-meta text-fg-muted">{t('cores.xrayForm.splitRealityInheritHint')}</span>
            </div>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
