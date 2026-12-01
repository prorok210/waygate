import type { DragEvent } from 'react';
import type { ChainHopKind, ChainHopTransitFamily, GatewayDTO, NodeDTO } from '../../api/types';
import { CoreHaproxy, CoreXray, GatewayHex } from '../../components/icons';
import { Button, Select, TextInput } from '../../components/ui';
import { cn } from '../../lib/cn';
import type { ChainDraft, ChainHopDraft, ChainHopRole, GraphValidationIssue } from './graphValidation';
import { getHopGatewayOptions, getHopNodeOptions, getNodeCoreType } from './graphValidation';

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
  isDropOver?: boolean;
  onChange: (index: number, next: ChainHopDraft) => void;
  onMoveUp: (index: number) => void;
  onMoveDown: (index: number) => void;
  onRemove: (index: number) => void;
  onDragStart?: (index: number, event: DragEvent<HTMLDivElement>) => void;
  onDragOver?: (index: number, event: DragEvent<HTMLDivElement>) => void;
  onDrop?: (index: number, event: DragEvent<HTMLDivElement>) => void;
  onDragEnd?: () => void;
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
  isDropOver = false,
  onChange,
  onMoveUp,
  onMoveDown,
  onRemove,
  onDragStart,
  onDragOver,
  onDrop,
  onDragEnd,
}: HopBuilderRowProps) {
  const isTerminating = role === 'client_termination';
  const nodeOptions = getHopNodeOptions(index, draft, nodes);
  const gatewayOptions = getHopGatewayOptions(index, draft, gateways);

  const selectedNode =
    hop.kind === 'node' && hop.nodeId !== null ? nodes.find((n) => n.id === hop.nodeId) : undefined;
  const selectedGateway =
    hop.kind === 'gateway' && hop.gatewayId !== null
      ? gateways.find((g) => g.id === hop.gatewayId)
      : undefined;

  const coreType = getNodeCoreType(selectedNode);
  const hopIssues = issues.filter((issue) => issue.hopIndex === index);
  const prevHop = index > 0 ? draft.hops[index - 1] : undefined;
  const wg0BlockedByGateway = prevHop?.kind === 'gateway';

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

  const roleBadgeLabel =
    role === 'client_termination'
      ? 'Client Termination · Billing'
      : role === 'entry_relay'
        ? 'Entry Relay'
        : draft.egressMode === 'blackhole' && index === totalHops - 1
          ? 'Egress · Drop'
          : 'Egress';

  const eligibleNodes = nodeOptions.filter((o) => !o.disabled);
  const ineligibleNodes = nodeOptions.filter((o) => o.disabled);
  const eligibleGateways = gatewayOptions.filter((o) => !o.disabled);
  const ineligibleGateways = gatewayOptions.filter((o) => o.disabled);

  return (
    <div
      data-testid={`hop-builder-row-${index}`}
      draggable={totalHops > 1}
      onDragStart={(e) => onDragStart?.(index, e)}
      onDragOver={(e) => onDragOver?.(index, e)}
      onDrop={(e) => onDrop?.(index, e)}
      onDragEnd={() => onDragEnd?.()}
      className={cn(
        'relative flex flex-col gap-3 overflow-hidden rounded-[12px] border bg-[#13131D] p-3.5 transition-[border-color,transform,background-color] duration-150 ease-out',
        isDragging
          ? 'scale-[1.01] border-[#9D86FF] bg-[#171721] opacity-90 shadow-[0_16px_40px_rgba(0,0,0,0.68)]'
          : isDropOver
            ? 'border-dashed border-[#9D86FF] bg-[rgba(123,97,255,0.14)]'
            : hopIssues.length > 0
              ? 'border-[#F87171]/60'
              : 'border-white/8 hover:border-white/14',
      )}
    >
      {isTerminating ? (
        <span aria-hidden="true" className="absolute inset-x-0 top-0 h-[2px] bg-[#4FD1C5]" />
      ) : null}

      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <span
            translate="no"
            className={cn('type-mono-sm font-semibold', isTerminating ? 'text-[#9D86FF]' : 'text-[#A0A4B8]')}
          >
            Hop {index}
          </span>

          <span aria-hidden="true" className="inline-flex items-center text-[#A0A4B8]">
            {hop.kind === 'gateway' ? (
              <GatewayHex size={15} className="text-[#D67BE8]" />
            ) : coreType === 'haproxy' ? (
              <CoreHaproxy size={15} className="text-[#D67BE8]" />
            ) : (
              <CoreXray size={15} className="text-[#4FD1C5]" />
            )}
          </span>

          <span
            className={cn(
              'inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[0.75rem] font-medium whitespace-nowrap',
              isTerminating ? 'bg-[#122C2D] text-[#4FD1C5]' : 'bg-[#1B1C26] text-[#A0A4B8]',
            )}
          >
            {isTerminating ? (
              <span aria-hidden="true" className="size-1.5 rounded-full bg-[#4FD1C5]" />
            ) : null}
            {roleBadgeLabel}
          </span>

          {selectedNode ? (
            <span translate="no" className="type-mono-sm text-[#8B8FA3]">
              {coreType} ·{' '}
              {coreType === 'haproxy'
                ? `:${draft.entryPort > 0 ? draft.entryPort : 443}`
                : `:${index === 0 ? selectedNode.direct_port || 443 : selectedNode.transit_port || 8444}`}{' '}
              · {selectedNode.public_ipv4 || selectedNode.public_ipv6 || selectedNode.wg_ip || 'no IP'}
            </span>
          ) : selectedGateway ? (
            <span translate="no" className="type-mono-sm text-[#8B8FA3]">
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
            aria-label={`Move Hop ${index} up`}
            onClick={() => onMoveUp(index)}
          >
            Up
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={index === totalHops - 1}
            aria-label={`Move Hop ${index} down`}
            onClick={() => onMoveDown(index)}
          >
            Down
          </Button>
          <Button
            variant="danger-outline"
            size="sm"
            disabled={totalHops <= 1}
            aria-label={`Remove Hop ${index}`}
            onClick={() => onRemove(index)}
          >
            Remove
          </Button>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-2.5 md:grid-cols-12">
        {/* Kind Selector */}
        <div className="md:col-span-2">
          <label htmlFor={`hop-kind-${index}`} className="type-meta mb-1 block text-[#A0A4B8]">
            Kind
          </label>
          <Select
            id={`hop-kind-${index}`}
            value={hop.kind}
            disabled={index === 0}
            onChange={(e) => handleKindChange(e.target.value as ChainHopKind)}
          >
            <option value="node">Node</option>
            <option value="gateway" disabled={index === 0}>
              Gateway
            </option>
          </Select>
        </div>

        {/* Target Node / Gateway Selector */}
        <div className="md:col-span-5">
          <label htmlFor={`hop-target-${index}`} className="type-meta mb-1 block text-[#A0A4B8]">
            {hop.kind === 'node' ? 'Managed Node' : 'External Gateway'}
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
              <option value="">Select a node…</option>
              {eligibleNodes.length > 0 ? (
                <optgroup label="Eligible Nodes">
                  {eligibleNodes.map(({ item }) => (
                    <option key={item.id} value={String(item.id)}>
                      {item.name} ({getNodeCoreType(item)})
                    </option>
                  ))}
                </optgroup>
              ) : null}
              {ineligibleNodes.length > 0 ? (
                <optgroup label="Unavailable for This Position">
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
              <option value="">Select a gateway…</option>
              {eligibleGateways.length > 0 ? (
                <optgroup label="Eligible Gateways">
                  {eligibleGateways.map(({ item }) => (
                    <option key={item.id} value={String(item.id)}>
                      {item.name} ({item.protocol})
                    </option>
                  ))}
                </optgroup>
              ) : null}
              {ineligibleGateways.length > 0 ? (
                <optgroup label="Unavailable">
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

        {/* Transit Family */}
        <div className="md:col-span-2">
          <label htmlFor={`hop-transit-${index}`} className="type-meta mb-1 block text-[#A0A4B8]">
            Transit
          </label>
          {hop.kind === 'gateway' ? (
            <Select id={`hop-transit-${index}`} value="auto" disabled>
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
                {wg0BlockedByGateway ? 'wg0 (unavailable after gateway)' : 'wg0'}
              </option>
            </Select>
          )}
        </div>

        {/* Optional Transit UUID */}
        <div className="md:col-span-3">
          <label htmlFor={`hop-uuid-${index}`} className="type-meta mb-1 block text-[#A0A4B8]">
            Transit UUID
          </label>
          <TextInput
            id={`hop-uuid-${index}`}
            monospace
            disabled={index === 0 || hop.kind === 'gateway'}
            value={index === 0 || hop.kind === 'gateway' ? '' : hop.transitUuid}
            placeholder={
              index === 0
                ? 'Entry hop (none)'
                : hop.kind === 'gateway'
                  ? 'N/A for gateway'
                  : 'Auto-generated if blank'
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

      {hopIssues.length > 0 ? (
        <div className="flex flex-col gap-1" role="alert">
          {hopIssues.map((issue, idx) => (
            <p key={idx} className="type-meta text-[#F87171]">
              {issue.message}
            </p>
          ))}
        </div>
      ) : null}
    </div>
  );
}
