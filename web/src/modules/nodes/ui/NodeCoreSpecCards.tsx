import { useMemo } from 'react';
import type { ChainDTO, NodeConfigSnapshotDTO, NodeDTO } from '@/api/types';
import { formatHostPort } from '@/common/format';
import { Pill } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  computeActiveHAProxyRoutes,
  resolveHAProxyFormValues,
  resolveXrayFormValues,
} from '../model/nodeCoreModel';
import { HAProxyActiveRoutesTable } from './NodeConfigWorkbench/HAProxyRoutingSection';
import { CopyableSpecValue, SpecCard, SpecRow, XrayTlsNoneSpecRows } from './NodeCoreReadOnlyParts';

function truncateMiddle(value: string, head = 16, tail = 6): string {
  if (value.length <= head + tail + 1) return value;
  return `${value.slice(0, head)}…${value.slice(-tail)}`;
}

export interface NodeXraySpecViewProps {
  node: NodeDTO;
  snapshot?: NodeConfigSnapshotDTO;
  nodes?: readonly NodeDTO[];
}

export function NodeXraySpecView({ node, snapshot, nodes = [] }: NodeXraySpecViewProps) {
  const { t } = useI18n();
  const values = useMemo(
    () => resolveXrayFormValues(node, snapshot?.core_config ?? node.core_config ?? {}),
    [node, snapshot?.core_config],
  );

  const showXhttp = values.client_transport === 'xhttp' || values.transit_transport === 'xhttp';
  const targetDest =
    values.reality_dest.trim() ||
    (values.reality_mode === 'self_steal' ? formatHostPort('127.0.0.1', values.cover_tls_port) : '—');
  const realityModeLabel =
    values.reality_mode === 'external'
      ? t('cores.xrayForm.realityExternal')
      : t('cores.xrayForm.realitySelfSteal');

  const keepaliveParts: string[] = [];
  if (values.xmux_h_keep_alive_period) keepaliveParts.push(`XMux ${values.xmux_h_keep_alive_period}s`);
  if (values.sockopt_tcp_keep_alive_interval) {
    keepaliveParts.push(`TCP ${values.sockopt_tcp_keep_alive_interval}s`);
  }
  const keepaliveValue =
    keepaliveParts.length > 0 ? keepaliveParts.join(' · ') : t('nodes.coreTab.defaultValue');

  const xmuxParts: string[] = [];
  if (values.xmux_max_concurrency) xmuxParts.push(`${values.xmux_max_concurrency} conc`);
  if (values.xmux_max_connections) xmuxParts.push(`${values.xmux_max_connections} conn`);
  const xmuxPoolValue = xmuxParts.length > 0 ? xmuxParts.join(' · ') : t('nodes.coreTab.defaultValue');

  const domainStrategyValue =
    values.domain_strategy === 'auto' ? t('nodes.coreTab.autoValue') : values.domain_strategy;

  const sniffingValue =
    values.sniffing_enabled === 'false'
      ? t('nodes.coreTab.offValue')
      : values.sniffing_dest_override.length > 0
        ? `${values.sniffing_dest_override.join(', ')}${values.sniffing_route_only ? ' · routeOnly' : ''}`
        : values.sniffing_enabled === 'true'
          ? t('nodes.coreTab.onValue')
          : t('nodes.coreTab.autoValue');

  const blockPrivateValue =
    values.block_private_ips === 'true'
      ? t('nodes.coreTab.onValue')
      : values.block_private_ips === 'false'
        ? t('nodes.coreTab.offValue')
        : t('nodes.coreTab.autoValue');

  const sockoptFlags: string[] = [];
  if (values.sockopt_tcp_fast_open) sockoptFlags.push('TFO');
  if (values.sockopt_accept_proxy_protocol) sockoptFlags.push('PROXY v2');
  const sockoptFlagsValue =
    sockoptFlags.length > 0 ? sockoptFlags.join(' · ') : t('nodes.coreTab.defaultValue');

  const shortIdsText = values.short_ids.join(', ');
  const isReality = values.security_mode === 'reality';
  const splitTargetLabel = (() => {
    if (!values.xhttp_download.enabled) return '';
    if (values.xhttp_download.target_mode === 'node') {
      const target = nodes.find((n) => n.id === values.xhttp_download.node_id);
      return t('nodes.coreTab.xhttpSplitNodeValue', {
        name: target?.name ?? `#${values.xhttp_download.node_id ?? '?'}`,
      });
    }
    return t('nodes.coreTab.xhttpSplitExplicitValue', {
      address: values.xhttp_download.address || '—',
      port: values.xhttp_download.port ?? 443,
    });
  })();

  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <SpecCard title={t('nodes.coreTab.transportProtocolTitle')}>
          <dl className="flex flex-col">
            <SpecRow label={t('cores.xrayForm.clientTransport')}>
              <Pill size="sm" translate="no" className="mono bg-teal-tint text-series-teal">
                {values.client_transport}
              </Pill>
            </SpecRow>
            <SpecRow label={t('cores.xrayForm.transitTransport')}>
              <Pill size="sm" translate="no" className="mono bg-teal-tint text-series-teal">
                {values.transit_transport}
              </Pill>
            </SpecRow>
            <SpecRow label={t('cores.xrayForm.clientFingerprint')}>
              <span translate="no" className="type-mono-sm text-fg">
                {values.client_fingerprint}
              </span>
            </SpecRow>

            {showXhttp ? (
              <>
                <SpecRow label={t('cores.xrayForm.xhttpPath')}>
                  <CopyableSpecValue label={t('cores.xrayForm.xhttpPath')} value={values.xhttp_path} />
                </SpecRow>
                <SpecRow label={t('cores.xrayForm.xhttpMode')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {values.xhttp_mode}
                  </span>
                </SpecRow>
                {values.xhttp_host ? (
                  <SpecRow label={t('cores.xrayForm.xhttpHost')}>
                    <CopyableSpecValue label={t('cores.xrayForm.xhttpHost')} value={values.xhttp_host} />
                  </SpecRow>
                ) : null}
                {splitTargetLabel ? (
                  <SpecRow label={t('nodes.coreTab.xhttpSplitLabel')}>
                    <Pill size="sm" translate="no" className="mono bg-teal-tint text-series-teal">
                      {splitTargetLabel}
                    </Pill>
                  </SpecRow>
                ) : null}
                <SpecRow label={t('nodes.coreTab.paddingSpiderLabel')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {isReality ? `${values.x_padding_bytes} · ${values.spider_x}` : values.x_padding_bytes}
                  </span>
                </SpecRow>
              </>
            ) : null}

            {values.client_transport === 'ws' ? (
              <>
                <SpecRow label={t('cores.xrayForm.wsPath')}>
                  <CopyableSpecValue label={t('cores.xrayForm.wsPath')} value={values.ws_path} />
                </SpecRow>
                <SpecRow label={t('cores.xrayForm.wsHost')}>
                  <CopyableSpecValue label={t('cores.xrayForm.wsHost')} value={values.ws_host} />
                </SpecRow>
              </>
            ) : null}

            {values.client_transport === 'grpc' ? (
              <SpecRow label={t('cores.xrayForm.grpcServiceName')}>
                <CopyableSpecValue
                  label={t('cores.xrayForm.grpcServiceName')}
                  value={values.grpc_service_name}
                />
              </SpecRow>
            ) : null}

            {values.client_transport === 'httpupgrade' ? (
              <>
                <SpecRow label={t('cores.xrayForm.httpupgradePath')}>
                  <CopyableSpecValue
                    label={t('cores.xrayForm.httpupgradePath')}
                    value={values.httpupgrade_path}
                  />
                </SpecRow>
                <SpecRow label={t('cores.xrayForm.httpupgradeHost')}>
                  <CopyableSpecValue
                    label={t('cores.xrayForm.httpupgradeHost')}
                    value={values.httpupgrade_host}
                  />
                </SpecRow>
              </>
            ) : null}
          </dl>
        </SpecCard>

        <SpecCard
          title={isReality ? t('nodes.coreTab.realityPortsTitle') : t('nodes.coreTab.securityPortsTitle')}
        >
          <dl className="flex flex-col">
            {isReality ? (
              <>
                <SpecRow label={t('cores.xrayForm.realityMode')}>
                  <span className="text-[0.8125rem] text-fg">{realityModeLabel}</span>
                </SpecRow>
                <SpecRow label={t('cores.xrayForm.realitySni')}>
                  <CopyableSpecValue label={t('cores.xrayForm.realitySni')} value={values.reality_sni} />
                </SpecRow>
                <SpecRow label={t('cores.xrayForm.realityDest')}>
                  <CopyableSpecValue label={t('cores.xrayForm.realityDest')} value={targetDest} />
                </SpecRow>
                <SpecRow label={t('nodes.coreTab.publicKeyLabel')}>
                  <CopyableSpecValue
                    label={t('nodes.coreTab.publicKeyLabel')}
                    value={node.reality_public_key || ''}
                    display={
                      node.reality_public_key ? truncateMiddle(node.reality_public_key, 16, 6) : undefined
                    }
                  />
                </SpecRow>
                <SpecRow label={t('cores.xrayForm.shortIds')}>
                  <CopyableSpecValue label={t('cores.xrayForm.shortIds')} value={shortIdsText} />
                </SpecRow>
              </>
            ) : (
              <XrayTlsNoneSpecRows values={values} node={node} />
            )}
            <SpecRow label={t('nodes.coreTab.portsLabel')}>
              <span translate="no" className="type-mono-sm text-fg">
                {t('nodes.coreTab.portsSummary', {
                  direct: values.direct_port,
                  transit: values.transit_port,
                  cover: values.cover_tls_port,
                })}
              </span>
            </SpecRow>
            <SpecRow label={t('nodes.coreTab.sniMuxLabel')}>
              {values.exit_sni_mux || node.behind_sni_mux ? (
                <Pill size="sm" className="bg-ok-tint text-ok">
                  {t('common.enabled')}
                </Pill>
              ) : (
                <span className="text-[0.8125rem] text-fg-muted">{t('common.disabled')}</span>
              )}
            </SpecRow>
          </dl>
        </SpecCard>
      </div>

      <SpecCard title={t('nodes.coreTab.advancedTuningTitle')}>
        <dl className="grid grid-cols-2 gap-x-6 gap-y-4 sm:grid-cols-3 xl:grid-cols-6 xl:gap-x-0 xl:divide-x xl:divide-line-divider">
          <div className="flex flex-col gap-1 xl:pr-4">
            <dt className="text-[0.75rem] text-fg-muted">{t('nodes.coreTab.keepaliveLabel')}</dt>
            <dd translate="no" className="type-mono-sm font-medium text-fg">
              {keepaliveValue}
            </dd>
          </div>
          <div className="flex flex-col gap-1 xl:px-4">
            <dt className="text-[0.75rem] text-fg-muted">{t('nodes.coreTab.xmuxPoolLabel')}</dt>
            <dd translate="no" className="type-mono-sm font-medium text-fg">
              {xmuxPoolValue}
            </dd>
          </div>
          <div className="flex flex-col gap-1 xl:px-4">
            <dt className="text-[0.75rem] text-fg-muted">{t('nodes.coreTab.domainStrategyLabel')}</dt>
            <dd translate="no" className="type-mono-sm font-medium text-fg">
              {domainStrategyValue}
            </dd>
          </div>
          <div className="flex flex-col gap-1 xl:px-4">
            <dt className="text-[0.75rem] text-fg-muted">{t('nodes.coreTab.sniffingLabel')}</dt>
            <dd translate="no" className="type-mono-sm font-medium text-fg">
              {sniffingValue}
            </dd>
          </div>
          <div className="flex flex-col gap-1 xl:px-4">
            <dt className="text-[0.75rem] text-fg-muted">{t('nodes.coreTab.blockPrivateLabel')}</dt>
            <dd translate="no" className="type-mono-sm font-medium text-fg">
              {blockPrivateValue}
            </dd>
          </div>
          <div className="flex flex-col gap-1 xl:pl-4">
            <dt className="text-[0.75rem] text-fg-muted">{t('nodes.coreTab.sockoptFlagsLabel')}</dt>
            <dd
              translate="no"
              className={
                sockoptFlags.length > 0
                  ? 'type-mono-sm font-medium text-ok'
                  : 'type-mono-sm font-medium text-fg'
              }
            >
              {sockoptFlagsValue}
            </dd>
          </div>
        </dl>
      </SpecCard>
    </div>
  );
}

export interface NodeHAProxySpecViewProps {
  node: NodeDTO;
  snapshot?: NodeConfigSnapshotDTO;
  chains: readonly ChainDTO[];
  nodes: readonly NodeDTO[];
}

export function NodeHAProxySpecView({ node, snapshot, chains, nodes }: NodeHAProxySpecViewProps) {
  const { t } = useI18n();
  const values = useMemo(
    () => resolveHAProxyFormValues(snapshot?.core_config ?? node.core_config ?? {}),
    [node.core_config, snapshot?.core_config],
  );

  const routes = useMemo(
    () =>
      computeActiveHAProxyRoutes({
        nodeId: node.id,
        chains,
        defaultListenPort: values.default_listen_port,
        renderedConfig: snapshot?.rendered_config,
        nodes,
      }),
    [chains, node.id, nodes, snapshot?.rendered_config, values.default_listen_port],
  );

  const bindParts: string[] = [];
  if (values.bind_ipv4) bindParts.push('IPv4 (0.0.0.0)');
  if (values.bind_ipv6) bindParts.push('IPv6 (::: v6only)');

  const sniModeLabel =
    values.sni_routing_mode === 'always'
      ? t('cores.haproxyForm.sniAlways')
      : values.sni_routing_mode === 'off'
        ? t('cores.haproxyForm.sniOff')
        : t('cores.haproxyForm.sniAuto');

  const activeFlags: string[] = [];
  if (values.tcpka) activeFlags.push('TCP Keepalive');
  if (values.splice_auto) activeFlags.push('Kernel Splice');
  if (values.dontlognull) activeFlags.push('Skip Null Probes');
  if (values.tcplog) activeFlags.push('TCP Logging');

  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <SpecCard title={t('nodes.coreTab.frontendsRoutingTitle')}>
          <dl className="flex flex-col">
            <SpecRow label={t('nodes.coreTab.listenPortLabel')}>
              <span translate="no" className="type-mono-sm font-semibold text-fg">
                :{values.default_listen_port}
              </span>
            </SpecRow>
            <SpecRow label={t('nodes.coreTab.bindAddressesLabel')}>
              <span translate="no" className="type-mono-sm text-fg">
                {bindParts.join(' · ') || '—'}
              </span>
            </SpecRow>
            <SpecRow label={t('cores.haproxyForm.sniRoutingMode')}>
              <span className="text-[0.8125rem] text-fg">{sniModeLabel}</span>
            </SpecRow>
            <SpecRow label={t('nodes.coreTab.protocolFlagsLabel')}>
              {activeFlags.length > 0 ? (
                <div className="flex flex-wrap justify-end gap-1.5">
                  {activeFlags.map((flag) => (
                    <Pill key={flag} size="xs" className="border-line-hairline bg-input text-fg-secondary">
                      {flag}
                    </Pill>
                  ))}
                </div>
              ) : (
                <span className="text-[0.8125rem] text-fg-muted">{t('nodes.coreTab.noFlagsActive')}</span>
              )}
            </SpecRow>
            <SpecRow label={t('nodes.coreTab.proxyV2Label')}>
              {values.send_proxy_v2 ? (
                <Pill size="sm" className="bg-ok-tint text-ok">
                  {t('common.enabled')}
                </Pill>
              ) : (
                <span className="text-[0.8125rem] text-fg-muted">{t('common.disabled')}</span>
              )}
            </SpecRow>
          </dl>
        </SpecCard>

        <SpecCard title={t('nodes.coreTab.limitsTimeoutsTitle')}>
          <dl className="flex flex-col">
            <SpecRow label={t('cores.haproxyForm.maxconn')}>
              <span translate="no" className="type-mono-sm num text-fg">
                {values.maxconn.toLocaleString('en-US')}
              </span>
            </SpecRow>
            <SpecRow label={t('cores.haproxyForm.timeoutConnectMs')}>
              <span translate="no" className="type-mono-sm num text-fg">
                {values.timeout_connect_ms.toLocaleString('en-US')} ms
              </span>
            </SpecRow>
            <SpecRow label={t('cores.haproxyForm.timeoutClientSec')}>
              <span translate="no" className="type-mono-sm num text-fg">
                {values.timeout_client_sec.toLocaleString('en-US')} s
              </span>
            </SpecRow>
            <SpecRow label={t('cores.haproxyForm.timeoutServerSec')}>
              <span translate="no" className="type-mono-sm num text-fg">
                {values.timeout_server_sec.toLocaleString('en-US')} s
              </span>
            </SpecRow>
            <SpecRow label={t('cores.haproxyForm.timeoutTunnelSec')}>
              <span translate="no" className="type-mono-sm num text-fg">
                {values.timeout_tunnel_sec.toLocaleString('en-US')} s
              </span>
            </SpecRow>
          </dl>
        </SpecCard>
      </div>

      <SpecCard title={t('nodes.coreTab.activeSniRoutesTitle')}>
        <HAProxyActiveRoutesTable routes={routes} hideHeader />
      </SpecCard>
    </div>
  );
}
