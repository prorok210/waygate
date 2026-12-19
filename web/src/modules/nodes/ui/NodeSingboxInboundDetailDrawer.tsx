import { Link } from '@tanstack/react-router';
import type { ChainDTO, NodeDTO, SingboxInboundConfig } from '@/api/types';
import { cn } from '@/common/cn';
import { formatHostPort } from '@/common/format';
import { Drawer, NavChains, Pill } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatSingboxMasqueradeSummary } from '../model/singboxMasquerade';
import { resolveSingboxInboundDisplay } from '../model/singboxModel';
import { getProtocolToneClass } from '../model/transportTone';
import { CopyableSpecValue, SpecRow } from './NodeCoreReadOnlyParts';

function formatEndpoint(host: string, port?: number): string {
  const trimmed = host.trim();
  if (!trimmed) return '';
  if (!port) return trimmed;
  return formatHostPort(trimmed, port);
}

export interface NodeSingboxInboundDetailDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  inbound: SingboxInboundConfig | null;
  boundChains: readonly ChainDTO[];
  node: NodeDTO;
}

export function NodeSingboxInboundDetailDrawer({
  open,
  onOpenChange,
  inbound,
  boundChains,
  node,
}: NodeSingboxInboundDetailDrawerProps) {
  const { t } = useI18n();
  if (!inbound) return null;

  const { secMode, primarySni, cdnHost, isUdp } = resolveSingboxInboundDisplay(inbound, node);
  const securityLabel =
    secMode === 'tls'
      ? t('cores.xrayForm.securityModeTls')
      : secMode === 'none'
        ? t('cores.xrayForm.securityModeNone')
        : t('cores.xrayForm.securityModeReality');

  const realityMode = inbound.reality_mode || 'self_steal';
  const realityDest =
    (inbound.reality_dest ?? '').trim() ||
    (realityMode === 'self_steal' && inbound.cover_tls_port
      ? formatHostPort('127.0.0.1', inbound.cover_tls_port)
      : '');
  const shortIdsText = inbound.short_ids?.length ? inbound.short_ids.join(', ') : '';
  const protoTransport = inbound.protocol === 'vless' ? inbound.transport || 'vision' : '';

  return (
    <Drawer
      open={open}
      onOpenChange={onOpenChange}
      width={480}
      title={t('nodes.coreTab.clientInboundsDrawerTitle', { tag: inbound.tag })}
      subtitle={inbound.label || t('nodes.coreTab.clientInboundsDrawerSubtitle')}
      closeLabel={t('common.dialog.closeAria')}
    >
      <div data-testid="node-singbox-inbound-detail-drawer" className="flex flex-col gap-5">
        <dl className="flex flex-col">
          <SpecRow label={t('cores.xrayForm.inboundsFieldPort')}>
            <div className="flex items-center gap-2">
              <span translate="no" className="type-mono-sm font-medium text-fg tabular-nums">
                :{inbound.port}
              </span>
              <Pill size="xs" translate="no" className="mono border-line-hairline bg-input text-fg-secondary">
                {isUdp ? 'UDP' : 'TCP'}
              </Pill>
            </div>
          </SpecRow>

          <SpecRow label={t('cores.singboxForm.protocolLabel')}>
            <Pill
              size="sm"
              translate="no"
              className={cn('mono border-transparent', getProtocolToneClass(inbound.protocol))}
            >
              {inbound.protocol}
            </Pill>
          </SpecRow>

          {protoTransport ? (
            <SpecRow label={t('cores.xrayForm.clientTransport')}>
              <Pill
                size="sm"
                translate="no"
                className={cn('mono border-transparent', getProtocolToneClass(protoTransport))}
              >
                {protoTransport}
              </Pill>
            </SpecRow>
          ) : null}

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
              {primarySni ? (
                <SpecRow label={t('cores.xrayForm.realitySni')}>
                  <CopyableSpecValue label={t('cores.xrayForm.realitySni')} value={primarySni} />
                </SpecRow>
              ) : null}
              {realityDest ? (
                <SpecRow label={t('cores.xrayForm.realityDest')}>
                  <CopyableSpecValue label={t('cores.xrayForm.realityDest')} value={realityDest} />
                </SpecRow>
              ) : null}
              {inbound.cover_tls_port ? (
                <SpecRow label={t('cores.xrayForm.coverTlsPort')}>
                  <span translate="no" className="type-mono-sm text-fg tabular-nums">
                    :{inbound.cover_tls_port}
                  </span>
                </SpecRow>
              ) : null}
              {shortIdsText ? (
                <SpecRow label={t('cores.xrayForm.shortIds')}>
                  <CopyableSpecValue label={t('cores.xrayForm.shortIds')} value={shortIdsText} />
                </SpecRow>
              ) : null}
            </>
          ) : secMode === 'tls' ? (
            <>
              <SpecRow label={t('cores.xrayForm.tlsCertSourceLabel')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {inbound.tls_cert_source === 'managed_acme'
                    ? `managed_acme (${inbound.tls_acme_challenge || 'dns01'})`
                    : 'custom'}
                </span>
              </SpecRow>
              {primarySni ? (
                <SpecRow label={t('cores.xrayForm.tlsSni')}>
                  <CopyableSpecValue label={t('cores.xrayForm.tlsSni')} value={primarySni} />
                </SpecRow>
              ) : null}
              {inbound.tls_cert_source !== 'managed_acme' && inbound.tls_cert_file ? (
                <SpecRow label={t('cores.xrayForm.tlsCertFile')}>
                  <CopyableSpecValue label={t('cores.xrayForm.tlsCertFile')} value={inbound.tls_cert_file} />
                </SpecRow>
              ) : null}
              {inbound.tls_alpn?.length ? (
                <SpecRow label={t('cores.xrayForm.tlsAlpn')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {inbound.tls_alpn.join(', ')}
                  </span>
                </SpecRow>
              ) : null}
              {inbound.tls_insecure ? (
                <SpecRow label={t('cores.singboxForm.tlsInsecureLabel')}>
                  <Pill size="sm" className="border-transparent bg-warn-tint text-warn">
                    {t('common.enabled')}
                  </Pill>
                </SpecRow>
              ) : null}
              {cdnHost ? (
                <SpecRow label={t('nodes.coreTab.externalHostLabel')}>
                  <CopyableSpecValue
                    label={t('nodes.coreTab.externalHostLabel')}
                    value={formatEndpoint(cdnHost, inbound.cdn_port)}
                  />
                </SpecRow>
              ) : null}
            </>
          ) : (
            <>
              <SpecRow label={t('nodes.coreTab.loopbackListenLabel')}>
                <CopyableSpecValue
                  label={t('nodes.coreTab.loopbackListenLabel')}
                  value={formatEndpoint(inbound.listen || '127.0.0.1', inbound.port)}
                />
              </SpecRow>
              <SpecRow label={t('nodes.coreTab.externalHostLabel')}>
                <CopyableSpecValue
                  label={t('nodes.coreTab.externalHostLabel')}
                  value={formatEndpoint(cdnHost || node.public_domain?.trim() || '', inbound.cdn_port ?? 443)}
                />
              </SpecRow>
              {inbound.tls_sni ? (
                <SpecRow label={t('cores.xrayForm.tlsSni')}>
                  <CopyableSpecValue label={t('cores.xrayForm.tlsSni')} value={inbound.tls_sni} />
                </SpecRow>
              ) : null}
              {inbound.tls_alpn?.length ? (
                <SpecRow label={t('cores.xrayForm.tlsAlpn')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {inbound.tls_alpn.join(', ')}
                  </span>
                </SpecRow>
              ) : null}
            </>
          )}

          {inbound.protocol === 'hysteria2' ? (
            <>
              {inbound.port_hopping ? (
                <SpecRow label={t('cores.singboxForm.portHoppingLabel')}>
                  <CopyableSpecValue
                    label={t('cores.singboxForm.portHoppingLabel')}
                    value={inbound.port_hopping}
                  />
                </SpecRow>
              ) : null}
              {inbound.obfs ? (
                <SpecRow label={t('cores.singboxForm.obfsLabel')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {inbound.obfs}
                  </span>
                </SpecRow>
              ) : null}
              {inbound.masquerade ? (
                <SpecRow label={t('cores.singboxForm.masqueradeLabel')}>
                  <CopyableSpecValue
                    label={t('cores.singboxForm.masqueradeLabel')}
                    value={formatSingboxMasqueradeSummary(inbound.masquerade)}
                  />
                </SpecRow>
              ) : null}
              {inbound.up_mbps !== undefined ? (
                <SpecRow label={t('cores.singboxForm.upMbpsLabel')}>
                  <span translate="no" className="type-mono-sm text-fg tabular-nums">
                    {inbound.up_mbps} Mbps
                  </span>
                </SpecRow>
              ) : null}
              {inbound.down_mbps !== undefined ? (
                <SpecRow label={t('cores.singboxForm.downMbpsLabel')}>
                  <span translate="no" className="type-mono-sm text-fg tabular-nums">
                    {inbound.down_mbps} Mbps
                  </span>
                </SpecRow>
              ) : null}
              {inbound.ignore_client_bandwidth ? (
                <SpecRow label={t('cores.singboxForm.ignoreClientBandwidthLabel')}>
                  <span className="text-[0.8125rem] text-ok">{t('common.enabled')}</span>
                </SpecRow>
              ) : null}
            </>
          ) : inbound.protocol === 'tuic' ? (
            <>
              {inbound.congestion_control ? (
                <SpecRow label={t('cores.singboxForm.congestionControlLabel')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {inbound.congestion_control}
                  </span>
                </SpecRow>
              ) : null}
              <SpecRow label={t('cores.singboxForm.zeroRttLabel')}>
                <span
                  className={
                    inbound.zero_rtt_handshake ? 'text-[0.8125rem] text-ok' : 'text-[0.8125rem] text-fg-muted'
                  }
                >
                  {inbound.zero_rtt_handshake ? t('common.enabled') : t('common.disabled')}
                </span>
              </SpecRow>
              {inbound.auth_timeout ? (
                <SpecRow label={t('cores.singboxForm.authTimeoutLabel')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {inbound.auth_timeout}
                  </span>
                </SpecRow>
              ) : null}
              {inbound.heartbeat ? (
                <SpecRow label={t('cores.singboxForm.heartbeatLabel')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {inbound.heartbeat}
                  </span>
                </SpecRow>
              ) : null}
            </>
          ) : inbound.protocol === 'anytls' ? (
            <>
              {inbound.padding_scheme?.length ? (
                <SpecRow label={t('cores.singboxForm.paddingSchemeLabel')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {inbound.padding_scheme.join(', ')}
                  </span>
                </SpecRow>
              ) : null}
              {inbound.idle_session_check_interval ? (
                <SpecRow label={t('cores.singboxForm.idleCheckIntervalLabel')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {inbound.idle_session_check_interval}
                  </span>
                </SpecRow>
              ) : null}
              {inbound.idle_session_timeout ? (
                <SpecRow label={t('cores.singboxForm.idleTimeoutLabel')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {inbound.idle_session_timeout}
                  </span>
                </SpecRow>
              ) : null}
              {inbound.min_idle_session !== undefined ? (
                <SpecRow label={t('cores.singboxForm.minIdleSessionLabel')}>
                  <span translate="no" className="type-mono-sm text-fg tabular-nums">
                    {inbound.min_idle_session}
                  </span>
                </SpecRow>
              ) : null}
            </>
          ) : (
            <>
              {protoTransport === 'ws' ? (
                <>
                  <SpecRow label={t('cores.singboxForm.wsPathLabel')}>
                    <CopyableSpecValue
                      label={t('cores.singboxForm.wsPathLabel')}
                      value={inbound.ws_path || '/ws'}
                    />
                  </SpecRow>
                  {inbound.ws_host ? (
                    <SpecRow label={t('cores.singboxForm.wsHostLabel')}>
                      <CopyableSpecValue label={t('cores.singboxForm.wsHostLabel')} value={inbound.ws_host} />
                    </SpecRow>
                  ) : null}
                </>
              ) : null}
              {protoTransport === 'grpc' && inbound.grpc_service_name ? (
                <SpecRow label={t('cores.singboxForm.grpcServiceLabel')}>
                  <CopyableSpecValue
                    label={t('cores.singboxForm.grpcServiceLabel')}
                    value={inbound.grpc_service_name}
                  />
                </SpecRow>
              ) : null}
              {inbound.client_fingerprint ? (
                <SpecRow label={t('cores.singboxForm.clientFingerprintLabel')}>
                  <span translate="no" className="type-mono-sm text-fg">
                    {inbound.client_fingerprint}
                  </span>
                </SpecRow>
              ) : null}
            </>
          )}

          {secMode !== 'none' && inbound.listen?.trim() ? (
            <SpecRow label={t('cores.singboxForm.listenLabel')}>
              <span translate="no" className="type-mono-sm text-fg">
                {inbound.listen}
              </span>
            </SpecRow>
          ) : null}

          {!isUdp ? (
            <SpecRow label={t('cores.xrayForm.inboundsFieldAcceptProxy')}>
              <span
                className={
                  inbound.accept_proxy_protocol
                    ? 'text-[0.8125rem] text-ok'
                    : 'text-[0.8125rem] text-fg-muted'
                }
              >
                {inbound.accept_proxy_protocol ? t('common.enabled') : t('common.disabled')}
              </span>
            </SpecRow>
          ) : null}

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
