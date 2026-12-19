import type { ChainHopTransitFamily, NodeDTO } from '@/api/types';
import { getNodeCoreType } from './chainDraft';
import {
  type EffectiveTransitInboundResult,
  resolveEffectiveNodeTransitInbound,
} from './transitInboundValidation';

export interface HopTransitInboundControlState {
  effective: EffectiveTransitInboundResult;
  showSelect: boolean;
  showCreateAction: boolean;
}

export function getHopTransitInboundControlState(params: {
  index: number;
  isTerminating: boolean;
  hopKind: 'node' | 'gateway';
  transitFamily: ChainHopTransitFamily;
  transitInboundTag: string;
  transitInboundsCount: number;
  prevNode?: NodeDTO;
  selectedNode?: NodeDTO;
  hasCreateHandler: boolean;
}): HopTransitInboundControlState {
  const {
    index,
    isTerminating,
    hopKind,
    transitFamily,
    transitInboundTag,
    transitInboundsCount,
    prevNode,
    selectedNode,
    hasCreateHandler,
  } = params;
  const effective = resolveEffectiveNodeTransitInbound({
    prevNode,
    targetNode: selectedNode,
    transitFamily,
    tag: transitInboundTag,
  });
  const isCrossCoreNonWg0 =
    index > 0 &&
    !isTerminating &&
    hopKind === 'node' &&
    transitFamily !== 'wg0' &&
    Boolean(prevNode) &&
    getNodeCoreType(prevNode) === 'singbox' &&
    getNodeCoreType(selectedNode) === 'xray';
  const showSelect =
    index > 0 &&
    !isTerminating &&
    hopKind === 'node' &&
    transitFamily !== 'wg0' &&
    (transitInboundsCount > 1 || transitInboundTag.trim() !== '' || isCrossCoreNonWg0);
  const showCreateAction =
    isCrossCoreNonWg0 && !effective.hasCompatibleTransit && Boolean(selectedNode) && hasCreateHandler;
  return { effective, showSelect, showCreateAction };
}
