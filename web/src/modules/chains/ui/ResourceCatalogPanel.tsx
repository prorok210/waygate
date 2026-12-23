import { useMemo, useState } from 'react';
import { useDraggable } from '@dnd-kit/core';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  CoreHaproxy,
  CoreSingbox,
  CoreXray,
  GatewayHex,
  NavNodes,
  Pill,
  PillLabel,
  Plus,
  Search,
  StatusOk,
  Tabs,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  type CatalogQuickFilter,
  type ChainDraft,
  filterCatalogGateways,
  filterCatalogNodes,
  getNodeCoreType,
  getUsedGatewayIds,
  getUsedNodeIds,
  isNodeCoreConfiguredForChain,
} from '../model/chainDraft';
import {
  type ChainDragItemData,
  makeCatalogGatewayDragId,
  makeCatalogNodeDragId,
} from '../model/dragHelpers';

export interface ResourceCatalogPanelProps {
  draft: ChainDraft;
  nodes: Schemas['NodeDTO'][];
  gateways: Schemas['GatewayDTO'][];
  onInsertResource: (kind: Schemas['ChainHopKind'], id: number) => void;
  canMutate?: boolean;
}

interface CatalogNodeItemProps {
  node: Schemas['NodeDTO'];
  inUse: boolean;
  canMutate: boolean;
  onInsert: (id: number) => void;
}

function CatalogNodeItem({ node, inUse, canMutate, onInsert }: CatalogNodeItemProps) {
  const { t } = useI18n();
  const unconfigured = !isNodeCoreConfiguredForChain(node);
  const interactive = canMutate && !unconfigured;
  const coreType = getNodeCoreType(node);
  const { attributes, listeners, setNodeRef, isDragging } = useDraggable({
    id: makeCatalogNodeDragId(node.id),
    data: { source: 'palette', kind: 'node', id: node.id } satisfies ChainDragItemData,
    disabled: !interactive,
  });

  const dotClass =
    unconfigured || !node.enabled ? 'bg-fg-muted' : (node.last_error ?? '').trim() ? 'bg-crit' : 'bg-ok';
  const addr = node.wg_ip || node.public_ipv4 || node.public_domain || node.agent_addr;
  const addrTitle = node.wg_ip ? `${t('nodes.addDrawer.wgIp')}: ${node.wg_ip}` : addr;
  const unconfiguredHint = t('chains.nodeCoreNotConfiguredHint');

  return (
    <button
      ref={setNodeRef}
      type="button"
      disabled={!interactive}
      data-testid={`catalog-node-${node.id}`}
      data-in-use={inUse ? 'true' : 'false'}
      data-dragging={isDragging ? 'true' : 'false'}
      data-unconfigured={unconfigured ? 'true' : 'false'}
      title={unconfigured ? unconfiguredHint : undefined}
      aria-roledescription={interactive ? attributes['aria-roledescription'] : undefined}
      aria-describedby={interactive ? attributes['aria-describedby'] : undefined}
      onPointerDown={(e) => {
        if (!interactive) return;
        listeners?.onPointerDown?.(e);
      }}
      onClick={() => {
        if (!interactive) return;
        onInsert(node.id);
      }}
      className={cn(
        'waygate-touch-target flex w-full items-center justify-between gap-2 rounded-md border px-2.5 py-2 text-left transition-[border-color,background-color,opacity] duration-150',
        unconfigured
          ? 'cursor-not-allowed border-line-hairline bg-input/60 opacity-60'
          : !canMutate
            ? inUse
              ? 'cursor-default border-accent-signal/40 bg-elevated'
              : 'cursor-default border-line-hairline bg-capsule'
            : isDragging
              ? 'border-dashed border-accent-signal/55 bg-accent-tint/25 opacity-45'
              : inUse
                ? 'cursor-pointer border-accent-signal/40 bg-elevated hover:border-accent-signal/65 hover:bg-elevated-hover'
                : 'cursor-grab border-line-hairline bg-capsule hover:border-accent-signal/50 hover:bg-elevated-hover active:cursor-grabbing',
      )}
    >
      <div className="flex min-w-0 flex-col gap-0.5">
        <div className="flex items-center gap-1.5">
          <span aria-hidden="true" className={cn('size-2 shrink-0 rounded-full', dotClass)} />
          <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
            {node.name}
          </span>
        </div>
        <div className="flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-[0.6875rem] text-fg-muted">
          {unconfigured ? (
            <span translate="no" title={addrTitle} className="mono break-all">
              {addr}
            </span>
          ) : (
            <>
              <span className="inline-flex shrink-0 items-center gap-1">
                {coreType === 'haproxy' ? (
                  <>
                    <CoreHaproxy size={11} className="text-series-orchid" />
                    <span translate="no">HAProxy</span>
                  </>
                ) : coreType === 'singbox' ? (
                  <>
                    <CoreSingbox size={11} className="text-series-violet" />
                    <span translate="no">sing-box</span>
                  </>
                ) : (
                  <>
                    <CoreXray size={11} className="text-series-teal" />
                    <span translate="no">Xray</span>
                  </>
                )}
              </span>
              <span translate="no" title={addrTitle} className="mono break-all">
                · {addr}
              </span>
            </>
          )}
        </div>
        {unconfigured ? <span className="text-[0.6875rem] text-warn">{unconfiguredHint}</span> : null}
      </div>

      {unconfigured ? (
        <Pill size="xs" className="bg-capsule text-fg-muted">
          {t('chains.catalogCoreNotConfigured')}
        </Pill>
      ) : inUse ? (
        <Pill size="xs" icon={<StatusOk size={11} />} className="gap-1 bg-accent-tint text-accent-signal">
          {t('chains.catalogAdded')}
        </Pill>
      ) : canMutate ? (
        <span
          aria-hidden="true"
          className="inline-flex size-6 shrink-0 items-center justify-center rounded-full border border-line-rim bg-elevated text-fg-secondary"
        >
          <Plus size={12} />
        </span>
      ) : null}
    </button>
  );
}

interface CatalogGatewayItemProps {
  gw: Schemas['GatewayDTO'];
  inHops: boolean;
  isEgress: boolean;
  canMutate: boolean;
  onInsert: (id: number) => void;
}

function CatalogGatewayItem({ gw, inHops, isEgress, canMutate, onInsert }: CatalogGatewayItemProps) {
  const { t } = useI18n();
  const inUse = inHops || isEgress;
  const { attributes, listeners, setNodeRef, isDragging } = useDraggable({
    id: makeCatalogGatewayDragId(gw.id),
    data: { source: 'palette', kind: 'gateway', id: gw.id } satisfies ChainDragItemData,
    disabled: !canMutate,
  });

  const dotClass =
    gw.last_probe_ok === true ? 'bg-ok' : gw.last_probe_ok === false ? 'bg-crit' : 'bg-fg-muted';

  return (
    <button
      ref={setNodeRef}
      type="button"
      disabled={!canMutate}
      data-testid={`catalog-gateway-${gw.id}`}
      data-in-use={inUse ? 'true' : 'false'}
      data-dragging={isDragging ? 'true' : 'false'}
      aria-roledescription={canMutate ? attributes['aria-roledescription'] : undefined}
      aria-describedby={canMutate ? attributes['aria-describedby'] : undefined}
      onPointerDown={(e) => {
        if (!canMutate) return;
        listeners?.onPointerDown?.(e);
      }}
      onClick={() => {
        if (!canMutate) return;
        onInsert(gw.id);
      }}
      className={cn(
        'waygate-touch-target flex w-full items-center justify-between gap-2 rounded-md border px-2.5 py-2 text-left transition-[border-color,background-color,opacity] duration-150',
        !canMutate
          ? inUse
            ? 'cursor-default border-series-orchid/40 bg-elevated'
            : 'cursor-default border-line-hairline bg-capsule'
          : isDragging
            ? 'border-dashed border-series-orchid/55 bg-orchid-tint/25 opacity-45'
            : inUse
              ? 'cursor-pointer border-series-orchid/40 bg-elevated hover:border-series-orchid/65 hover:bg-elevated-hover'
              : 'cursor-grab border-line-hairline bg-capsule hover:border-series-orchid/50 hover:bg-elevated-hover active:cursor-grabbing',
      )}
    >
      <div className="flex min-w-0 flex-col gap-0.5">
        <div className="flex items-center gap-1.5">
          <span aria-hidden="true" className={cn('size-2 shrink-0 rounded-full', dotClass)} />
          <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
            {gw.name}
          </span>
        </div>
        <span translate="no" className="mono truncate text-[0.6875rem] text-fg-muted">
          {gw.protocol} · {gw.summary?.host || gw.last_probe_egress_ip || '—'}
        </span>
      </div>

      {inHops ? (
        <Pill
          size="xs"
          icon={<StatusOk size={11} />}
          className="gap-1 border-series-orchid/35 bg-orchid-tint text-series-orchid"
        >
          {t('chains.catalogAdded')}
        </Pill>
      ) : isEgress ? (
        <Pill size="xs" className="border-warn/40 bg-warn-tint text-warn">
          {t('chains.catalogEgressBadge')}
        </Pill>
      ) : canMutate ? (
        <span
          aria-hidden="true"
          className="inline-flex size-6 shrink-0 items-center justify-center rounded-full border border-line-rim bg-elevated text-fg-secondary"
        >
          <Plus size={12} />
        </span>
      ) : null}
    </button>
  );
}

export function ResourceCatalogPanel({
  draft,
  nodes,
  gateways,
  onInsertResource,
  canMutate = true,
}: ResourceCatalogPanelProps) {
  const { t } = useI18n();
  const [activeTab, setActiveTab] = useState<'nodes' | 'gateways'>('nodes');
  const [filterText, setFilterText] = useState('');
  const [quickFilter, setQuickFilter] = useState<CatalogQuickFilter>('all');

  const usedNodes = useMemo(() => getUsedNodeIds(draft.hops), [draft.hops]);
  const usedGateways = useMemo(
    () => getUsedGatewayIds(draft.hops, draft.egressMode, draft.gatewayId),
    [draft.hops, draft.egressMode, draft.gatewayId],
  );

  const visibleNodes = useMemo(
    () => filterCatalogNodes(nodes, filterText, quickFilter),
    [nodes, filterText, quickFilter],
  );
  const visibleGateways = useMemo(
    () => filterCatalogGateways(gateways, filterText, quickFilter),
    [gateways, filterText, quickFilter],
  );

  const activeShown = activeTab === 'nodes' ? visibleNodes.length : visibleGateways.length;
  const activeTotal = activeTab === 'nodes' ? nodes.length : gateways.length;

  const quickPills: ReadonlyArray<{ value: CatalogQuickFilter; label: string }> =
    activeTab === 'gateways'
      ? [
          { value: 'all', label: t('chains.catalogFilterAll') },
          { value: 'online', label: t('chains.catalogFilterOnline') },
        ]
      : [
          { value: 'all', label: t('chains.catalogFilterAll') },
          { value: 'online', label: t('chains.catalogFilterOnline') },
          { value: 'wg0', label: t('chains.catalogFilterWg0') },
        ];

  const renderNodesList = () =>
    visibleNodes.length === 0 ? (
      <p className="type-meta py-3 text-center text-fg-muted">{t('chains.catalogEmptyNodes')}</p>
    ) : (
      <div className="flex max-h-[300px] flex-col gap-1.5 overflow-y-auto pr-0.5">
        {visibleNodes.map((node) => (
          <CatalogNodeItem
            key={node.id}
            node={node}
            inUse={usedNodes.has(node.id)}
            canMutate={canMutate}
            onInsert={(nodeId) => onInsertResource('node', nodeId)}
          />
        ))}
      </div>
    );

  const renderGatewaysList = () =>
    visibleGateways.length === 0 ? (
      <p className="type-meta py-3 text-center text-fg-muted">{t('chains.catalogEmptyGateways')}</p>
    ) : (
      <div className="flex max-h-[300px] flex-col gap-1.5 overflow-y-auto pr-0.5">
        {visibleGateways.map((gw) => (
          <CatalogGatewayItem
            key={gw.id}
            gw={gw}
            inHops={usedGateways.hopIds.has(gw.id)}
            isEgress={usedGateways.egressId === gw.id}
            canMutate={canMutate}
            onInsert={(gwId) => onInsertResource('gateway', gwId)}
          />
        ))}
      </div>
    );

  return (
    <aside
      aria-label={t('chains.catalogAria')}
      className="flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-3.5"
    >
      <div className="flex items-center justify-between gap-2">
        <span className="type-table font-semibold text-fg">{t('chains.catalogTitle')}</span>
        <Pill size="sm" className="mono border-line-hairline bg-input text-fg-secondary">
          {nodes.length + gateways.length}
        </Pill>
      </div>

      {canMutate ? <p className="type-meta text-fg-muted">{t('chains.catalogDragHint')}</p> : null}

      <div className="relative">
        <span
          aria-hidden="true"
          className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-fg-muted"
        >
          <Search size={13} />
        </span>
        <TextInput
          value={filterText}
          onChange={(e) => setFilterText(e.target.value)}
          placeholder={t('chains.catalogSearchPlaceholder')}
          aria-label={t('chains.catalogSearchAria')}
          className="h-9 pl-8 text-[0.8125rem]"
        />
      </div>

      <div
        role="group"
        aria-label={t('chains.catalogFilterAria')}
        className="flex flex-wrap items-center gap-1"
      >
        {quickPills.map((pill) => {
          const active = quickFilter === pill.value;
          return (
            <button
              key={pill.value}
              type="button"
              aria-pressed={active}
              onClick={() => setQuickFilter(pill.value)}
              className={cn(
                'waygate-touch-target waygate-pill inline-flex h-7 items-center justify-center rounded-full border px-2.5 text-[0.75rem] leading-none font-medium transition-[background-color,color,border-color] duration-150',
                active
                  ? 'waygate-pill-active border-accent-signal/35 text-fg'
                  : 'border-line-hairline bg-input text-fg-secondary hover:text-fg',
              )}
            >
              <PillLabel>{pill.label}</PillLabel>
            </button>
          );
        })}
      </div>

      <Tabs
        value={activeTab}
        onValueChange={(next) => {
          setActiveTab(next);
          if (next === 'gateways' && quickFilter === 'wg0') {
            setQuickFilter('all');
          }
        }}
        aria-label={t('chains.catalogTitle')}
        className="gap-2.5"
        listClassName="w-full"
        items={[
          {
            value: 'nodes',
            label: t('chains.catalogNodesTab', { count: nodes.length }),
            icon: <NavNodes size={13} />,
            content: renderNodesList(),
          },
          {
            value: 'gateways',
            label: t('chains.catalogGatewaysTab', { count: gateways.length }),
            icon: <GatewayHex size={13} />,
            content: renderGatewaysList(),
          },
        ]}
      />

      <div className="type-mono-sm border-t border-line-divider pt-2 text-fg-muted">
        {t('chains.catalogFooter', { shown: activeShown, total: activeTotal })}
      </div>
    </aside>
  );
}
