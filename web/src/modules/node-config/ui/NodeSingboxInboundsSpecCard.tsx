import { useMemo, useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Chevron, NavChains, Pill, isInteractiveDescendant } from '@/common/ui';
import { useI18n, type TranslateFn } from '@/i18n';
import { countBoundChainsByInboundTag } from '../model/clientInboundsValidation';
import { parseSingboxClientInbounds, resolveSingboxInboundDisplay } from '../model/singboxModel';
import { getProtocolToneClass } from '@/modules/nodes';
import { SpecCard } from './NodeCoreReadOnlyParts';
import { NodeSingboxInboundDetailDrawer } from './NodeSingboxInboundDetailDrawer';

export interface NodeSingboxInboundsSpecCardProps {
  node: Schemas['NodeDTO'];
  coreConfig?: Record<string, unknown>;
  chains?: readonly Schemas['ChainDTO'][];
  nodes?: readonly Schemas['NodeDTO'][];
}

const GRID_COLS_CLASS =
  'md:grid-cols-[minmax(150px,1.25fr)_96px_104px_minmax(130px,1.05fr)_minmax(150px,1.3fr)_minmax(145px,1.1fr)_32px]';

function buildInboundSecurityFlags(ib: Schemas['SingboxInboundConfig'], t: TranslateFn): string[] {
  const flags: string[] = [];
  const secMode = ib.protocol === 'vless' ? (ib.security_mode || 'reality').toLowerCase() : 'tls';
  if (secMode === 'tls' && ib.tls_cert_source === 'managed_acme') {
    flags.push(t('nodes.coreTab.clientInboundsAcmeBadge'));
  }
  if (ib.protocol === 'hysteria2') {
    if (ib.obfs === 'salamander') flags.push('salamander');
    if (ib.masquerade) flags.push('masquerade');
  }
  if (ib.protocol === 'tuic') {
    if (ib.congestion_control) flags.push(ib.congestion_control);
    if (ib.zero_rtt_handshake) flags.push('0-RTT');
  }
  if (ib.protocol === 'anytls' && ib.padding_scheme?.length) {
    flags.push('padding');
  }
  if (ib.cdn_host?.trim()) flags.push(t('nodes.coreTab.clientInboundsCdnBadge'));
  if (ib.accept_proxy_protocol) flags.push(t('nodes.coreTab.clientInboundsProxyV2Badge'));
  if (ib.tls_insecure) flags.push('insecure');
  return flags;
}

export function NodeSingboxInboundsSpecCard({
  node,
  coreConfig,
  chains = [],
  nodes = [],
}: NodeSingboxInboundsSpecCardProps) {
  const { t } = useI18n();
  const [selectedTag, setSelectedTag] = useState<string | null>(null);
  const effectiveConfig = useMemo(() => coreConfig ?? node.core_config ?? {}, [coreConfig, node.core_config]);
  const inbounds = useMemo(() => parseSingboxClientInbounds(effectiveConfig), [effectiveConfig]);
  const boundByTag = useMemo(
    () => countBoundChainsByInboundTag(node.id, chains, nodes.length > 0 ? nodes : [node]),
    [node, chains, nodes],
  );

  if (inbounds.length === 0) {
    return (
      <SpecCard title={t('nodes.coreTab.clientInboundsTitle')}>
        <p data-testid="node-singbox-inbounds-spec-empty" className="type-meta text-fg-muted">
          {t('cores.singboxForm.noInboundsHint')}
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
    selectedTag !== null ? (inbounds.find((ib) => ib.tag === selectedTag) ?? null) : null;

  return (
    <>
      <SpecCard title={t('nodes.coreTab.clientInboundsTitle')}>
        <div
          data-testid="node-singbox-inbounds-spec-card"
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
            <span>{t('cores.singboxForm.protocolLabel')}</span>
            <span>{t('nodes.coreTab.clientInboundsColSecurity')}</span>
            <span>{t('nodes.coreTab.clientInboundsColSni')}</span>
            <span className="text-right">{t('nodes.coreTab.clientInboundsChainsLabel')}</span>
            <span />
          </div>

          <div className="divide-y divide-line-divider">
            {inbounds.map((ib) => {
              const boundChains = boundByTag.get(ib.tag) ?? [];
              const { secMode, primarySni } = resolveSingboxInboundDisplay(ib, node);
              const securityFlags = buildInboundSecurityFlags(ib, t);
              const protoLabel =
                ib.protocol === 'vless' && ib.transport ? `${ib.protocol} · ${ib.transport}` : ib.protocol;

              return (
                <div
                  key={ib.tag}
                  data-testid={`singbox-spec-inbound-${ib.tag}`}
                  onClick={(event) => {
                    if (isInteractiveDescendant(event.target, event.currentTarget)) return;
                    setSelectedTag(ib.tag);
                  }}
                  className={cn(
                    'group grid cursor-pointer grid-cols-1 items-center gap-x-4 gap-y-2 px-4 py-3 transition-colors hover:bg-elevated-hover/35 sm:px-5 md:grid',
                    GRID_COLS_CLASS,
                  )}
                >
                  <div className="flex min-w-0 flex-col gap-0.5">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
                        {ib.tag}
                      </span>
                      {ib.enabled === false ? (
                        <Pill size="xs" className="border-transparent bg-muted-tint text-fg-muted">
                          {t('nodes.coreTab.clientInboundsDisabledBadge')}
                        </Pill>
                      ) : null}
                    </div>
                    {ib.label ? <span className="type-meta truncate text-fg-muted">{ib.label}</span> : null}
                  </div>

                  <div className="flex min-w-0 flex-col gap-0.5">
                    <span translate="no" className="type-mono-sm text-fg tabular-nums">
                      :{ib.port}
                    </span>
                    {ib.protocol === 'hysteria2' && ib.port_hopping ? (
                      <span
                        translate="no"
                        className="type-meta truncate font-mono text-fg-muted tabular-nums"
                      >
                        {ib.port_hopping}
                      </span>
                    ) : null}
                  </div>

                  <div className="flex items-center">
                    <Pill
                      size="xs"
                      translate="no"
                      className={cn('mono border-transparent', getProtocolToneClass(ib.protocol))}
                    >
                      {protoLabel}
                    </Pill>
                  </div>

                  <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                    <span
                      className={cn(
                        'text-[0.8125rem] whitespace-nowrap',
                        secMode === 'none' ? 'font-medium text-warn' : 'text-fg',
                      )}
                    >
                      {securityLabel(secMode)}
                    </span>
                    {securityFlags.length > 0 ? (
                      <span className="type-meta truncate text-fg-muted">· {securityFlags.join(' · ')}</span>
                    ) : null}
                  </div>

                  <div className="min-w-0">
                    <span translate="no" className="type-mono-sm block truncate text-fg-secondary">
                      {primarySni || '—'}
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
                      data-testid={`singbox-spec-inbound-details-${ib.tag}`}
                      aria-label={t('nodes.coreTab.clientInboundsOpenAria', { tag: ib.tag })}
                      onClick={(event) => {
                        event.stopPropagation();
                        setSelectedTag(ib.tag);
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

      <NodeSingboxInboundDetailDrawer
        open={selectedInbound !== null}
        onOpenChange={(open) => {
          if (!open) setSelectedTag(null);
        }}
        inbound={selectedInbound}
        boundChains={selectedInbound ? (boundByTag.get(selectedInbound.tag) ?? []) : []}
        node={node}
      />
    </>
  );
}
