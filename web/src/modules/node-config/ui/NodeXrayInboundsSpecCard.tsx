import { useMemo, useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Chevron, NavChains, Pill, isInteractiveDescendant } from '@/common/ui';
import { useI18n, type TranslateFn } from '@/i18n';
import { getNodeClientInbounds } from '@/modules/chains';
import { isDomainHostname, parseXrayClientInbounds } from '../model/clientInboundsModel';
import { countBoundChainsByInboundTag } from '../model/clientInboundsValidation';
import {
  resolveXrayFormValues,
  resolveXraySecurityValues,
  type XrayResolvedConfig,
} from '../model/nodeCoreModel';
import { getProtocolToneClass } from '@/modules/nodes';
import { SpecCard } from './NodeCoreReadOnlyParts';
import { NodeXrayInboundDetailDrawer } from './NodeXrayInboundDetailDrawer';

export interface NodeXrayInboundsSpecCardProps {
  node: Schemas['NodeDTO'];
  coreConfig?: Record<string, unknown>;
  chains?: readonly Schemas['ChainDTO'][];
  nodes?: readonly Schemas['NodeDTO'][];
}

const GRID_COLS_CLASS =
  'md:grid-cols-[minmax(150px,1.25fr)_72px_92px_minmax(130px,1.05fr)_minmax(150px,1.3fr)_minmax(145px,1.1fr)_32px]';

function buildInboundTableRow(params: {
  ib: Schemas['ClientInboundDescriptor'];
  primaryValues: XrayResolvedConfig;
  namedCfg?: Schemas['XrayClientInboundConfig'];
  node: Schemas['NodeDTO'];
  t: TranslateFn;
}): {
  secMode: string;
  transport: string;
  primarySni: string;
  securityFlags: string[];
} {
  const { ib, primaryValues, namedCfg, node, t } = params;
  const isPrimary = ib.is_default || !ib.tag;
  const secValues = isPrimary
    ? primaryValues
    : resolveXraySecurityValues((namedCfg ?? {}) as unknown as Record<string, unknown>);
  const secMode = isPrimary ? primaryValues.security_mode : ib.security_mode || secValues.security_mode;
  const transport = isPrimary ? primaryValues.client_transport : ib.transport;

  let primarySni = '';
  const cdnHost = (isPrimary ? primaryValues.cdn_host : namedCfg?.cdn_host || ib.cdn_host || '').trim();

  if (secMode === 'reality') {
    primarySni = (isPrimary ? primaryValues.reality_sni : namedCfg?.reality_sni || ib.sni || '').trim();
  } else if (secMode === 'tls') {
    const cdnDomainFallback = isDomainHostname(cdnHost) ? cdnHost : '';
    primarySni =
      (isPrimary ? primaryValues.tls_sni : namedCfg?.tls_sni || ib.sni || '').trim() ||
      node.public_domain?.trim() ||
      cdnDomainFallback;
  } else {
    primarySni = cdnHost || node.public_domain?.trim() || '';
  }

  const securityFlags: string[] = [];
  if (secMode === 'tls') {
    const certSrc = isPrimary
      ? primaryValues.tls_cert_source
      : ib.tls_cert_source || secValues.tls_cert_source;
    if (certSrc === 'managed_acme') {
      securityFlags.push(t('nodes.coreTab.clientInboundsAcmeBadge'));
    }
  }
  if (ib.behind_sni_mux) securityFlags.push(t('nodes.coreTab.clientInboundsSniMuxBadge'));
  if (cdnHost) securityFlags.push(t('nodes.coreTab.clientInboundsCdnBadge'));
  if (transport === 'xhttp' && secValues.xhttp_download.enabled)
    securityFlags.push(t('nodes.coreTab.clientInboundsSplitBadge'));
  const acceptProxy = isPrimary
    ? primaryValues.sockopt_accept_proxy_protocol
    : ib.accept_proxy_protocol === true;
  if (acceptProxy) securityFlags.push(t('nodes.coreTab.clientInboundsProxyV2Badge'));

  return { secMode, transport, primarySni, securityFlags };
}

export function NodeXrayInboundsSpecCard({
  node,
  coreConfig,
  chains = [],
  nodes = [],
}: NodeXrayInboundsSpecCardProps) {
  const { t } = useI18n();
  const [selectedTag, setSelectedTag] = useState<string | null>(null);
  const effectiveConfig = useMemo(() => coreConfig ?? node.core_config ?? {}, [coreConfig, node.core_config]);
  const inbounds = useMemo(() => getNodeClientInbounds(node), [node]);
  const primaryValues = useMemo(() => resolveXrayFormValues(node, effectiveConfig), [node, effectiveConfig]);
  const namedConfigByTag = useMemo(() => {
    const map = new Map<string, Schemas['XrayClientInboundConfig']>();
    for (const cfg of parseXrayClientInbounds(effectiveConfig)) {
      if (cfg.tag) map.set(cfg.tag, cfg);
    }
    return map;
  }, [effectiveConfig]);
  const boundByTag = useMemo(
    () => countBoundChainsByInboundTag(node.id, chains, nodes.length > 0 ? nodes : [node]),
    [node, chains, nodes],
  );

  if (inbounds.length === 0) {
    return (
      <SpecCard title={t('nodes.coreTab.clientInboundsTitle')}>
        <p data-testid="node-xray-inbounds-spec-empty" className="type-meta text-fg-muted">
          {t('cores.xrayForm.inboundsNoneEnabledHint')}
        </p>
      </SpecCard>
    );
  }

  const securityLabel = (mode: string) => {
    if (mode === 'tls') return t('cores.xrayForm.securityModeTls');
    if (mode === 'none') return t('cores.xrayForm.securityModeNone');
    return t('cores.xrayForm.securityModeReality');
  };

  const selectedInbound =
    selectedTag !== null
      ? (inbounds.find((ib) => (ib.is_default || !ib.tag ? '__primary__' : ib.tag) === selectedTag) ?? null)
      : null;

  return (
    <>
      <SpecCard title={t('nodes.coreTab.clientInboundsTitle')}>
        <div
          data-testid="node-xray-inbounds-spec-card"
          className="-mx-4 -mb-4 overflow-hidden rounded-b-lg sm:-mx-5 sm:-mb-5"
        >
          <div
            aria-hidden="true"
            className={cn(
              'hidden items-center gap-x-4 border-y border-line-divider bg-elevated/35 px-5 py-2 text-[0.6875rem] font-semibold tracking-[0.05em] text-fg-muted uppercase md:grid',
              GRID_COLS_CLASS,
            )}
          >
            <span>{t('nodes.coreTab.clientInboundsColInbound')}</span>
            <span>{t('nodes.coreTab.clientInboundsColPort')}</span>
            <span>{t('nodes.coreTab.clientInboundsColTransport')}</span>
            <span>{t('nodes.coreTab.clientInboundsColSecurity')}</span>
            <span>{t('nodes.coreTab.clientInboundsColSni')}</span>
            <span className="text-right">{t('nodes.coreTab.clientInboundsChainsLabel')}</span>
            <span />
          </div>

          <div className="divide-y divide-line-divider">
            {inbounds.map((ib) => {
              const boundChains = boundByTag.get(ib.tag) ?? [];
              const rowKey = ib.is_default || !ib.tag ? '__primary__' : ib.tag;
              const displayTag = ib.is_default || !ib.tag ? 'default' : ib.tag;
              const row = buildInboundTableRow({
                ib,
                primaryValues,
                namedCfg: ib.tag ? namedConfigByTag.get(ib.tag) : undefined,
                node,
                t,
              });

              return (
                <div
                  key={rowKey}
                  data-testid={`node-spec-inbound-${ib.tag || 'primary'}`}
                  onClick={(event) => {
                    if (isInteractiveDescendant(event.target, event.currentTarget)) return;
                    setSelectedTag(rowKey);
                  }}
                  className={cn(
                    'group grid cursor-pointer grid-cols-1 items-center gap-x-4 gap-y-2 px-4 py-3 transition-colors hover:bg-elevated-hover/35 sm:px-5 md:grid',
                    GRID_COLS_CLASS,
                  )}
                >
                  <div className="flex min-w-0 flex-col gap-0.5">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
                        {displayTag}
                      </span>
                      {ib.is_default ? (
                        <Pill size="xs" className="border-transparent bg-elevated-hover text-fg-secondary">
                          {t('nodes.coreTab.clientInboundsPrimaryBadge')}
                        </Pill>
                      ) : null}
                      {!ib.enabled ? (
                        <Pill size="xs" className="border-transparent bg-muted-tint text-fg-muted">
                          {t('nodes.coreTab.clientInboundsDisabledBadge')}
                        </Pill>
                      ) : null}
                    </div>
                    {ib.label ? <span className="type-meta truncate text-fg-muted">{ib.label}</span> : null}
                  </div>

                  <div className="flex items-center gap-2 md:block">
                    <span translate="no" className="type-mono-sm text-fg tabular-nums">
                      :{ib.listen_port}
                    </span>
                  </div>

                  <div className="flex items-center">
                    <Pill
                      size="xs"
                      translate="no"
                      className={cn('mono border-transparent', getProtocolToneClass(row.transport))}
                    >
                      {row.transport}
                    </Pill>
                  </div>

                  <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                    <span
                      className={cn(
                        'text-[0.8125rem] whitespace-nowrap',
                        row.secMode === 'none' ? 'font-medium text-warn' : 'text-fg',
                      )}
                    >
                      {securityLabel(row.secMode)}
                    </span>
                    {row.securityFlags.length > 0 ? (
                      <span className="type-meta truncate text-fg-muted">
                        · {row.securityFlags.join(' · ')}
                      </span>
                    ) : null}
                  </div>

                  <div className="min-w-0">
                    <span translate="no" className="type-mono-sm block truncate text-fg-secondary">
                      {row.primarySni || '—'}
                    </span>
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5 md:justify-end">
                    {boundChains.length === 0 ? (
                      <span className="type-meta text-fg-muted">
                        {t('nodes.coreTab.clientInboundsUnbound')}
                      </span>
                    ) : (
                      boundChains.map((chain) => (
                        <Link
                          key={chain.id}
                          to="/chains/$id"
                          params={{ id: String(chain.id) }}
                          onClick={(event) => event.stopPropagation()}
                          className="waygate-pill inline-flex h-6 items-center gap-1.5 rounded-sm bg-accent-tint px-2 text-[0.75rem] leading-snug font-medium text-accent-signal transition-colors hover:bg-elevated-hover focus-visible:outline-2 focus-visible:outline-focus-ring"
                        >
                          <NavChains size={12} className="shrink-0 opacity-85" aria-hidden="true" />
                          <span translate="no">{chain.name}</span>
                        </Link>
                      ))
                    )}
                  </div>

                  <div className="flex justify-end">
                    <button
                      type="button"
                      data-testid={`node-spec-inbound-details-${ib.tag || 'primary'}`}
                      aria-label={t('nodes.coreTab.clientInboundsOpenAria', { tag: displayTag })}
                      onClick={(event) => {
                        event.stopPropagation();
                        setSelectedTag(rowKey);
                      }}
                      className="waygate-touch-target inline-flex size-8 items-center justify-center rounded-md text-fg-muted transition-colors hover:bg-elevated-hover hover:text-fg focus-visible:outline-2 focus-visible:outline-focus-ring"
                    >
                      <Chevron
                        direction="right"
                        size={15}
                        aria-hidden="true"
                        className="shrink-0 transition-transform duration-150 group-hover:translate-x-0.5"
                      />
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      </SpecCard>

      <NodeXrayInboundDetailDrawer
        open={selectedInbound !== null}
        onOpenChange={(open) => {
          if (!open) setSelectedTag(null);
        }}
        inbound={selectedInbound}
        primaryValues={primaryValues}
        namedCfg={selectedInbound?.tag ? namedConfigByTag.get(selectedInbound.tag) : undefined}
        boundChains={selectedInbound ? (boundByTag.get(selectedInbound.tag) ?? []) : []}
        node={node}
        nodes={nodes}
      />
    </>
  );
}
