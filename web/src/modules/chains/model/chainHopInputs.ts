import type { Schemas } from '@/api/types';
import type { ChainHopDraft } from './chainDraft';

export function buildHopInputs(hops: ChainHopDraft[]): Schemas['ChainHopInput'][] {
  return hops.map((hop, idx) => {
    if (hop.kind === 'gateway') {
      const input: Schemas['ChainHopInput'] = {
        hop_order: idx,
        kind: 'gateway',
        gateway_id: hop.gatewayId,
      };
      if (idx > 0) input.transit_family = 'auto';
      return input;
    }

    const input: Schemas['ChainHopInput'] = {
      hop_order: idx,
      kind: 'node',
      node_id: hop.nodeId,
    };
    if (idx > 0) {
      input.transit_family = hop.transitFamily === 'auto' ? 'ipv4' : hop.transitFamily;
      if (hop.transitFamily !== 'wg0' && hop.transitInboundTag.trim() !== '') {
        input.transit_inbound_tag = hop.transitInboundTag.trim();
      }
      if (hop.transitFamily !== 'wg0' && hop.fallbackTransitInboundTag.trim() !== '') {
        input.fallback_transit_inbound_tag = hop.fallbackTransitInboundTag.trim();
      }
      if (hop.transitUuid.trim() !== '') {
        input.transit_uuid = hop.transitUuid.trim();
      }
      if ((hop.poolGroup ?? '').trim() !== '') {
        input.pool_group = (hop.poolGroup ?? '').trim().toLowerCase();
        input.pool_strategy = hop.poolStrategy || 'urltest';
      }
      if (hop.transitProtocol) {
        input.transit_protocol = hop.transitProtocol;
      }
    }
    return input;
  });
}
