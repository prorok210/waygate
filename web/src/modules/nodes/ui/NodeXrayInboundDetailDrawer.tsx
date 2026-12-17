import { Link } from '@tanstack/react-router';
import type { ChainDTO, ClientInboundDescriptor, NodeDTO, XrayClientInboundConfig } from '@/api/types';
import { cn } from '@/common/cn';
import { formatHostPort } from '@/common/format';
import { Drawer, NavChains, Pill } from '@/common/ui';
import { useI18n, type TranslateFn } from '@/i18n';
import {
  resolveXraySecurityValues,
  type XrayResolvedConfig,
  type XraySplitDownloadValues,
} from '../model/nodeCoreModel';
import { getProtocolToneClass } from '../model/transportTone';
import { CopyableSpecValue, SpecRow } from './NodeCoreReadOnlyParts';

export interface NodeXrayInboundDetailDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  inbound: ClientInboundDescriptor | null;
  primaryValues: XrayResolvedConfig;
  namedCfg?: XrayClientInboundConfig;
  boundChains: readonly ChainDTO[];
  node: NodeDTO;
  nodes: readonly NodeDTO[];
}

function isDomainHostname(host: string): boolean {
  const trimmed = host.trim();
  if (!trimmed || trimmed.includes(':')) return false;
  return !/^\d{1,3}(\.\d{1,3}){3}$/.test(trimmed);
}

function formatEndpoint(host: string, port?: number): string {
  const trimmed = host.trim();
  if (!trimmed) return '';
  if (!port) return trimmed;
  const wrapped = trimmed.includes(':') && !trimmed.startsWith('[') ? `[${trimmed}]` : trimmed;
  return `${wrapped}:${port}`;
}

function formatSplitLabel(
  dl: XraySplitDownloadValues,
  nodes: readonly NodeDTO[],
  t: TranslateFn,
): string | null {
  if (!dl.enabled) return null;
  if (dl.target_mode === 'node') {
    const target = nodes.find((n) => n.id === dl.node_id);
    return t('nodes.coreTab.xhttpSplitNodeValue', {
      name: target?.name ?? `#${dl.node_id ?? '?'}`,
    });
  }
  return t('nodes.coreTab.xhttpSplitExplicitValue', {
    address: dl.address || '—',
    port: dl.port ?? 443,
  });
}

export function NodeXrayInboundDetailDrawer({
  open,
  onOpenChange,
  inbound,
  primaryValues,
  namedCfg,
  boundChains,
  node,
  nodes,
}: NodeXrayInboundDetailDrawerProps) {
  const { t } = useI18n();
  if (!inbound) return null;

  const isPrimary = inbound.is_default || !inbound.tag;
  const displayTag = isPrimary ? 'default' : inbound.tag;
  const secValues = isPrimary
    ? primaryValues
    : resolveXraySecurityValues((namedCfg ?? {}) as unknown as Record<string, unknown>);
  const secMode = isPrimary ? primaryValues.security_mode : inbound.security_mode || secValues.security_mode;
  const transport = isPrimary ? primaryValues.client_transport : inbound.transport;

  const securityLabel =
    secMode === 'tls'
      ? t('cores.xrayForm.securityModeTls')
      : secMode === 'none'
        ? t('cores.xrayForm.securityModeNone')
        : t('cores.xrayForm.securityModeReality');

  const realityMode = isPrimary
    ? primaryValues.reality_mode
    : namedCfg?.reality_mode || primaryValues.reality_mode;
  const realitySni = (
    isPrimary ? primaryValues.reality_sni : namedCfg?.reality_sni || inbound.sni || primaryValues.reality_sni
  ).trim();
  const realityDest = isPrimary
    ? primaryValues.reality_dest.trim() ||
      (realityMode === 'self_steal' ? formatHostPort('127.0.0.1', primaryValues.cover_tls_port) : '')
    : (namedCfg?.reality_dest ?? '').trim() ||
      (realityMode === 'self_steal'
        ? formatHostPort('127.0.0.1', namedCfg?.cover_tls_port || primaryValues.cover_tls_port)
        : '');

  const cdnHost = (isPrimary ? primaryValues.cdn_host : namedCfg?.cdn_host || inbound.cdn_host || '').trim();
  const cdnPort = isPrimary ? primaryValues.cdn_port : (namedCfg?.cdn_port ?? inbound.cdn_port);
  const effectiveTlsSni =
    (isPrimary ? primaryValues.tls_sni : namedCfg?.tls_sni || inbound.sni || '').trim() ||
    node.public_domain?.trim() ||
    (isDomainHostname(cdnHost) ? cdnHost : '');
  const tlsCert = (
    isPrimary ? primaryValues.tls_cert_file : namedCfg?.tls_cert_file || primaryValues.tls_cert_file
  ).trim();

  const xhttpPath = (isPrimary ? primaryValues.xhttp_path : namedCfg?.xhttp_path || '/xhttp').trim();
  const xhttpMode = (isPrimary ? primaryValues.xhttp_mode : namedCfg?.xhttp_mode || 'stream-one').trim();
  const xhttpHost = (isPrimary ? primaryValues.xhttp_host : namedCfg?.xhttp_host || '').trim();
  const xPadding = (isPrimary ? primaryValues.x_padding_bytes : namedCfg?.x_padding_bytes || '').trim();
  const spiderX = (isPrimary ? primaryValues.spider_x : namedCfg?.spider_x || primaryValues.spider_x).trim();
  const fingerprint = (
    isPrimary
      ? primaryValues.client_fingerprint
      : namedCfg?.client_fingerprint || primaryValues.client_fingerprint
  ).trim();
  const splitLabel = transport === 'xhttp' ? formatSplitLabel(secValues.xhttp_download, nodes, t) : null;
  const acceptProxy = isPrimary
    ? primaryValues.sockopt_accept_proxy_protocol
    : inbound.accept_proxy_protocol === true;

  return (
    <Drawer
      open={open}
      onOpenChange={onOpenChange}
      width={480}
      title={t('nodes.coreTab.clientInboundsDrawerTitle', { tag: displayTag })}
      subtitle={inbound.label || t('nodes.coreTab.clientInboundsDrawerSubtitle')}
      closeLabel={t('common.dialog.closeAria')}
    >
      <div data-testid="node-inbound-detail-drawer" className="flex flex-col gap-5">
        <dl className="flex flex-col">
          <SpecRow label={t('cores.xrayForm.inboundsFieldPort')}>
            <span translate="no" className="type-mono-sm font-medium text-fg tabular-nums">
              :{inbound.listen_port}
            </span>
          </SpecRow>
          <SpecRow label={t('cores.xrayForm.clientTransport')}>
            <Pill
              size="sm"
              translate="no"
              className={cn('mono border-transparent', getProtocolToneClass(transport))}
            >
              {transport}
            </Pill>
          </SpecRow>
          <SpecRow label={t('cores.xrayForm.securityModeLabel')}>
            <Pill
              size="sm"
              className={
                secMode === 'none'
                  ? 'border-transparent bg-warn-tint text-warn'
                  : 'border-line-hairline bg-input text-fg'
              }
            >
              {securityLabel}
            </Pill>
          </SpecRow>

          {secMode === 'reality' ? (
            <>
              <SpecRow label={t('cores.xrayForm.realityMode')}>
                <span className="text-[0.8125rem] text-fg">
                  {realityMode === 'external'
                    ? t('cores.xrayForm.realityExternal')
                    : t('cores.xrayForm.realitySelfSteal')}
                </span>
              </SpecRow>
              {realitySni ? (
                <SpecRow label={t('cores.xrayForm.realitySni')}>
                  <CopyableSpecValue label={t('cores.xrayForm.realitySni')} value={realitySni} />
                </SpecRow>
              ) : null}
              {realityDest ? (
                <SpecRow label={t('cores.xrayForm.realityDest')}>
                  <CopyableSpecValue label={t('cores.xrayForm.realityDest')} value={realityDest} />
                </SpecRow>
              ) : null}
              {spiderX ? (
                <SpecRow label={t('cores.xrayForm.spiderX')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {spiderX}
                  </span>
                </SpecRow>
              ) : null}
            </>
          ) : secMode === 'tls' ? (
            <>
              {effectiveTlsSni ? (
                <SpecRow label={t('cores.xrayForm.tlsSni')}>
                  <CopyableSpecValue label={t('cores.xrayForm.tlsSni')} value={effectiveTlsSni} />
                </SpecRow>
              ) : null}
              {tlsCert ? (
                <SpecRow label={t('cores.xrayForm.tlsCertFile')}>
                  <CopyableSpecValue label={t('cores.xrayForm.tlsCertFile')} value={tlsCert} />
                </SpecRow>
              ) : null}
              {secValues.tls_alpn.length > 0 ? (
                <SpecRow label={t('cores.xrayForm.tlsAlpn')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {secValues.tls_alpn.join(', ')}
                  </span>
                </SpecRow>
              ) : null}
              {secValues.tls_reject_unknown_sni ? (
                <SpecRow label={t('cores.xrayForm.tlsRejectUnknownSni')}>
                  <Pill size="sm" className="border-transparent bg-ok-tint text-ok">
                    {t('common.enabled')}
                  </Pill>
                </SpecRow>
              ) : null}
              {cdnHost ? (
                <SpecRow label={t('nodes.coreTab.externalHostLabel')}>
                  <CopyableSpecValue
                    label={t('nodes.coreTab.externalHostLabel')}
                    value={formatEndpoint(cdnHost, cdnPort)}
                  />
                </SpecRow>
              ) : null}
            </>
          ) : (
            <>
              <SpecRow label={t('nodes.coreTab.loopbackListenLabel')}>
                <CopyableSpecValue
                  label={t('nodes.coreTab.loopbackListenLabel')}
                  value={formatEndpoint(
                    isPrimary ? primaryValues.none_listen_addr : secValues.none_listen_addr,
                    isPrimary ? primaryValues.direct_port : inbound.listen_port,
                  )}
                />
              </SpecRow>
              <SpecRow label={t('nodes.coreTab.externalHostLabel')}>
                <CopyableSpecValue
                  label={t('nodes.coreTab.externalHostLabel')}
                  value={formatEndpoint(cdnHost || node.public_domain?.trim() || '', cdnPort ?? 443)}
                />
              </SpecRow>
              {secValues.tls_alpn.length > 0 ? (
                <SpecRow label={t('cores.xrayForm.tlsAlpn')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {secValues.tls_alpn.join(', ')}
                  </span>
                </SpecRow>
              ) : null}
            </>
          )}

          {transport === 'xhttp' ? (
            <>
              <SpecRow label={t('cores.xrayForm.xhttpPath')}>
                <CopyableSpecValue label={t('cores.xrayForm.xhttpPath')} value={xhttpPath} />
              </SpecRow>
              <SpecRow label={t('cores.xrayForm.xhttpMode')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {xhttpMode}
                </span>
              </SpecRow>
              {xhttpHost ? (
                <SpecRow label={t('cores.xrayForm.xhttpHost')}>
                  <CopyableSpecValue label={t('cores.xrayForm.xhttpHost')} value={xhttpHost} />
                </SpecRow>
              ) : null}
              {xPadding ? (
                <SpecRow label={t('cores.xrayForm.xPaddingBytes')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {xPadding}
                  </span>
                </SpecRow>
              ) : null}
              {splitLabel ? (
                <SpecRow label={t('nodes.coreTab.xhttpSplitLabel')}>
                  <Pill
                    size="sm"
                    translate="no"
                    className="mono border-transparent bg-teal-tint text-series-teal"
                  >
                    {splitLabel}
                  </Pill>
                </SpecRow>
              ) : null}
            </>
          ) : transport === 'ws' ? (
            <>
              <SpecRow label={t('cores.xrayForm.wsPath')}>
                <CopyableSpecValue
                  label={t('cores.xrayForm.wsPath')}
                  value={isPrimary ? primaryValues.ws_path : namedCfg?.ws_path || '/ws'}
                />
              </SpecRow>
              {(isPrimary ? primaryValues.ws_host : namedCfg?.ws_host) ? (
                <SpecRow label={t('cores.xrayForm.wsHost')}>
                  <CopyableSpecValue
                    label={t('cores.xrayForm.wsHost')}
                    value={(isPrimary ? primaryValues.ws_host : namedCfg?.ws_host) || ''}
                  />
                </SpecRow>
              ) : null}
            </>
          ) : transport === 'grpc' ? (
            <SpecRow label={t('cores.xrayForm.grpcServiceName')}>
              <CopyableSpecValue
                label={t('cores.xrayForm.grpcServiceName')}
                value={isPrimary ? primaryValues.grpc_service_name : namedCfg?.grpc_service_name || ''}
              />
            </SpecRow>
          ) : transport === 'httpupgrade' ? (
            <>
              <SpecRow label={t('cores.xrayForm.httpupgradePath')}>
                <CopyableSpecValue
                  label={t('cores.xrayForm.httpupgradePath')}
                  value={
                    isPrimary ? primaryValues.httpupgrade_path : namedCfg?.httpupgrade_path || '/httpupgrade'
                  }
                />
              </SpecRow>
              {(isPrimary ? primaryValues.httpupgrade_host : namedCfg?.httpupgrade_host) ? (
                <SpecRow label={t('cores.xrayForm.httpupgradeHost')}>
                  <CopyableSpecValue
                    label={t('cores.xrayForm.httpupgradeHost')}
                    value={(isPrimary ? primaryValues.httpupgrade_host : namedCfg?.httpupgrade_host) || ''}
                  />
                </SpecRow>
              ) : null}
            </>
          ) : null}

          {fingerprint ? (
            <SpecRow label={t('cores.xrayForm.clientFingerprint')}>
              <span translate="no" className="type-mono-sm text-fg">
                {fingerprint}
              </span>
            </SpecRow>
          ) : null}

          <SpecRow label={t('nodes.coreTab.sniMuxLabel')}>
            <span
              className={
                inbound.behind_sni_mux ? 'text-[0.8125rem] text-ok' : 'text-[0.8125rem] text-fg-muted'
              }
            >
              {inbound.behind_sni_mux ? t('common.enabled') : t('common.disabled')}
            </span>
          </SpecRow>
          <SpecRow label={t('cores.xrayForm.inboundsFieldAcceptProxy')}>
            <span className={acceptProxy ? 'text-[0.8125rem] text-ok' : 'text-[0.8125rem] text-fg-muted'}>
              {acceptProxy ? t('common.enabled') : t('common.disabled')}
            </span>
          </SpecRow>
          <SpecRow label={t('nodes.coreTab.clientInboundsChainsLabel')}>
            {boundChains.length === 0 ? (
              <span className="text-[0.8125rem] text-fg-muted">
                {t('nodes.coreTab.clientInboundsUnbound')}
              </span>
            ) : (
              <div className="flex flex-wrap justify-end gap-1.5">
                {boundChains.map((chain) => (
                  <Link
                    key={chain.id}
                    to="/chains/$id"
                    params={{ id: String(chain.id) }}
                    className="waygate-pill inline-flex h-6 items-center gap-1.5 rounded-sm bg-accent-tint px-2 text-[0.75rem] font-medium text-accent-signal hover:bg-elevated-hover"
                  >
                    <NavChains size={12} className="shrink-0 opacity-85" aria-hidden="true" />
                    <span translate="no">{chain.name}</span>
                  </Link>
                ))}
              </div>
            )}
          </SpecRow>
        </dl>
      </div>
    </Drawer>
  );
}
