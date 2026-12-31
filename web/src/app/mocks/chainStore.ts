import type { Schemas } from '@/api/types';
import { MOCK_CHAINS, MOCK_GATEWAYS, STORY_NOW } from './fixtures';
import { getMockNode, listMockNodes } from './nodeStore';

function cloneChain(c: Schemas['ChainDTO']): Schemas['ChainDTO'] {
  return {
    ...c,
    client_inbound_tag: c.client_inbound_tag ?? '',
    hops: c.hops.map((h) => ({ ...h })),
  };
}

let chainsState: Schemas['ChainDTO'][] = MOCK_CHAINS.map(cloneChain);
let nextChainId = Math.max(0, ...MOCK_CHAINS.map((c) => c.id)) + 1;

export function resetMockChainStore(): void {
  chainsState = MOCK_CHAINS.map(cloneChain);
  nextChainId = Math.max(0, ...MOCK_CHAINS.map((c) => c.id)) + 1;
}

export function listMockChains(): Schemas['ChainDTO'][] {
  return chainsState.map(cloneChain);
}

export function getMockChain(id: number): Schemas['ChainDTO'] | undefined {
  const found = chainsState.find((c) => c.id === id);
  return found ? cloneChain(found) : undefined;
}

function hydrateHops(
  chainId: number,
  hopsInput: NonNullable<Schemas['CreateChainRequest']['hops']>,
): Schemas['ChainDTO']['hops'] {
  return hopsInput.map((h, idx) => {
    const kind = h.kind === 'gateway' ? 'gateway' : 'node';
    const node = kind === 'node' && h.node_id ? getMockNode(h.node_id) : undefined;
    const gw =
      kind === 'gateway' && h.gateway_id ? MOCK_GATEWAYS.find((g) => g.id === h.gateway_id) : undefined;
    return {
      id: chainId * 100 + idx + 1,
      hop_order: h.hop_order ?? idx,
      kind,
      node_id: kind === 'node' ? (h.node_id ?? null) : null,
      node_name: node?.name ?? '',
      gateway_id: kind === 'gateway' ? (h.gateway_id ?? null) : null,
      gateway_name: gw?.name ?? '',
      transit_family: h.transit_family ?? (kind === 'gateway' ? 'auto' : 'ipv4'),
      transit_inbound_tag: kind === 'node' ? (h.transit_inbound_tag ?? '') : '',
      fallback_transit_inbound_tag: kind === 'node' ? (h.fallback_transit_inbound_tag ?? '') : '',
      transit_uuid: h.transit_uuid ?? '',
    };
  });
}

export function createMockChain(body: Partial<Schemas['CreateChainRequest']>): Schemas['ChainDTO'] {
  const id = nextChainId++;
  const created: Schemas['ChainDTO'] = {
    id,
    name: (body.name ?? '').trim() || `chain-${id}`,
    label: (body.label ?? '').trim(),
    entry_port: typeof body.entry_port === 'number' ? body.entry_port : 0,
    client_inbound_tag: (body.client_inbound_tag ?? '').trim(),
    egress_mode: body.egress_mode ?? 'direct',
    gateway_id: body.egress_mode === 'gateway' ? (body.gateway_id ?? null) : null,
    enabled: body.enabled ?? true,
    last_probe_ok: null,
    last_probe_status: '',
    last_probe_rtt_ms: 0,
    last_probe_error: '',
    last_probe_at: null,
    hops: body.hops?.length ? hydrateHops(id, body.hops) : MOCK_CHAINS[0]!.hops.map((h) => ({ ...h })),
    created_at: STORY_NOW,
    updated_at: STORY_NOW,
  };
  chainsState.push(created);
  return cloneChain(created);
}

export function patchMockChain(
  id: number,
  patch: Partial<Schemas['PatchChainRequest']>,
): Schemas['ChainDTO'] | null {
  const idx = chainsState.findIndex((c) => c.id === id);
  if (idx === -1) return null;
  const current = chainsState[idx]!;
  const updated: Schemas['ChainDTO'] = {
    ...current,
    ...(patch.name !== undefined ? { name: patch.name.trim() } : {}),
    ...(patch.label !== undefined ? { label: patch.label.trim() } : {}),
    ...(patch.entry_port !== undefined ? { entry_port: patch.entry_port } : {}),
    ...(patch.client_inbound_tag !== undefined
      ? { client_inbound_tag: patch.client_inbound_tag.trim() }
      : {}),
    ...(patch.egress_mode !== undefined ? { egress_mode: patch.egress_mode } : {}),
    ...(patch.gateway_id !== undefined ? { gateway_id: patch.gateway_id } : {}),
    ...(patch.enabled !== undefined ? { enabled: patch.enabled } : {}),
    ...(patch.hops !== undefined ? { hops: hydrateHops(id, patch.hops) } : {}),
    updated_at: STORY_NOW,
  };
  chainsState[idx] = updated;
  return cloneChain(updated);
}

export function deleteMockChain(id: number): boolean {
  const idx = chainsState.findIndex((c) => c.id === id);
  if (idx === -1) return false;
  chainsState.splice(idx, 1);
  return true;
}

export function probeMockChain(
  id: number,
  body: { payload_probe?: boolean; payload_bytes?: number },
): Schemas['ChainProbeResultDTO'] {
  const isPayload = Boolean(body.payload_probe || (body.payload_bytes && body.payload_bytes > 0));
  const payloadBytes = isPayload ? (body.payload_bytes ?? 65536) : undefined;
  const rttMs = isPayload ? 34 : 12;
  const idx = chainsState.findIndex((c) => c.id === id);
  if (idx !== -1) {
    const current = chainsState[idx]!;
    chainsState[idx] = {
      ...current,
      last_probe_ok: true,
      last_probe_status: 'ok',
      last_probe_rtt_ms: rttMs,
      last_probe_error: '',
      last_probe_at: STORY_NOW,
    };
  }
  return {
    chain_id: id,
    ok: true,
    status: 'ok',
    probed_at: STORY_NOW,
    ...(isPayload ? { payload_probe: true, payload_bytes: payloadBytes } : {}),
    hops: [
      {
        hop_order: 0,
        ok: true,
        rtt_ms: rttMs,
        ...(isPayload ? { bytes_read: payloadBytes } : {}),
        target: '10.250.0.2:8444',
        from_kind: 'node',
        from_node_id: 2,
        from_node_name: 'edge-eu-01',
        from_gateway_id: null,
        from_gateway_name: null,
        to_kind: 'node',
        to_node_id: 1,
        to_node_name: 'core-de-02',
        to_gateway_id: null,
        to_gateway_name: null,
        transit_family: 'wg0',
      },
    ],
  };
}

export function findMockInboundReferenceConflict(
  nodeId: number,
  nextCoreConfig: Record<string, unknown>,
): string | null {
  const nodesById = new Map(listMockNodes().map((n) => [n.id, n]));
  const rawInbounds = Array.isArray(nextCoreConfig.client_inbounds) ? nextCoreConfig.client_inbounds : [];
  const enabledTags = new Set<string>();
  const allTags = new Set<string>();
  for (const item of rawInbounds) {
    if (typeof item !== 'object' || item === null || Array.isArray(item)) continue;
    const rec = item as Record<string, unknown>;
    const tag = typeof rec.tag === 'string' ? rec.tag.trim().toLowerCase() : '';
    if (!tag) continue;
    allTags.add(tag);
    if (rec.enabled !== false) enabledTags.add(tag);
  }

  const primaryDisabled = nextCoreConfig.primary_inbound_enabled === false;
  for (const chain of chainsState) {
    const tag = (chain.client_inbound_tag ?? '').trim();
    const sorted = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
    const termHop = sorted.find((h) => {
      if (h.kind !== 'node' || h.node_id === null) return false;
      const n = nodesById.get(h.node_id);
      return n && n.core_type !== 'haproxy' && n.core_type !== 'none';
    });
    if (!termHop || termHop.node_id !== nodeId) continue;
    if (!tag) {
      const termNode = nodesById.get(termHop.node_id);
      if (primaryDisabled && (termNode?.core_type ?? 'xray') === 'xray') {
        return `cannot disable primary client inbound: referenced by chain "${chain.name}"`;
      }
      continue;
    }
    if (!allTags.has(tag)) {
      return `cannot remove client_inbound "${tag}": referenced by chain "${chain.name}"`;
    }
    if (!enabledTags.has(tag)) {
      return `cannot disable client_inbound "${tag}": referenced by chain "${chain.name}"`;
    }
  }
  const rawTransit = Array.isArray(nextCoreConfig.transit_inbounds) ? nextCoreConfig.transit_inbounds : [];
  const enabledTransitTags = new Set<string>();
  const allTransitTags = new Set<string>();
  for (const item of rawTransit) {
    if (typeof item !== 'object' || item === null || Array.isArray(item)) continue;
    const rec = item as Record<string, unknown>;
    const tag = typeof rec.tag === 'string' ? rec.tag.trim().toLowerCase() : '';
    if (!tag) continue;
    allTransitTags.add(tag);
    if (rec.enabled !== false) enabledTransitTags.add(tag);
  }
  for (const chain of chainsState) {
    for (const hop of chain.hops) {
      if (hop.kind !== 'node' || hop.node_id !== nodeId) continue;
      for (const rawTag of [hop.transit_inbound_tag, hop.fallback_transit_inbound_tag]) {
        const tTag = (rawTag ?? '').trim().toLowerCase();
        if (!tTag) continue;
        if (!allTransitTags.has(tTag)) {
          return `cannot remove transit_inbound "${tTag}": referenced by chain "${chain.name}"`;
        }
        if (!enabledTransitTags.has(tTag)) {
          return `cannot disable transit_inbound "${tTag}": referenced by chain "${chain.name}"`;
        }
      }
    }
  }
  return null;
}
