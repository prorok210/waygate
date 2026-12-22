import { useMemo } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Pill } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  computeActiveHAProxyRoutes,
  resolveHAProxyFormValues,
  resolveXrayFormValues,
} from '../model/nodeCoreModel';
import { getProtocolToneClass } from '@/modules/nodes';
import { HAProxyActiveRoutesTable } from './NodeConfigWorkbench/HAProxyRoutingSection';
import { CopyableSpecValue, SpecCard, SpecRow } from './NodeCoreReadOnlyParts';
import { NodeTransitInboundsSpecCard } from './NodeTransitInboundsSpecCard';
import { NodeXrayInboundsSpecCard } from './NodeXrayInboundsSpecCard';

function truncateMiddle(value: string, head = 16, tail = 6): string {
  if (value.length <= head + tail + 1) return value;
  return `${value.slice(0, head)}…${value.slice(-tail)}`;
}

export interface NodeXraySpecViewProps {
  node: Schemas['NodeDTO'];
  snapshot?: Schemas['NodeConfigSnapshotDTO'];
  chains?: readonly Schemas['ChainDTO'][];
  nodes?: readonly Schemas['NodeDTO'][];
}

export function NodeXraySpecView({ node, snapshot, chains = [], nodes = [] }: NodeXraySpecViewProps) {
  const { t } = useI18n();
  const coreConfig = useMemo(
    () => snapshot?.core_config ?? node.core_config ?? {},
    [node.core_config, snapshot?.core_config],
  );
  const values = useMemo(() => resolveXrayFormValues(node, coreConfig), [node, coreConfig]);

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
        : t('cores.xrayForm.modeAutoExit');

  const shortIdsText = values.short_ids.join(', ');

  return (
    <div className="flex flex-col gap-4">
      <NodeXrayInboundsSpecCard node={node} coreConfig={coreConfig} chains={chains} nodes={nodes} />
      <NodeTransitInboundsSpecCard coreKind="xray" node={node} coreConfig={coreConfig} chains={chains} />

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <SpecCard title={t('cores.xrayForm.transitIdentityTitle')}>
          <dl className="flex flex-col">
            <SpecRow label={t('cores.xrayForm.transitTransport')}>
              <Pill
                size="sm"
                translate="no"
                className={cn('mono border-transparent', getProtocolToneClass(values.transit_transport))}
              >
                {values.transit_transport}
              </Pill>
            </SpecRow>
            <SpecRow label={t('cores.xrayForm.transitSecurityModeLabel')}>
              <Pill size="sm" translate="no" className="mono border-transparent bg-capsule text-fg">
                {values.transit_security_mode}
              </Pill>
            </SpecRow>
            <SpecRow label={t('cores.xrayForm.transitPort')}>
              <span translate="no" className="type-mono-sm text-fg tabular-nums">
                :{values.transit_port}
              </span>
            </SpecRow>
            {values.transit_transport === 'ws' && (values.transit_ws_path || values.transit_ws_host) ? (
              <SpecRow label={t('cores.xrayForm.transitWsPath')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {values.transit_ws_path || '/ws'}
                  {values.transit_ws_host ? ` · ${values.transit_ws_host}` : ''}
                </span>
              </SpecRow>
            ) : null}
            {values.transit_transport === 'grpc' && values.transit_grpc_service_name ? (
              <SpecRow label={t('cores.xrayForm.transitGrpcServiceName')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {values.transit_grpc_service_name}
                </span>
              </SpecRow>
            ) : null}
            {values.transit_transport === 'httpupgrade' &&
            (values.transit_httpupgrade_path || values.transit_httpupgrade_host) ? (
              <SpecRow label={t('cores.xrayForm.transitHttpUpgradePath')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {values.transit_httpupgrade_path || '/httpupgrade'}
                  {values.transit_httpupgrade_host ? ` · ${values.transit_httpupgrade_host}` : ''}
                </span>
              </SpecRow>
            ) : null}
            {values.transit_transport === 'xhttp' &&
            (values.transit_xhttp_path || values.transit_xhttp_mode || values.transit_xhttp_host) ? (
              <SpecRow label={t('cores.xrayForm.transitXhttpPath')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {values.transit_xhttp_path || values.xhttp_path}
                  {values.transit_xhttp_mode ? ` · ${values.transit_xhttp_mode}` : ''}
                  {values.transit_xhttp_host ? ` · ${values.transit_xhttp_host}` : ''}
                </span>
              </SpecRow>
            ) : null}
            {values.transit_security_mode === 'none' ? (
              <SpecRow label={t('cores.xrayForm.transitNoneListenAddr')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {values.transit_none_listen_addr}
                </span>
              </SpecRow>
            ) : null}
            {values.transit_security_mode !== 'reality' && values.transit_sni ? (
              <SpecRow label={t('cores.xrayForm.transitTlsSni')}>
                <CopyableSpecValue label={t('cores.xrayForm.transitTlsSni')} value={values.transit_sni} />
              </SpecRow>
            ) : null}
            {values.transit_security_mode === 'tls' ? (
              <SpecRow label={t('cores.xrayForm.tlsCertSourceLabel')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {values.transit_tls_cert_source === 'managed_acme'
                    ? `managed_acme (${values.transit_tls_acme_challenge || 'dns01'})`
                    : 'custom'}
                </span>
              </SpecRow>
            ) : null}
            {values.transit_cdn_host || values.transit_cdn_port ? (
              <SpecRow label={t('cores.xrayForm.transitCdnHost')}>
                <CopyableSpecValue
                  label={t('cores.xrayForm.transitCdnHost')}
                  value={`${values.transit_cdn_host || node.public_domain || '—'}${values.transit_cdn_port ? `:${values.transit_cdn_port}` : ''}`}
                />
              </SpecRow>
            ) : null}
            {values.transit_alpn.length > 0 ? (
              <SpecRow label={t('cores.xrayForm.transitTlsAlpn')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {values.transit_alpn.join(', ')}
                </span>
              </SpecRow>
            ) : null}
            <SpecRow label={t('cores.xrayForm.coverTlsPort')}>
              <span translate="no" className="type-mono-sm text-fg tabular-nums">
                :{values.cover_tls_port}
              </span>
            </SpecRow>
            <SpecRow label={t('nodes.coreTab.publicKeyLabel')}>
              <CopyableSpecValue
                label={t('nodes.coreTab.publicKeyLabel')}
                value={node.reality_public_key || ''}
                display={node.reality_public_key ? truncateMiddle(node.reality_public_key, 16, 6) : undefined}
              />
            </SpecRow>
            <SpecRow label={t('cores.xrayForm.nodeDefaultRealitySni')}>
              <CopyableSpecValue
                label={t('cores.xrayForm.nodeDefaultRealitySni')}
                value={values.reality_sni}
              />
            </SpecRow>
            <SpecRow label={t('cores.xrayForm.nodeDefaultShortIds')}>
              <CopyableSpecValue label={t('cores.xrayForm.nodeDefaultShortIds')} value={shortIdsText} />
            </SpecRow>
            <SpecRow label={t('cores.xrayForm.nodeDefaultFingerprint')}>
              <span translate="no" className="type-mono-sm text-fg">
                {values.client_fingerprint}
              </span>
            </SpecRow>
          </dl>
        </SpecCard>

        <SpecCard title={t('nodes.coreTab.advancedTuningTitle')}>
          <dl className="flex flex-col">
            <SpecRow label={t('nodes.coreTab.keepaliveLabel')}>
              <span
                translate={keepaliveParts.length > 0 ? 'no' : undefined}
                className={
                  keepaliveParts.length > 0 ? 'type-mono-sm text-fg' : 'text-[0.8125rem] text-fg-secondary'
                }
              >
                {keepaliveValue}
              </span>
            </SpecRow>
            <SpecRow label={t('nodes.coreTab.xmuxPoolLabel')}>
              <span
                translate={xmuxParts.length > 0 ? 'no' : undefined}
                className={
                  xmuxParts.length > 0 ? 'type-mono-sm text-fg' : 'text-[0.8125rem] text-fg-secondary'
                }
              >
                {xmuxPoolValue}
              </span>
            </SpecRow>
            <SpecRow label={t('cores.xrayForm.sockoptTcpFastOpen')}>
              {values.sockopt_tcp_fast_open ? (
                <Pill size="sm" className="border-transparent bg-ok-tint text-ok">
                  {t('common.enabled')}
                </Pill>
              ) : (
                <span className="text-[0.8125rem] text-fg-muted">{t('common.disabled')}</span>
              )}
            </SpecRow>
            <SpecRow label={t('nodes.coreTab.domainStrategyLabel')}>
              <span
                translate={values.domain_strategy !== 'auto' ? 'no' : undefined}
                className={
                  values.domain_strategy !== 'auto'
                    ? 'type-mono-sm text-fg'
                    : 'text-[0.8125rem] text-fg-secondary'
                }
              >
                {domainStrategyValue}
              </span>
            </SpecRow>
            <SpecRow label={t('nodes.coreTab.sniffingLabel')}>
              <span
                translate={values.sniffing_dest_override.length > 0 ? 'no' : undefined}
                className={
                  values.sniffing_dest_override.length > 0
                    ? 'type-mono-sm text-fg'
                    : 'text-[0.8125rem] text-fg-secondary'
                }
              >
                {sniffingValue}
              </span>
            </SpecRow>
            <SpecRow label={t('nodes.coreTab.blockPrivateLabel')}>
              <span className="text-[0.8125rem] text-fg-secondary">{blockPrivateValue}</span>
            </SpecRow>
          </dl>
        </SpecCard>
      </div>
    </div>
  );
}

export interface NodeHAProxySpecViewProps {
  node: Schemas['NodeDTO'];
  snapshot?: Schemas['NodeConfigSnapshotDTO'];
  chains: readonly Schemas['ChainDTO'][];
  nodes: readonly Schemas['NodeDTO'][];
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
                {values.timeout_connect_ms.toLocaleString('en-US')} {t('common.unitMs')}
              </span>
            </SpecRow>
            <SpecRow label={t('cores.haproxyForm.timeoutClientSec')}>
              <span translate="no" className="type-mono-sm num text-fg">
                {values.timeout_client_sec.toLocaleString('en-US')} {t('common.unitSec')}
              </span>
            </SpecRow>
            <SpecRow label={t('cores.haproxyForm.timeoutServerSec')}>
              <span translate="no" className="type-mono-sm num text-fg">
                {values.timeout_server_sec.toLocaleString('en-US')} {t('common.unitSec')}
              </span>
            </SpecRow>
            <SpecRow label={t('cores.haproxyForm.timeoutTunnelSec')}>
              <span translate="no" className="type-mono-sm num text-fg">
                {values.timeout_tunnel_sec.toLocaleString('en-US')} {t('common.unitSec')}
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
