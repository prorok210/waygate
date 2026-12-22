import type { Schemas } from '@/api/types';
import type { ChainDraft, ChainHopDraft } from './chainDraft';
import { resolveTerminatingHopIdx } from './graphValidation';
import {
  type AutoSelectedTransitInbound,
  autoSelectCompatibleTransitInbounds,
  sanitizeHopTransitInboundTags,
} from './transitInboundValidation';

export interface HopsTransitionResult {
  nextDraft: ChainDraft;
  inboundReset: boolean;
  entryPortCleared: boolean;
  autoSelected: AutoSelectedTransitInbound[];
}

export function applyHopsTransition(
  prev: ChainDraft,
  rawNextHops: ChainHopDraft[],
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
): HopsTransitionResult {
  const sanitizedHops = sanitizeHopTransitInboundTags(rawNextHops, nodesById);
  const { hops: nextHops, autoSelected } = autoSelectCompatibleTransitInbounds(
    prev.hops,
    sanitizedHops,
    nodesById,
  );
  let nextInboundTag = prev.clientInboundTag;
  let nextEntryPort = prev.entryPort;
  let inboundReset = false;
  let entryPortCleared = false;

  if (prev.clientInboundTag.trim() !== '') {
    const prevTermIdx = resolveTerminatingHopIdx(prev.hops, nodesById);
    const nextTermIdx = resolveTerminatingHopIdx(nextHops, nodesById);
    const prevTermNodeId = prevTermIdx >= 0 ? (prev.hops[prevTermIdx]?.nodeId ?? null) : null;
    const nextTermNodeId = nextTermIdx >= 0 ? (nextHops[nextTermIdx]?.nodeId ?? null) : null;

    if (prevTermNodeId !== nextTermNodeId) {
      nextInboundTag = '';
      inboundReset = true;
    } else if (prevTermIdx > 0 && nextTermIdx === 0 && prev.entryPort !== 0) {
      nextEntryPort = 0;
      entryPortCleared = true;
    }
  }

  return {
    nextDraft: {
      ...prev,
      hops: nextHops,
      clientInboundTag: nextInboundTag,
      entryPort: nextEntryPort,
    },
    inboundReset,
    entryPortCleared,
    autoSelected,
  };
}
