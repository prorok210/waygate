import type { Schemas } from '@/api/types';
import { getNodeCoreType } from './chainDraft';
import {
  type EffectiveTransitInboundResult,
  resolveEffectiveNodeTransitInbound,
} from './transitInboundValidation';

export interface HopTransitInboundControlState {
  effective: EffectiveTransitInboundResult;
  showSelect: boolean;
  showFallbackSelect: boolean;
  showCreateAction: boolean;
  effectivePrimaryTag: string;
}

export function getHopTransitInboundControlState(params: {
  index: number;
  isTerminating: boolean;
  hopKind: 'node' | 'gateway';
  transitFamily: Schemas['ChainHopTransitFamily'];
  transitInboundTag: string;
  fallbackTransitInboundTag?: string;
  transitInboundsCount: number;
  prevNode?: Schemas['NodeDTO'];
  selectedNode?: Schemas['NodeDTO'];
  hasCreateHandler: boolean;
}): HopTransitInboundControlState {
  const {
    index,
    isTerminating,
    hopKind,
    transitFamily,
    transitInboundTag,
    fallbackTransitInboundTag = '',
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
  const eligible = index > 0 && !isTerminating && hopKind === 'node' && transitFamily !== 'wg0';
  const showSelect =
    eligible &&
    (transitInboundsCount > 1 ||
      transitInboundTag.trim() !== '' ||
      fallbackTransitInboundTag.trim() !== '' ||
      isCrossCoreNonWg0);
  const showFallbackSelect =
    eligible && (transitInboundsCount > 1 || fallbackTransitInboundTag.trim() !== '');
  const showCreateAction =
    isCrossCoreNonWg0 && !effective.hasCompatibleTransit && Boolean(selectedNode) && hasCreateHandler;
  const effectivePrimaryTag = effective.descriptor?.tag ?? transitInboundTag.trim();
  return { effective, showSelect, showFallbackSelect, showCreateAction, effectivePrimaryTag };
}
