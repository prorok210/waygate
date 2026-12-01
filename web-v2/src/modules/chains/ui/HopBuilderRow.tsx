import { useMemo } from 'react';
import type { DragEvent, KeyboardEvent } from 'react';
import type { ChainHopKind, ChainHopTransitFamily, GatewayDTO, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, CoreHaproxy, CoreXray, GatewayHex, MoreVertical, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type {
  ChainDraft,
  ChainHopDraft,
  ChainHopRole,
  GraphValidationIssue,
  PuzzleDragPayload,
} from '../model/chainDraft';
import { getNodeCoreType, isHAProxySourceHop, isWg0ForbiddenAt } from '../model/chainDraft';
import { getHopGatewayOptions, getHopNodeOptions } from '../model/graphValidation';

export interface HopBuilderRowProps {
  hop: ChainHopDraft;
  index: number;
  totalHops: number;
  draft: ChainDraft;
  role: ChainHopRole;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  issues: GraphValidationIssue[];
  isDragging?: boolean;
  dropState?: 'none' | 'valid' | 'invalid';
  onChange: (index: number, next: ChainHopDraft) => void;
  onMoveUp: (index: number) => void;
  onMoveDown: (index: number) => void;
  onRemove: (index: number) => void;
  onStartDrag: (event: DragEvent<HTMLElement>, payload: PuzzleDragPayload) => void;
  onDragOver: (index: number, event: DragEvent<HTMLElement>) => void;
  onDrop: (index: number, event: DragEvent<HTMLElement>) => void;
  onDragEnd: () => void;
}

export function HopBuilderRow({
  hop,
  index,
  totalHops,
  draft,
  role,
  nodes,
  gateways,
  issues,
  isDragging = false,
  dropState = 'none',
  onChange,
  onMoveUp,
  onMoveDown,
  onRemove,
  onStartDrag,
  onDragOver,
  onDrop,
  onDragEnd,
}: HopBuilderRowProps) {
  const { t } = useI18n();
  const isTerminating = role === 'client_termination';
  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const nodeOptions = getHopNodeOptions(index, draft, nodes);
  const gatewayOptions = getHopGatewayOptions(index, draft, gateways);

  const selectedNode = hop.kind === 'node' && hop.nodeId !== null ? nodesById.get(hop.nodeId) : undefined;
  const selectedGateway =
    hop.kind === 'gateway' && hop.gatewayId !== null
      ? gateways.find((g) => g.id === hop.gatewayId)
      : undefined;

  const coreType = getNodeCoreType(selectedNode);
  const hopIssues = issues.filter((issue) => issue.hopIndex === index);
  const wg0BlockedByGateway = isWg0ForbiddenAt(draft.hops, index);
  const recommendIpv6 = hop.kind === 'node' && isHAProxySourceHop(draft.hops, index, nodesById);

  const handleKindChange = (nextKind: ChainHopKind) => {
    if (index === 0 || nextKind === hop.kind) return;
    if (nextKind === 'gateway') {
      const firstEligibleGw = gatewayOptions.find((o) => !o.disabled)?.item ?? null;
      onChange(index, {
        ...hop,
        kind: 'gateway',
        nodeId: null,
        gatewayId: firstEligibleGw ? firstEligibleGw.id : null,
        transitFamily: 'auto',
        transitUuid: '',
      });
    } else {
      const firstEligibleNode = nodeOptions.find((o) => !o.disabled)?.item ?? null;
      onChange(index, {
        ...hop,
        kind: 'node',
        nodeId: firstEligibleNode ? firstEligibleNode.id : null,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitUuid: '',
      });
    }
  };

  const handleDragHandleKeyDown = (event: KeyboardEvent<HTMLButtonElement>) => {
    if (event.key === 'ArrowUp' && index > 0) {
      event.preventDefault();
      onMoveUp(index);
    } else if (event.key === 'ArrowDown' && index < totalHops - 1) {
      event.preventDefault();
      onMoveDown(index);
    }
  };

  const roleBadgeLabel =
    role === 'client_termination'
      ? t('chains.clientTerminationBilling')
      : role === 'entry_relay'
        ? t('chains.entryRelay')
        : draft.egressMode === 'blackhole' && index === totalHops - 1
          ? t('chains.egressDropRole')
          : t('chains.egressRole');

  const eligibleNodes = nodeOptions.filter((o) => !o.disabled);
  const ineligibleNodes = nodeOptions.filter((o) => o.disabled);
  const eligibleGateways = gatewayOptions.filter((o) => !o.disabled);
  const ineligibleGateways = gatewayOptions.filter((o) => o.disabled);

  return (
    <div
      data-testid={`hop-builder-row-${index}`}
      data-drop-state={dropState}
      draggable={totalHops > 1}
      onDragStart={(e) => onStartDrag(e, { source: 'track', index })}
      onDragOver={(e) => onDragOver(index, e)}
      onDrop={(e) => onDrop(index, e)}
      onDragEnd={onDragEnd}
      className={cn(
        'relative flex flex-col gap-3 overflow-hidden rounded-md border bg-capsule p-3.5 transition-[border-color,transform,background-color] duration-150 ease-out',
        isDragging
          ? 'scale-[1.01] border-accent-signal bg-elevated opacity-90 shadow-overlay'
          : dropState === 'invalid'
            ? 'border-dashed border-crit bg-crit-tint/70'
            : dropState === 'valid'
              ? 'border-dashed border-accent-signal bg-accent-tint'
              : hopIssues.length > 0
                ? 'border-crit/60'
                : 'border-line-hairline hover:border-line-rim',
      )}
    >
      {isTerminating ? (
        <span aria-hidden="true" className="absolute inset-x-0 top-0 h-[2px] bg-series-teal" />
      ) : null}

      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            aria-label={t('chains.dragHandleAria', { index })}
            onKeyDown={handleDragHandleKeyDown}
            className="waygate-touch-target inline-flex h-7 cursor-grab items-center gap-1 rounded-sm border border-line-hairline bg-elevated px-1.5 text-fg-secondary hover:border-line-rim hover:text-fg active:cursor-grabbing"
          >
            <MoreVertical size={13} />
            <span
              translate="no"
              className={cn('type-mono-sm font-semibold', isTerminating ? 'text-accent-signal' : 'text-fg')}
            >
              Hop {index}
            </span>
          </button>

          <span aria-hidden="true" className="inline-flex items-center text-fg-secondary">
            {hop.kind === 'gateway' ? (
              <GatewayHex size={15} className="text-series-orchid" />
            ) : coreType === 'haproxy' ? (
              <CoreHaproxy size={15} className="text-series-orchid" />
            ) : (
              <CoreXray size={15} className="text-series-teal" />
            )}
          </span>

          <span
            className={cn(
              'inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[0.75rem] font-medium whitespace-nowrap',
              isTerminating ? 'bg-teal-tint text-series-teal' : 'bg-muted-tint text-fg-secondary',
            )}
          >
            {isTerminating ? (
              <span aria-hidden="true" className="size-1.5 rounded-full bg-series-teal" />
            ) : null}
            {roleBadgeLabel}
          </span>

          {selectedNode ? (
            <span translate="no" className="type-mono-sm text-fg-muted">
              {coreType} ·{' '}
              {coreType === 'haproxy'
                ? `:${draft.entryPort > 0 ? draft.entryPort : 443}`
                : `:${index === 0 ? selectedNode.direct_port || 443 : selectedNode.transit_port || 8444}`}{' '}
              · {selectedNode.public_ipv4 || selectedNode.public_ipv6 || selectedNode.wg_ip || 'no IP'}
            </span>
          ) : selectedGateway ? (
            <span translate="no" className="type-mono-sm text-fg-muted">
              {selectedGateway.protocol} · :{selectedGateway.summary?.port ?? 443} ·{' '}
              {selectedGateway.summary?.host ?? '—'}
            </span>
          ) : null}
        </div>

        <div className="flex items-center gap-1.5">
          <Button
            variant="secondary"
            size="sm"
            disabled={index === 0}
            aria-label={t('chains.moveHopUpAria', { index })}
            onClick={() => onMoveUp(index)}
          >
            {t('chains.moveUp')}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={index === totalHops - 1}
            aria-label={t('chains.moveHopDownAria', { index })}
            onClick={() => onMoveDown(index)}
          >
            {t('chains.moveDown')}
          </Button>
          <Button
            variant="danger-outline"
            size="sm"
            disabled={totalHops <= 1}
            aria-label={t('chains.removeHopAria', { index })}
            onClick={() => onRemove(index)}
          >
            {t('chains.removeHop')}
          </Button>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-2.5 md:grid-cols-12">
        <div className="md:col-span-2">
          <label htmlFor={`hop-kind-${index}`} className="type-meta mb-1 block text-fg-secondary">
            {t('chains.kindLabel')}
          </label>
          <Select
            id={`hop-kind-${index}`}
            value={hop.kind}
            disabled={index === 0}
            onChange={(e) => handleKindChange(e.target.value as ChainHopKind)}
            className={cn(
              'bg-elevated text-fg',
              index === 0 ? 'disabled:opacity-85 border-line-rim' : 'border-line-control',
            )}
          >
            <option value="node">{t('chains.kindNode')}</option>
            <option value="gateway" disabled={index === 0}>
              {t('chains.kindGateway')}
            </option>
          </Select>
        </div>

        <div className="md:col-span-5">
          <label htmlFor={`hop-target-${index}`} className="type-meta mb-1 block text-fg-secondary">
            {hop.kind === 'node' ? t('chains.targetNodeLabel') : t('chains.targetGatewayLabel')}
          </label>
          {hop.kind === 'node' ? (
            <Select
              id={`hop-target-${index}`}
              hasError={hopIssues.length > 0 && hop.nodeId === null}
              value={hop.nodeId !== null ? String(hop.nodeId) : ''}
              onChange={(e) => {
                const parsed = Number.parseInt(e.target.value, 10);
                onChange(index, {
                  ...hop,
                  nodeId: Number.isFinite(parsed) ? parsed : null,
                });
              }}
            >
              <option value="">{t('chains.selectNodePlaceholder')}</option>
              {eligibleNodes.length > 0 ? (
                <optgroup label={t('chains.eligibleNodesGroup')}>
                  {eligibleNodes.map(({ item }) => (
                    <option key={item.id} value={String(item.id)}>
                      {item.name} ({getNodeCoreType(item)})
                    </option>
                  ))}
                </optgroup>
              ) : null}
              {ineligibleNodes.length > 0 ? (
                <optgroup label={t('chains.unavailableNodesGroup')}>
                  {ineligibleNodes.map(({ item, reason }) => (
                    <option key={item.id} value={String(item.id)} disabled>
                      {item.name} ({getNodeCoreType(item)}) — {reason}
                    </option>
                  ))}
                </optgroup>
              ) : null}
            </Select>
          ) : (
            <Select
              id={`hop-target-${index}`}
              hasError={hopIssues.length > 0 && hop.gatewayId === null}
              value={hop.gatewayId !== null ? String(hop.gatewayId) : ''}
              onChange={(e) => {
                const parsed = Number.parseInt(e.target.value, 10);
                onChange(index, {
                  ...hop,
                  gatewayId: Number.isFinite(parsed) ? parsed : null,
                });
              }}
            >
              <option value="">{t('chains.selectGatewayPlaceholder')}</option>
              {eligibleGateways.length > 0 ? (
                <optgroup label={t('chains.eligibleGatewaysGroup')}>
                  {eligibleGateways.map(({ item }) => (
                    <option key={item.id} value={String(item.id)}>
                      {item.name} ({item.protocol})
                    </option>
                  ))}
                </optgroup>
              ) : null}
              {ineligibleGateways.length > 0 ? (
                <optgroup label={t('chains.unavailableGatewaysGroup')}>
                  {ineligibleGateways.map(({ item, reason }) => (
                    <option key={item.id} value={String(item.id)} disabled>
                      {item.name} ({item.protocol}) — {reason}
                    </option>
                  ))}
                </optgroup>
              ) : null}
            </Select>
          )}
        </div>

        <div className="md:col-span-2">
          <label htmlFor={`hop-transit-${index}`} className="type-meta mb-1 block text-fg-secondary">
            {t('chains.transitLabel')}
          </label>
          {hop.kind === 'gateway' ? (
            <Select id={`hop-transit-${index}`} value="auto" disabled className="disabled:opacity-80">
              <option value="auto">auto</option>
            </Select>
          ) : (
            <Select
              id={`hop-transit-${index}`}
              value={hop.transitFamily}
              onChange={(e) =>
                onChange(index, {
                  ...hop,
                  transitFamily: e.target.value as ChainHopTransitFamily,
                })
              }
            >
              <option value="ipv4">ipv4</option>
              <option value="ipv6">ipv6</option>
              <option value="wg0" disabled={wg0BlockedByGateway}>
                {wg0BlockedByGateway ? t('chains.wg0UnavailableOption') : 'wg0'}
              </option>
            </Select>
          )}
        </div>

        <div className="md:col-span-3">
          <label htmlFor={`hop-uuid-${index}`} className="type-meta mb-1 block text-fg-secondary">
            {t('chains.transitUuidLabel')}
          </label>
          <TextInput
            id={`hop-uuid-${index}`}
            monospace
            disabled={index === 0 || hop.kind === 'gateway'}
            value={index === 0 || hop.kind === 'gateway' ? '' : hop.transitUuid}
            placeholder={
              index === 0
                ? t('chains.transitUuidEntryPlaceholder')
                : hop.kind === 'gateway'
                  ? t('chains.transitUuidGatewayPlaceholder')
                  : t('chains.transitUuidAutoPlaceholder')
            }
            onChange={(e) =>
              onChange(index, {
                ...hop,
                transitUuid: e.target.value,
              })
            }
          />
        </div>
      </div>

      {recommendIpv6 ? (
        <div className="flex flex-wrap items-center gap-2">
          <span className="inline-flex items-center rounded-full border border-info/35 bg-info-tint px-2 py-0.5 text-[0.6875rem] font-medium text-info">
            {t('chains.recommendedIpv6Badge')}
          </span>
          {hop.transitFamily !== 'ipv6' ? (
            <span className="type-meta text-fg-muted">{t('chains.recommendedIpv6Hint')}</span>
          ) : null}
        </div>
      ) : null}

      {hopIssues.length > 0 ? (
        <div className="flex flex-col gap-1" role="alert">
          {hopIssues.map((issue, idx) => (
            <p key={idx} className="type-meta text-crit">
              {issue.message}
            </p>
          ))}
        </div>
      ) : null}
    </div>
  );
}
