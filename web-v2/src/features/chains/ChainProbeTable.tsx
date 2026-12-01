import { useMemo, useState } from 'react';
import type { ChainDTO, ChainProbeResultDTO, GatewayDTO, NodeDTO } from '../../api/types';
import { Probe, StatusOk } from '../../components/icons';
import type { DataTableColumn } from '../../components/ui';
import {
  Button,
  DataTable,
  EmptyState,
  InlineAlertBanner,
  StatusBadge,
  TextInput,
  TwoLineEntityCell,
} from '../../components/ui';
import { cn } from '../../lib/cn';
import { getNodeCoreType, resolveTerminatingHopIdx } from './graphValidation';

export interface ChainProbeTableProps {
  chain: ChainDTO;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  probeResult: ChainProbeResultDTO | null;
  probing?: boolean;
  probeError?: { code?: string; message: string } | null;
  onProbe: (probeUrl?: string) => void;
  className?: string;
}

interface ProbeRowItem {
  id: string;
  hopLabel: string;
  isTerminating: boolean;
  entityName: string;
  entitySubtitle: string;
  roleAndTransit: string;
  rttDisplay: string;
  rttTone: 'ok' | 'warn' | 'crit' | 'muted';
  statusVariant: 'pass' | 'skipped' | 'skipped_relay' | 'failed';
  detailText: string;
}

export function ChainProbeTable({
  chain,
  nodes,
  gateways,
  probeResult,
  probing = false,
  probeError = null,
  onProbe,
  className,
}: ChainProbeTableProps) {
  const [probeUrl, setProbeUrl] = useState('');

  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const gatewaysById = useMemo(() => new Map(gateways.map((g) => [g.id, g])), [gateways]);

  const sortedHops = useMemo(() => [...chain.hops].sort((a, b) => a.hop_order - b.hop_order), [chain.hops]);

  const terminatingHopIdx = useMemo(
    () =>
      resolveTerminatingHopIdx(
        sortedHops.map((h) => ({ kind: h.kind, nodeId: h.node_id })),
        nodesById,
      ),
    [sortedHops, nodesById],
  );

  const rows: ProbeRowItem[] = useMemo(() => {
    if (!probeResult) return [];

    const items: ProbeRowItem[] = [];

    if (probeResult.hops.length > 0) {
      for (const edge of probeResult.hops) {
        const fromHop = sortedHops[edge.hop_order];
        const fromNode = edge.from_node_id !== null ? nodesById.get(edge.from_node_id) : undefined;
        const fromCore =
          edge.from_kind === 'gateway'
            ? (gatewaysById.get(edge.from_gateway_id ?? -1)?.protocol ?? 'gateway')
            : getNodeCoreType(fromNode);

        const isTerm = edge.hop_order === terminatingHopIdx;
        const isRelay = edge.from_kind === 'node' && fromCore === 'haproxy';

        const entityName =
          edge.from_node_name ||
          edge.from_gateway_name ||
          fromHop?.node_name ||
          fromHop?.gateway_name ||
          `Hop ${edge.hop_order}`;

        const entitySubtitle = `${edge.target || '—'} · ${fromCore}`;
        const roleAndTransit = isRelay
          ? `HAProxy Relay → ${edge.transit_family}`
          : isTerm
            ? `Client Termination → ${edge.transit_family}`
            : `Transit Hop → ${edge.transit_family}`;

        const rttDisplay = !edge.ok
          ? 'Timeout'
          : edge.skipped && edge.rtt_ms <= 0
            ? '—'
            : `${edge.rtt_ms} ms`;

        const rttTone: ProbeRowItem['rttTone'] = !edge.ok
          ? 'crit'
          : edge.skipped && edge.rtt_ms <= 0
            ? 'warn'
            : isTerm || edge.ok
              ? 'ok'
              : 'muted';

        const statusVariant: ProbeRowItem['statusVariant'] = !edge.ok
          ? 'failed'
          : edge.skipped
            ? isRelay
              ? 'skipped_relay'
              : 'skipped'
            : 'pass';

        const detailText = !edge.ok
          ? edge.error || probeResult.error || 'Probe failed'
          : isRelay
            ? 'Upstream passthrough'
            : isTerm
              ? 'Accounting boundary'
              : edge.skipped
                ? 'Skipped (dry check)'
                : edge.target || 'Transit verified';

        items.push({
          id: `hop-edge-${edge.hop_order}`,
          hopLabel: isTerm ? `Hop ${edge.hop_order} [TERM]` : `Hop ${edge.hop_order}`,
          isTerminating: isTerm,
          entityName,
          entitySubtitle,
          roleAndTransit,
          rttDisplay,
          rttTone,
          statusVariant,
          detailText,
        });
      }
    } else if (sortedHops.length === 1 && !probeResult.gateway_probe) {
      const singleHop = sortedHops[0];
      const node = singleHop && singleHop.node_id !== null ? nodesById.get(singleHop.node_id) : undefined;
      const host = node ? node.public_ipv4 || node.public_ipv6 || '—' : '—';
      const port = chain.entry_port > 0 ? chain.entry_port : node?.direct_port || 443;
      items.push({
        id: 'hop-single-0',
        hopLabel: terminatingHopIdx === 0 ? 'Hop 0 [TERM]' : 'Hop 0',
        isTerminating: terminatingHopIdx === 0,
        entityName: node?.name ?? singleHop?.node_name ?? 'Hop 0',
        entitySubtitle: `${host}:${port} · ${getNodeCoreType(node)}`,
        roleAndTransit: chain.egress_mode === 'blackhole' ? 'Blackhole Drop' : 'Client Termination → direct',
        rttDisplay: probeResult.ok ? '0 ms' : 'Timeout',
        rttTone: probeResult.ok ? 'ok' : 'crit',
        statusVariant: probeResult.ok ? 'pass' : 'failed',
        detailText: probeResult.ok
          ? 'Direct egress accounting boundary'
          : probeResult.error || 'Probe failed',
      });
    }

    if (probeResult.gateway_probe) {
      const gwProbe = probeResult.gateway_probe;
      const gw = chain.gateway_id !== null ? gatewaysById.get(chain.gateway_id) : undefined;
      const gwHost = gw?.summary?.host ?? gwProbe.egress_ip ?? '—';
      const gwPort = gw?.summary?.port ?? 443;
      const gwProto = gw?.protocol ?? 'gateway';
      const hopIdx = Math.max(0, sortedHops.length - 1);

      items.push({
        id: 'egress-gateway-probe',
        hopLabel: probeResult.hops.length > 0 ? `Hop ${hopIdx}` : 'Egress',
        isTerminating: false,
        entityName: gw?.name ?? 'Egress Gateway',
        entitySubtitle: `${gwHost}:${gwPort} · ${gwProto}`,
        roleAndTransit: 'Gateway Egress',
        rttDisplay: gwProbe.ok ? `${gwProbe.rtt_ms} ms` : 'Timeout',
        rttTone: gwProbe.ok ? 'ok' : 'crit',
        statusVariant: gwProbe.ok ? 'pass' : 'failed',
        detailText: gwProbe.ok
          ? gwProbe.egress_ip
            ? `Egress IP ${gwProbe.egress_ip}`
            : 'Gateway reachable'
          : gwProbe.error || probeResult.error || 'Gateway probe failed',
      });
    }

    return items;
  }, [probeResult, sortedHops, nodesById, gatewaysById, terminatingHopIdx, chain]);

  const totalProbeRtt = useMemo(() => {
    if (!probeResult) return null;
    if (probeResult.gateway_probe && probeResult.gateway_probe.rtt_ms > 0) {
      return probeResult.gateway_probe.rtt_ms;
    }
    let sum = 0;
    for (const h of probeResult.hops) {
      if (h.rtt_ms > 0) sum += h.rtt_ms;
    }
    return sum;
  }, [probeResult]);

  const egressIp = probeResult?.gateway_probe?.egress_ip ?? '';

  const columns: DataTableColumn<ProbeRowItem>[] = [
    {
      key: 'hop',
      header: 'HOP',
      renderCell: (row) => (
        <span
          translate="no"
          className={cn(
            'type-mono-sm whitespace-nowrap',
            row.isTerminating ? 'text-[#9D86FF]' : 'text-[#A0A4B8]',
          )}
        >
          {row.hopLabel}
        </span>
      ),
    },
    {
      key: 'entity',
      header: 'NODE / GATEWAY',
      renderCell: (row) => <TwoLineEntityCell title={row.entityName} subtitle={row.entitySubtitle} />,
    },
    {
      key: 'role',
      header: 'ROLE & TRANSIT',
      renderCell: (row) => (
        <span className="type-mono-sm whitespace-nowrap text-[#F8FAFC]">{row.roleAndTransit}</span>
      ),
    },
    {
      key: 'rtt',
      header: 'PROBE RTT',
      align: 'right',
      renderCell: (row) => (
        <span
          data-testid={`probe-row-rtt-${row.id}`}
          className={cn(
            'type-mono-sm whitespace-nowrap',
            row.rttTone === 'ok'
              ? 'text-[#34D399]'
              : row.rttTone === 'warn'
                ? 'text-[#FBBF24]'
                : row.rttTone === 'crit'
                  ? 'text-[#F87171]'
                  : 'text-[#A0A4B8]',
          )}
        >
          {row.rttDisplay}
        </span>
      ),
    },
    {
      key: 'status',
      header: 'STATUS',
      renderCell: (row) => {
        if (row.statusVariant === 'pass') {
          return <StatusBadge tone="ok" icon={<StatusOk size={14} />} label="Pass" size="sm" />;
        }
        if (row.statusVariant === 'skipped_relay') {
          return <StatusBadge variant="muted" label="Skipped (Relay)" size="sm" />;
        }
        if (row.statusVariant === 'skipped') {
          return <StatusBadge variant="warning" label="Skipped" size="sm" />;
        }
        return <StatusBadge variant="failed" label="Failed" size="sm" />;
      },
    },
    {
      key: 'detail',
      header: 'ENDPOINT / DETAIL',
      renderCell: (row) => <span className="type-mono-sm text-[#A0A4B8]">{row.detailText}</span>,
    },
  ];

  const toolbar = (
    <div className="flex w-full flex-wrap items-center justify-end gap-2 md:w-auto">
      {probeResult ? (
        <span
          translate="no"
          className={cn('type-mono-sm mr-2', probeResult.ok ? 'text-[#34D399]' : 'text-[#F87171]')}
        >
          {probeResult.ok
            ? `Total Probe RTT: ${totalProbeRtt ?? 0} ms${egressIp ? ` · Egress IP: ${egressIp}` : ''}`
            : `Probe Failed${probeResult.error ? ` · ${probeResult.error}` : ''}`}
        </span>
      ) : null}
      <TextInput
        value={probeUrl}
        onChange={(e) => setProbeUrl(e.target.value)}
        placeholder="https://probe.example.com/trace (optional override)"
        aria-label="Probe URL override"
        monospace
        className="w-full sm:w-[290px]"
      />
      <Button
        variant="secondary"
        size="md"
        loading={probing}
        leftIcon={<Probe size={16} />}
        onClick={() => onProbe(probeUrl.trim() || undefined)}
      >
        Probe Selected
      </Button>
    </div>
  );

  return (
    <section
      aria-label={`Stepwise Hop Probe Results for ${chain.name}`}
      data-testid="chain-probe-table"
      className={cn('flex flex-col gap-3', className)}
    >
      {probeError ? (
        <InlineAlertBanner severity="error" code={probeError.code} message={probeError.message} />
      ) : null}

      <DataTable
        title={`Stepwise Hop Probe Results · ${chain.name}`}
        columns={columns}
        rows={rows}
        getRowKey={(row) => row.id}
        variant="pill-list"
        toolbar={toolbar}
        emptyState={
          <EmptyState
            icon={<Probe size={20} />}
            title="No probe run recorded for this chain yet"
            description="Run Probe Selected to measure hop-by-hop transit RTT and gateway egress IP."
            primaryAction={{
              label: 'Probe Selected',
              leftIcon: <Probe size={16} />,
              onClick: () => onProbe(probeUrl.trim() || undefined),
            }}
          />
        }
      />
    </section>
  );
}
