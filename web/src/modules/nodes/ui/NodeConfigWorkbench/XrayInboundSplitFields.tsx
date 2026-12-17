import type { NodeDTO, XrayXHTTPDownloadTargetMode } from '@/api/types';
import { cn } from '@/common/cn';
import { parseOptionalUnsignedInt } from '@/common/numericInput';
import { FormField, InlineAlertBanner, Select, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { XrayClientInboundDraft } from '../../model/clientInboundsModel';
import {
  XRAY_ALPN_OPTIONS,
  parseOptionalInt,
  toggleAlpnList,
  type XrayAlpnToken,
  type XrayDownloadSecurityOption,
} from '../../model/nodeCoreModel';
import { UnsignedIntInput } from './NumericFieldInput';

export interface XrayInboundSplitFieldsProps {
  idPrefix: string;
  draft: XrayClientInboundDraft;
  error?: string;
  nodes?: readonly NodeDTO[];
  onChange: (updater: (prev: XrayClientInboundDraft) => XrayClientInboundDraft) => void;
}

export function XrayInboundSplitFields({
  idPrefix,
  draft,
  error,
  nodes = [],
  onChange,
}: XrayInboundSplitFieldsProps) {
  const { t } = useI18n();
  const dl = draft.xhttp_download;
  const selectableNodes = nodes.filter((n) => n.enabled && n.core_type !== 'none');

  const handleToggleSplitAlpn = (token: XrayAlpnToken) => {
    onChange((prev) => ({
      ...prev,
      xhttp_download: {
        ...prev.xhttp_download,
        alpn: toggleAlpnList(prev.xhttp_download.alpn, token),
      },
    }));
  };

  const showRealityFields = dl.security === 'reality';
  const showAlpnFields = dl.security !== 'reality';

  return (
    <details
      data-testid="xray-inbound-split-details"
      open={dl.enabled || Boolean(error)}
      className="rounded-md border border-line-divider bg-input/40 px-3.5 py-2.5"
    >
      <summary className="type-meta cursor-pointer font-medium text-fg-secondary select-none">
        {t('cores.xrayForm.inboundsAdvancedSplitSummary')}
      </summary>
      <div className="mt-3 flex flex-col gap-3 border-t border-line-divider pt-3">
        <div className="flex items-center justify-between gap-3">
          <label htmlFor={`${idPrefix}-split-enabled`} className="cursor-pointer text-[0.8125rem] text-fg">
            {t('cores.xrayForm.splitEnableLabel')}
          </label>
          <Switch
            id={`${idPrefix}-split-enabled`}
            data-testid="xray-inbound-split-enabled"
            aria-label={t('cores.xrayForm.splitEnableLabel')}
            checked={dl.enabled}
            onCheckedChange={(checked) =>
              onChange((p) => ({
                ...p,
                xhttp_download: { ...p.xhttp_download, enabled: checked },
              }))
            }
          />
        </div>

        {error ? <InlineAlertBanner severity="error" message={error} /> : null}

        {dl.enabled ? (
          <div data-testid="xray-split-download-panel" className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField id={`${idPrefix}-split-target-mode`} label={t('cores.xrayForm.splitTargetModeAria')}>
              <Select
                id={`${idPrefix}-split-target-mode`}
                value={dl.target_mode}
                onChange={(e) => {
                  const nextMode = (
                    e.target.value === 'node' ? 'node' : 'explicit'
                  ) as XrayXHTTPDownloadTargetMode;
                  onChange((p) => ({
                    ...p,
                    xhttp_download: {
                      ...p.xhttp_download,
                      target_mode: nextMode,
                      security:
                        nextMode === 'explicit' && !p.xhttp_download.security
                          ? 'tls'
                          : p.xhttp_download.security,
                    },
                  }));
                }}
              >
                <option value="explicit">{t('cores.xrayForm.splitTargetExplicit')}</option>
                <option value="node">{t('cores.xrayForm.splitTargetNode')}</option>
              </Select>
            </FormField>

            {dl.target_mode === 'node' ? (
              <FormField id={`${idPrefix}-split-node`} label={t('cores.xrayForm.splitNodeLabel')} required>
                <Select
                  id={`${idPrefix}-split-node`}
                  value={dl.node_id ? String(dl.node_id) : ''}
                  onChange={(e) =>
                    onChange((p) => ({
                      ...p,
                      xhttp_download: { ...p.xhttp_download, node_id: parseOptionalInt(e.target.value) },
                    }))
                  }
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
              <FormField id={`${idPrefix}-split-addr`} label={t('cores.xrayForm.splitAddress')} required>
                <TextInput
                  id={`${idPrefix}-split-addr`}
                  monospace
                  placeholder={t('cores.xrayForm.splitAddressPlaceholder')}
                  value={dl.address}
                  onChange={(e) =>
                    onChange((p) => ({
                      ...p,
                      xhttp_download: { ...p.xhttp_download, address: e.target.value },
                    }))
                  }
                />
              </FormField>
            )}

            <FormField id={`${idPrefix}-split-port`} label={t('cores.xrayForm.splitPort')}>
              <UnsignedIntInput
                id={`${idPrefix}-split-port`}
                maxLength={5}
                placeholder="443"
                value={dl.port !== undefined ? String(dl.port) : ''}
                onValueChange={(digits) =>
                  onChange((p) => ({
                    ...p,
                    xhttp_download: { ...p.xhttp_download, port: parseOptionalUnsignedInt(digits) },
                  }))
                }
              />
            </FormField>

            <FormField id={`${idPrefix}-split-sec`} label={t('cores.xrayForm.splitSecurity')}>
              <Select
                id={`${idPrefix}-split-sec`}
                value={dl.security}
                onChange={(e) =>
                  onChange((p) => ({
                    ...p,
                    xhttp_download: {
                      ...p.xhttp_download,
                      security: e.target.value as XrayDownloadSecurityOption,
                    },
                  }))
                }
              >
                {dl.target_mode === 'node' ? (
                  <option value="">{t('cores.xrayForm.splitSecurityAuto')}</option>
                ) : null}
                <option value="tls">{t('cores.xrayForm.securityModeTls')}</option>
                <option value="reality">{t('cores.xrayForm.securityModeReality')}</option>
              </Select>
            </FormField>

            <FormField id={`${idPrefix}-split-sni`} label={t('cores.xrayForm.splitSni')}>
              <TextInput
                id={`${idPrefix}-split-sni`}
                monospace
                placeholder={t('cores.xrayForm.splitSniPlaceholder')}
                value={dl.sni}
                onChange={(e) =>
                  onChange((p) => ({
                    ...p,
                    xhttp_download: { ...p.xhttp_download, sni: e.target.value },
                  }))
                }
              />
            </FormField>

            <FormField id={`${idPrefix}-split-host`} label={t('cores.xrayForm.splitXhttpHost')}>
              <TextInput
                id={`${idPrefix}-split-host`}
                monospace
                placeholder={t('cores.xrayForm.splitSniPlaceholder')}
                value={dl.xhttp_host}
                onChange={(e) =>
                  onChange((p) => ({
                    ...p,
                    xhttp_download: { ...p.xhttp_download, xhttp_host: e.target.value },
                  }))
                }
              />
            </FormField>

            <FormField id={`${idPrefix}-split-path`} label={t('cores.xrayForm.splitXhttpPath')}>
              <TextInput
                id={`${idPrefix}-split-path`}
                monospace
                placeholder={draft.xhttp_path || '/xhttp'}
                value={dl.xhttp_path}
                onChange={(e) =>
                  onChange((p) => ({
                    ...p,
                    xhttp_download: { ...p.xhttp_download, xhttp_path: e.target.value },
                  }))
                }
              />
            </FormField>

            <FormField id={`${idPrefix}-split-mode`} label={t('cores.xrayForm.splitXhttpMode')}>
              <Select
                id={`${idPrefix}-split-mode`}
                value={dl.xhttp_mode}
                onChange={(e) =>
                  onChange((p) => ({
                    ...p,
                    xhttp_download: { ...p.xhttp_download, xhttp_mode: e.target.value },
                  }))
                }
              >
                <option value="">{t('cores.xrayForm.modeAuto')}</option>
                <option value="packet-up">packet-up</option>
                <option value="stream-up">stream-up</option>
                <option value="stream-one">stream-one</option>
              </Select>
            </FormField>

            <FormField id={`${idPrefix}-split-fp`} label={t('cores.xrayForm.splitFingerprint')}>
              <Select
                id={`${idPrefix}-split-fp`}
                value={dl.fingerprint}
                onChange={(e) =>
                  onChange((p) => ({
                    ...p,
                    xhttp_download: { ...p.xhttp_download, fingerprint: e.target.value },
                  }))
                }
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

            {showAlpnFields ? (
              <div className="flex flex-col gap-1.5 sm:col-span-2">
                <span className="text-[0.75rem] font-medium text-fg-secondary">
                  {t('cores.xrayForm.tlsAlpn')}
                </span>
                <div className="flex flex-wrap gap-2" role="group" aria-label={t('cores.xrayForm.tlsAlpn')}>
                  {XRAY_ALPN_OPTIONS.map((token) => {
                    const active = dl.alpn.includes(token);
                    return (
                      <button
                        key={token}
                        type="button"
                        data-testid={`split-alpn-${token}`}
                        aria-pressed={active}
                        onClick={() => handleToggleSplitAlpn(token)}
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
              <div className="flex flex-col gap-2 sm:col-span-2">
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <FormField
                    id={`${idPrefix}-split-reality-pbk`}
                    label={t('cores.xrayForm.splitRealityPublicKey')}
                  >
                    <TextInput
                      id={`${idPrefix}-split-reality-pbk`}
                      monospace
                      value={dl.reality_public_key}
                      onChange={(e) =>
                        onChange((p) => ({
                          ...p,
                          xhttp_download: { ...p.xhttp_download, reality_public_key: e.target.value },
                        }))
                      }
                    />
                  </FormField>
                  <FormField
                    id={`${idPrefix}-split-reality-sid`}
                    label={t('cores.xrayForm.splitRealityShortId')}
                  >
                    <TextInput
                      id={`${idPrefix}-split-reality-sid`}
                      monospace
                      value={dl.reality_short_id}
                      onChange={(e) =>
                        onChange((p) => ({
                          ...p,
                          xhttp_download: { ...p.xhttp_download, reality_short_id: e.target.value },
                        }))
                      }
                    />
                  </FormField>
                  <FormField
                    id={`${idPrefix}-split-reality-spx`}
                    label={t('cores.xrayForm.splitRealitySpiderX')}
                  >
                    <TextInput
                      id={`${idPrefix}-split-reality-spx`}
                      monospace
                      placeholder="/"
                      value={dl.reality_spider_x}
                      onChange={(e) =>
                        onChange((p) => ({
                          ...p,
                          xhttp_download: { ...p.xhttp_download, reality_spider_x: e.target.value },
                        }))
                      }
                    />
                  </FormField>
                </div>
                <span className="type-meta text-fg-muted">{t('cores.xrayForm.splitRealityInheritHint')}</span>
              </div>
            ) : null}
          </div>
        ) : null}
      </div>
    </details>
  );
}
