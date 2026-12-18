import { useMemo } from 'react';
import { Link } from '@tanstack/react-router';
import type { ChainDTO, NodeConfigSnapshotDTO, NodeDTO, SingboxInboundConfig } from '@/api/types';
import { cn } from '@/common/cn';
import { NavChains, Pill } from '@/common/ui';
import { useI18n } from '@/i18n';
import { countBoundChainsByInboundTag } from '../model/clientInboundsValidation';
import { parseSingboxClientInbounds, resolveSingboxGlobalValues } from '../model/singboxModel';
import { getProtocolToneClass } from '../model/transportTone';
import { CopyableSpecValue, SpecCard, SpecRow } from './NodeCoreReadOnlyParts';

export interface NodeSingboxSpecViewProps {
  node: NodeDTO;
  snapshot?: NodeConfigSnapshotDTO;
  chains?: readonly ChainDTO[];
  nodes?: readonly NodeDTO[];
}

function formatInboundSummaryFlags(ib: SingboxInboundConfig): string[] {
  const flags: string[] = [];
  if (ib.listen) flags.push(`listen:${ib.listen}`);
  if (ib.accept_proxy_protocol) flags.push('PROXY v2');
  if (ib.protocol === 'hysteria2') {
    if (ib.port_hopping) flags.push(ib.port_hopping);
    if (ib.obfs) flags.push(ib.obfs);
    if (ib.masquerade) flags.push('masquerade');
    if (ib.up_mbps || ib.down_mbps) flags.push(`${ib.up_mbps || 'auto'}/${ib.down_mbps || 'auto'} Mbps`);
    if (ib.ignore_client_bandwidth) flags.push('ignore-client-bw');
  }
  if (ib.protocol === 'tuic') {
    if (ib.congestion_control) flags.push(ib.congestion_control);
    if (ib.zero_rtt_handshake) flags.push('0-RTT');
    if (ib.auth_timeout) flags.push(`auth:${ib.auth_timeout}`);
    if (ib.heartbeat) flags.push(`hb:${ib.heartbeat}`);
  }
  if (ib.protocol === 'anytls') {
    if (ib.padding_scheme?.length) flags.push(`padding:${ib.padding_scheme.length}`);
    if (ib.idle_session_check_interval) flags.push(`check:${ib.idle_session_check_interval}`);
    if (ib.idle_session_timeout) flags.push(`idle:${ib.idle_session_timeout}`);
    if (ib.min_idle_session) flags.push(`min-idle:${ib.min_idle_session}`);
  }
  if (ib.protocol === 'vless') {
    if (ib.transport) flags.push(ib.transport);
    if (ib.reality_mode) flags.push(ib.reality_mode);
    if (ib.client_fingerprint) flags.push(ib.client_fingerprint);
  }
  if (ib.tls_alpn?.length) flags.push(`alpn:${ib.tls_alpn.join(',')}`);
  if (ib.tls_insecure) flags.push('insecure');
  if (ib.cdn_host) flags.push(ib.cdn_port ? `CDN ${ib.cdn_host}:${ib.cdn_port}` : `CDN ${ib.cdn_host}`);
  return flags;
}

export function NodeSingboxSpecView({ node, snapshot, chains = [], nodes = [] }: NodeSingboxSpecViewProps) {
  const { t } = useI18n();
  const coreConfig = useMemo(
    () => snapshot?.core_config ?? node.core_config ?? {},
    [node.core_config, snapshot?.core_config],
  );
  const globals = useMemo(() => resolveSingboxGlobalValues(coreConfig), [coreConfig]);
  const inbounds = useMemo(() => parseSingboxClientInbounds(coreConfig), [coreConfig]);
  const boundByTag = useMemo(
    () => countBoundChainsByInboundTag(node.id, chains, nodes.length > 0 ? nodes : [node]),
    [node, chains, nodes],
  );

  return (
    <div data-testid="node-singbox-spec-view" className="flex flex-col gap-4">
      <SpecCard title={t('nodes.coreTab.clientInboundsTitle')}>
        {inbounds.length === 0 ? (
          <p className="type-meta text-fg-muted">{t('cores.singboxForm.noInboundsHint')}</p>
        ) : (
          <div className="flex flex-col divide-y divide-line-divider">
            {inbounds.map((ib) => {
              const boundChains = boundByTag.get(ib.tag) ?? [];
              const flags = formatInboundSummaryFlags(ib);
              const secMode = (
                ib.security_mode || (ib.protocol === 'vless' ? 'reality' : 'tls')
              ).toUpperCase();
              const sni = ib.tls_sni || ib.reality_sni || node.public_domain || '';
              return (
                <div
                  key={ib.tag}
                  data-testid={`singbox-spec-inbound-${ib.tag}`}
                  className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0"
                >
                  <div className="flex min-w-0 flex-wrap items-center gap-2">
                    <span translate="no" className="type-mono-sm font-semibold text-fg">
                      {ib.tag}
                    </span>
                    <span translate="no" className="type-mono-sm text-fg-secondary tabular-nums">
                      :{ib.port}
                    </span>
                    <Pill
                      size="sm"
                      translate="no"
                      className={cn('mono border-transparent', getProtocolToneClass(ib.protocol))}
                    >
                      {ib.protocol}
                    </Pill>
                    <Pill size="sm" className="border-line-hairline bg-input text-fg-secondary">
                      {secMode}
                    </Pill>
                    {ib.enabled === false ? (
                      <Pill size="sm" className="border-transparent bg-muted-tint text-fg-muted">
                        {t('common.disabled')}
                      </Pill>
                    ) : null}
                    {flags.map((flag) => (
                      <Pill
                        key={flag}
                        size="xs"
                        translate="no"
                        className="mono border-line-hairline bg-input text-fg-muted"
                      >
                        {flag}
                      </Pill>
                    ))}
                  </div>

                  <div className="flex flex-wrap items-center gap-3">
                    {sni ? <CopyableSpecValue label="SNI" value={sni} /> : null}
                    {boundChains.length > 0 ? (
                      <Link
                        to="/chains"
                        search={{ chain: boundChains[0]!.id }}
                        className="inline-flex items-center gap-1 text-[0.75rem] font-medium text-accent-signal hover:underline"
                      >
                        <NavChains size={12} aria-hidden="true" />
                        <span>
                          {t('nodes.coreTab.clientInboundsBoundChains', { count: boundChains.length })}
                        </span>
                      </Link>
                    ) : (
                      <span className="text-[0.75rem] text-fg-muted">
                        {t('nodes.coreTab.clientInboundsUnbound')}
                      </span>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </SpecCard>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <SpecCard title={t('cores.singboxForm.transitRoutingTitle')}>
          <dl className="flex flex-col">
            <SpecRow label={t('cores.xrayForm.transitTransport')}>
              <Pill
                size="sm"
                translate="no"
                className={cn('mono border-transparent', getProtocolToneClass(globals.transit_transport))}
              >
                {globals.transit_transport}
              </Pill>
            </SpecRow>
            <SpecRow label={t('cores.xrayForm.transitPort')}>
              <span translate="no" className="type-mono-sm text-fg tabular-nums">
                :{globals.transit_port}
              </span>
            </SpecRow>
            {globals.transit_transport === 'ws' ? (
              <SpecRow label={t('cores.singboxForm.transitWsPathLabel')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {globals.transit_ws_path}
                </span>
              </SpecRow>
            ) : null}
            {globals.transit_transport === 'grpc' ? (
              <SpecRow label={t('cores.singboxForm.transitGrpcServiceLabel')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {globals.transit_grpc_service_name}
                </span>
              </SpecRow>
            ) : null}
            {node.reality_public_key ? (
              <SpecRow label={t('cores.xrayForm.nodeRealityKeypairTitle')}>
                <CopyableSpecValue label="REALITY Public Key" value={node.reality_public_key} />
              </SpecRow>
            ) : null}
            <SpecRow label={t('nodes.coreTab.domainStrategyLabel')}>
              <span translate="no" className="type-mono-sm text-fg">
                {globals.domain_strategy}
              </span>
            </SpecRow>
          </dl>
        </SpecCard>

        <SpecCard title={t('nodes.coreTab.advancedTuningTitle')}>
          <dl className="flex flex-col">
            <SpecRow label={t('cores.singboxForm.logLevelLabel')}>
              <span translate="no" className="type-mono-sm text-fg">
                {globals.log_level}
              </span>
            </SpecRow>
            <SpecRow label={t('cores.xrayForm.blockPrivateIps')}>
              <span translate="no" className="type-mono-sm text-fg">
                {globals.block_private_ips}
              </span>
            </SpecRow>
            <SpecRow label={t('cores.singboxForm.sniffLabel')}>
              <Pill
                size="sm"
                className={cn(
                  'border-transparent',
                  globals.sniff ? 'bg-ok-tint text-ok' : 'bg-muted-tint text-fg-muted',
                )}
              >
                {globals.sniff ? t('common.enabled') : t('common.disabled')}
              </Pill>
            </SpecRow>
            <SpecRow label={t('nodes.coreSetup.singboxCaps.userStats')}>
              <span translate="no" className="type-mono-sm text-fg">
                127.0.0.1:10085 · 127.0.0.1:9090
              </span>
            </SpecRow>
          </dl>
        </SpecCard>
      </div>
    </div>
  );
}
