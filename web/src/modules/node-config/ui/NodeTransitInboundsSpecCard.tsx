import { useMemo } from 'react';
import type { Schemas } from '@/api/types';
import { DataTable, HoverPopover, Pill, ProtocolBadge, SecurityBadge } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { parseTransitInbounds, type TransitInboundCoreKind } from '../model/transitInboundsModel';
import { countBoundChainsByTransitInboundTag } from '../model/transitInboundsValidation';
import { ChainLinkPill, SpecCard } from './NodeCoreReadOnlyParts';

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
  const tableLabels = useDataTableLabels();
  const inbounds = useMemo(() => parseTransitInbounds(coreConfig, coreKind), [coreConfig, coreKind]);
  const boundByTag = useMemo(() => countBoundChainsByTransitInboundTag(node.id, chains), [node.id, chains]);

  if (inbounds.length === 0) return null;

  const securityLabel = (mode: string) => {
    if (mode === 'tls') return t('cores.xrayForm.securityModeTls');
    if (mode === 'none') return t('cores.xrayForm.securityModeNone');
    return t('cores.xrayForm.securityModeReality');
  };

  type TransitRow = (typeof inbounds)[number];

  const resolveRow = (item: TransitRow) => {
    const isAnytls = coreKind === 'singbox' && 'protocol' in item && item.protocol === 'anytls';
    const badge = isAnytls ? 'anytls' : item.transport || 'vision';
    const sec = isAnytls ? 'tls' : item.security_mode || 'reality';
    const sni =
      sec === 'reality'
        ? item.reality_sni || node.reality_sni || ''
        : item.tls_sni || node.public_domain || item.cdn_host || '';
    return { badge, sec, sni, bound: boundByTag.get(item.tag) ?? [] };
  };

  const columns: DataTableColumn<TransitRow>[] = [
    {
      key: 'inbound',
      header: t('nodes.coreTab.clientInboundsColInbound'),
      className: 'w-[19%]',
      renderCell: (item) => (
        <div className="flex flex-wrap items-center gap-1.5">
          <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
            {item.tag}
          </span>
          {item.enabled === false ? (
            <Pill size="xs" className="border-transparent bg-muted-tint text-fg-muted">
              {t('transitInbounds.disabledBadge')}
            </Pill>
          ) : null}
        </div>
      ),
    },
    {
      key: 'port',
      header: t('nodes.coreTab.clientInboundsColPort'),
      className: 'w-[11%]',
      renderCell: (item) => (
        <span translate="no" className="type-mono-sm text-fg tabular-nums">
          :{item.port}
        </span>
      ),
    },
    {
      key: 'protocol',
      header:
        coreKind === 'singbox'
          ? t('cores.singboxForm.protocolLabel')
          : t('nodes.coreTab.clientInboundsColTransport'),
      className: 'w-[14%]',
      renderCell: (item) => <ProtocolBadge protocol={resolveRow(item).badge} size="xs" />,
    },
    {
      key: 'security',
      header: t('nodes.coreTab.clientInboundsColSecurity'),
      className: 'w-[21%]',
      renderCell: (item) => {
        const { sec } = resolveRow(item);
        return <SecurityBadge mode={sec} label={securityLabel(sec)} size="xs" />;
      },
    },
    {
      key: 'sni',
      header: t('nodes.coreTab.clientInboundsColSni'),
      className: 'w-[17%]',
      renderCell: (item) => {
        const { sni } = resolveRow(item);
        return (
          <span
            translate="no"
            title={sni || undefined}
            className="type-mono-sm block truncate text-fg-secondary"
          >
            {sni || '—'}
          </span>
        );
      },
    },
    {
      key: 'chains',
      header: t('transitInbounds.colChains'),
      align: 'right',
      className: 'w-[18%]',
      renderCell: (item) => {
        const { bound } = resolveRow(item);
        const visibleChains = bound.slice(0, MAX_VISIBLE_CHAIN_PILLS);
        const hiddenChains = bound.slice(MAX_VISIBLE_CHAIN_PILLS);
        return (
          <div className="flex flex-wrap items-center justify-end gap-1.5">
            {bound.length === 0 ? (
              <span className="type-meta text-fg-muted">{t('transitInbounds.unbound')}</span>
            ) : (
              <>
                {visibleChains.map((chain) => (
                  <ChainLinkPill key={chain.id} chain={chain} />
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
                      <div className="flex flex-wrap gap-1.5 pt-1">
                        {bound.map((chain) => (
                          <ChainLinkPill key={chain.id} chain={chain} />
                        ))}
                      </div>
                    </div>
                  </HoverPopover>
                ) : null}
              </>
            )}
          </div>
        );
      },
    },
  ];

  return (
    <SpecCard title={t('transitInbounds.specTitle')}>
      <div
        data-testid={`${coreKind}-transit-inbounds-spec-list`}
        className="-mx-4 -mb-4 overflow-hidden rounded-b-lg sm:-mx-5 sm:-mb-5"
      >
        <DataTable
          className="rounded-none border-0 shadow-none"
          tableLayout="fixed"
          tableClassName="min-w-[820px]"
          variant="dense"
          columns={columns}
          rows={inbounds}
          getRowKey={(item) => item.tag}
          labels={tableLabels}
          renderMobileCard={(item) => {
            const { badge, sec, sni, bound } = resolveRow(item);
            return (
              <div className="flex flex-col gap-2">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex min-w-0 items-center gap-1.5">
                    <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
                      {item.tag}
                    </span>
                    <span translate="no" className="type-mono-sm text-fg-secondary tabular-nums">
                      :{item.port}
                    </span>
                  </div>
                  <ProtocolBadge protocol={badge} size="xs" />
                </div>
                <div className="flex flex-wrap items-center gap-1.5">
                  <SecurityBadge mode={sec} label={securityLabel(sec)} size="xs" />
                  {sni ? (
                    <span translate="no" className="type-mono-sm truncate text-fg-secondary">
                      · {sni}
                    </span>
                  ) : null}
                </div>
                {bound.length > 0 ? (
                  <div className="flex flex-wrap items-center gap-1.5">
                    {bound.map((chain) => (
                      <ChainLinkPill key={chain.id} chain={chain} />
                    ))}
                  </div>
                ) : null}
              </div>
            );
          }}
        />
      </div>
    </SpecCard>
  );
}
