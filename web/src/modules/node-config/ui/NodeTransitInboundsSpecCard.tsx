import { useMemo } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Pill } from '@/common/ui';
import { useI18n } from '@/i18n';
import { parseTransitInbounds, type TransitInboundCoreKind } from '../model/transitInboundsModel';
import { countBoundChainsByTransitInboundTag } from '../model/transitInboundsValidation';
import { getProtocolToneClass } from '@/modules/nodes';
import { SpecCard } from './NodeCoreReadOnlyParts';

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
          const sni =
            sec === 'reality'
              ? item.reality_sni || node.reality_sni || '—'
              : item.tls_sni || node.public_domain || item.cdn_host || '—';
          return (
            <div
              key={item.tag}
              className="flex flex-wrap items-center justify-between gap-3 py-2.5 first:pt-0 last:pb-0"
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
              <div className="flex items-center gap-3">
                <span translate="no" className="type-mono-sm text-fg-muted">
                  {sni}
                </span>
                <span className="type-meta text-fg-secondary">
                  {bound.length > 0 ? bound.map((c) => c.name).join(', ') : t('transitInbounds.unbound')}
                </span>
              </div>
            </div>
          );
        })}
      </div>
    </SpecCard>
  );
}
