import { useMemo } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { HoverPopover, Pill } from '@/common/ui';
import { useI18n } from '@/i18n';
import { parseTransitInbounds, type TransitInboundCoreKind } from '../model/transitInboundsModel';
import { countBoundChainsByTransitInboundTag } from '../model/transitInboundsValidation';
import { getProtocolToneClass } from '@/modules/nodes';
import { SpecCard } from './NodeCoreReadOnlyParts';

const MAX_VISIBLE_CHAIN_PILLS = 2;

export interface NodeTransitInboundsSpecCardProps {
  coreKind: TransitInboundCoreKind;
  node: Schemas['NodeDTO'];
  coreConfig: Record<string, unknown>;
  chains?: readonly Schemas['ChainDTO'][];
}

export function NodeTransitInboundsSpecCard({
  coreKind,
  node,
  coreConfig,
  chains = [],
}: NodeTransitInboundsSpecCardProps) {
  const { t } = useI18n();
  const inbounds = useMemo(() => parseTransitInbounds(coreConfig, coreKind), [coreConfig, coreKind]);
  const boundByTag = useMemo(() => countBoundChainsByTransitInboundTag(node.id, chains), [node.id, chains]);

  if (inbounds.length === 0) return null;

  return (
    <SpecCard title={t('transitInbounds.specTitle')}>
      <div data-testid={`${coreKind}-transit-inbounds-spec-list`} className="divide-y divide-line-divider">
        {inbounds.map((item) => {
          const isAnytls = coreKind === 'singbox' && 'protocol' in item && item.protocol === 'anytls';
          const badge = isAnytls ? 'anytls' : item.transport || 'vision';
          const sec = isAnytls ? 'tls' : item.security_mode || 'reality';
          const bound = boundByTag.get(item.tag) ?? [];
          const visibleChains = bound.slice(0, MAX_VISIBLE_CHAIN_PILLS);
          const hiddenChains = bound.slice(MAX_VISIBLE_CHAIN_PILLS);
          const sni =
            sec === 'reality'
              ? item.reality_sni || node.reality_sni || '—'
              : item.tls_sni || node.public_domain || item.cdn_host || '—';
          return (
            <div
              key={item.tag}
              className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-2.5 first:pt-0 last:pb-0"
            >
              <div className="flex min-w-0 flex-wrap items-center gap-2">
                <span translate="no" className="type-mono-sm font-semibold text-fg">
                  {item.tag}
                </span>
                <span translate="no" className="type-mono-sm text-fg-secondary tabular-nums">
                  :{item.port}
                </span>
                <Pill
                  size="xs"
                  translate="no"
                  className={cn('mono border-transparent', getProtocolToneClass(badge))}
                >
                  {badge}
                </Pill>
                <Pill
                  size="xs"
                  translate="no"
                  className="mono border-transparent bg-capsule text-fg-secondary"
                >
                  {sec}
                </Pill>
                {item.enabled === false ? (
                  <Pill size="xs" className="border-transparent bg-muted-tint text-fg-muted">
                    {t('transitInbounds.disabledBadge')}
                  </Pill>
                ) : null}
              </div>

              <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5">
                <div className="flex items-baseline gap-1.5">
                  <span className="type-meta text-fg-muted">SNI</span>
                  <span translate="no" className="type-mono-sm text-fg-secondary">
                    {sni}
                  </span>
                </div>

                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="type-meta text-fg-muted">{t('transitInbounds.colChains')}</span>
                  {bound.length === 0 ? (
                    <span className="type-meta text-fg-muted">{t('transitInbounds.unbound')}</span>
                  ) : (
                    <>
                      {visibleChains.map((chain) => (
                        <Pill
                          key={chain.id}
                          size="xs"
                          translate="no"
                          className="mono border-line-hairline bg-input text-fg-secondary"
                        >
                          {chain.name}
                        </Pill>
                      ))}
                      {hiddenChains.length > 0 ? (
                        <HoverPopover
                          trigger={
                            <button
                              type="button"
                              className="mono inline-flex h-5 cursor-pointer items-center rounded-sm border border-line-hairline bg-elevated px-1.5 text-[0.6875rem] leading-none font-medium text-fg-secondary hover:border-line-rim hover:text-fg"
                            >
                              +{hiddenChains.length}
                            </button>
                          }
                        >
                          <div className="flex max-w-[260px] flex-col gap-1">
                            <span className="type-header text-fg-muted">
                              {t('transitInbounds.colChains')} ({bound.length})
                            </span>
                            <ul className="flex flex-col gap-0.5">
                              {bound.map((chain) => (
                                <li
                                  key={chain.id}
                                  translate="no"
                                  className="type-mono-sm truncate text-fg-secondary"
                                >
                                  {chain.name}
                                </li>
                              ))}
                            </ul>
                          </div>
                        </HoverPopover>
                      ) : null}
                    </>
                  )}
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </SpecCard>
  );
}
