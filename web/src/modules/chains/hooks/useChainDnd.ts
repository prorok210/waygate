import { useCallback, useMemo, useState } from 'react';
import type { PointerEvent as ReactPointerEvent } from 'react';
import {
  type CollisionDetection,
  type DragEndEvent,
  type DragOverEvent,
  type DragStartEvent,
  KeyboardSensor,
  MeasuringStrategy,
  PointerSensor,
  type PointerSensorOptions,
  closestCenter,
  pointerWithin,
  rectIntersection,
  useSensor,
  useSensors,
} from '@dnd-kit/core';
import { sortableKeyboardCoordinates } from '@dnd-kit/sortable';
import type { Schemas } from '@/api/types';
import type { ChainDraft } from '../model/chainDraft';
import {
  CANVAS_DROPZONE_ID,
  type ChainDragItemData,
  type ChainDropTargetData,
  type DropHighlight,
  parseDropSlotId,
  resolveDropAction,
  resolveDropFeedback,
} from '../model/dragHelpers';

export const INTERACTIVE_DESCENDANT_SELECTOR =
  'button, input, textarea, select, [role="combobox"], [role="option"]';

/**
 * Returns true when `target` is inside an interactive control *nested within*
 * `activatorRoot`, while still permitting dragging when `activatorRoot` itself
 * is the interactive element (such as a catalog resource button).
 */
export function isInteractiveDragDescendant(
  target: EventTarget | null,
  activatorRoot: EventTarget | null,
): boolean {
  if (!(target instanceof Element)) return false;
  const interactive = target.closest(INTERACTIVE_DESCENDANT_SELECTOR);
  if (!interactive) return false;
  if (activatorRoot instanceof Element) {
    if (interactive === activatorRoot) return false;
    if (!activatorRoot.contains(interactive)) return false;
  }
  return true;
}

export class ChainPointerSensor extends PointerSensor {
  static override activators = [
    {
      eventName: 'onPointerDown' as const,
      handler: (event: ReactPointerEvent, { onActivation }: PointerSensorOptions): boolean => {
        const native = event.nativeEvent;
        if (native.isPrimary === false || native.button !== 0) {
          return false;
        }
        if (isInteractiveDragDescendant(event.target, event.currentTarget)) {
          return false;
        }
        onActivation?.({ event: native });
        return true;
      },
    },
  ];
}

function isCanvasContainer(id: string, data: Record<string, unknown> | undefined): boolean {
  return id === CANVAS_DROPZONE_ID || data?.type === 'canvas';
}

function isSlotContainer(id: string, data: Record<string, unknown> | undefined): boolean {
  return data?.type === 'slot' || parseDropSlotId(id) !== null;
}

/**
 * Zoom-aware collision detection for the Chain Topology Builder:
 * - Catalog drags check pointer-within slots/cards first, then fall back to the
 *   canvas dropzone (cancelling cleanly if released outside the canvas).
 * - Hop card drags check pointer-within slots/cards first (with rect-intersection
 *   fallback for vertical drift) and restrict keyboard drags strictly to sortable cards.
 */
export const chainCollisionDetection: CollisionDetection = (args) => {
  const activeData = args.active.data.current as Partial<ChainDragItemData> | undefined;
  const isPalette = activeData?.source === 'palette';

  const slotTargets = [];
  const hopTargets = [];
  const canvasTargets = [];

  for (const container of args.droppableContainers) {
    const id = String(container.id);
    const data = container.data.current as Record<string, unknown> | undefined;
    if (isCanvasContainer(id, data)) {
      canvasTargets.push(container);
    } else if (isSlotContainer(id, data)) {
      slotTargets.push(container);
    } else {
      hopTargets.push(container);
    }
  }

  if (isPalette) {
    const specificTargets = [...slotTargets, ...hopTargets];
    if (args.pointerCoordinates) {
      const slotHits = pointerWithin({ ...args, droppableContainers: slotTargets });
      if (slotHits.length > 0) return slotHits;
      const hopHits = pointerWithin({ ...args, droppableContainers: hopTargets });
      if (hopHits.length > 0) return hopHits;
      return pointerWithin({ ...args, droppableContainers: canvasTargets });
    }
    const specificIntersections = rectIntersection({ ...args, droppableContainers: specificTargets });
    if (specificIntersections.length > 0) return specificIntersections;
    return rectIntersection({ ...args, droppableContainers: canvasTargets });
  }

  // Track hop reorder
  if (!args.pointerCoordinates) {
    // KeyboardSensor drag: snap strictly across sortable hop cards
    return closestCenter({ ...args, droppableContainers: hopTargets });
  }

  const slotHits = pointerWithin({ ...args, droppableContainers: slotTargets });
  if (slotHits.length > 0) return slotHits;

  const hopHits = pointerWithin({ ...args, droppableContainers: hopTargets });
  if (hopHits.length > 0) return hopHits;

  const intersections = rectIntersection({ ...args, droppableContainers: [...slotTargets, ...hopTargets] });
  if (intersections.length > 0) return intersections;

  return [];
};

const DND_MEASURING = {
  droppable: {
    strategy: MeasuringStrategy.Always,
  },
} as const;

export interface UseChainDndParams {
  draft: ChainDraft;
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>;
  onReorderHops: (fromIdx: number, toIdx: number) => void;
  onInsertCatalogResource: (kind: Schemas['ChainHopKind'], id: number, insertAt?: number) => void;
}

export function useChainDnd({ draft, nodesById, onReorderHops, onInsertCatalogResource }: UseChainDndParams) {
  const [activeDrag, setActiveDrag] = useState<ChainDragItemData | null>(null);
  const [activeInputMode, setActiveInputMode] = useState<'pointer' | 'keyboard' | null>(null);
  const [dropSlot, setDropSlot] = useState<DropHighlight | null>(null);
  const [dropCardIdx, setDropCardIdx] = useState<DropHighlight | null>(null);
  const [canvasScale, setCanvasScale] = useState<number>(1);

  const sensors = useSensors(
    useSensor(ChainPointerSensor, {
      activationConstraint: { distance: 6 },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );

  const resetDragState = useCallback(() => {
    setActiveDrag(null);
    setActiveInputMode(null);
    setDropSlot(null);
    setDropCardIdx(null);
  }, []);

  const handleDragStart = useCallback((event: DragStartEvent) => {
    const data = event.active.data.current as ChainDragItemData | undefined;
    if (!data || (data.source !== 'palette' && data.source !== 'track')) return;
    setActiveDrag(data);
    const isKeyboard = typeof KeyboardEvent !== 'undefined' && event.activatorEvent instanceof KeyboardEvent;
    setActiveInputMode(isKeyboard ? 'keyboard' : 'pointer');
    setDropSlot(null);
    setDropCardIdx(null);
  }, []);

  const handleDragOver = useCallback(
    (event: DragOverEvent) => {
      const data = (event.active.data.current as ChainDragItemData | undefined) ?? activeDrag;
      const overId = event.over ? String(event.over.id) : null;
      const overData = event.over?.data.current as Partial<ChainDropTargetData> | undefined;
      const feedback = resolveDropFeedback(data, overId, overData, draft, nodesById);
      setDropSlot(feedback.dropSlot);
      setDropCardIdx(feedback.dropCardIdx);
    },
    [activeDrag, draft, nodesById],
  );

  const handleDragEnd = useCallback(
    (event: DragEndEvent) => {
      const data = (event.active.data.current as ChainDragItemData | undefined) ?? activeDrag;
      const overId = event.over ? String(event.over.id) : null;
      const overData = event.over?.data.current as Partial<ChainDropTargetData> | undefined;
      const action = resolveDropAction(data, overId, overData, draft);
      resetDragState();
      if (!action) return;
      if (action.type === 'insert') {
        onInsertCatalogResource(action.kind, action.id, action.insertAt);
      } else {
        onReorderHops(action.fromIdx, action.toIdx);
      }
    },
    [activeDrag, draft, onInsertCatalogResource, onReorderHops, resetDragState],
  );

  const draggingHopIdx = useMemo(() => {
    if (activeDrag?.source !== 'track') return null;
    const idx = draft.hops.findIndex((h) => h.clientKey === activeDrag.hopKey);
    return idx >= 0 ? idx : null;
  }, [activeDrag, draft.hops]);

  const isPaletteDragging = activeDrag?.source === 'palette';
  const isDragging = activeDrag !== null;
  const disableSlotDroppables = activeDrag?.source === 'track' && activeInputMode === 'keyboard';

  const dndContextProps = useMemo(
    () => ({
      sensors,
      collisionDetection: chainCollisionDetection,
      measuring: DND_MEASURING,
      onDragStart: handleDragStart,
      onDragOver: handleDragOver,
      onDragEnd: handleDragEnd,
      onDragCancel: resetDragState,
    }),
    [handleDragEnd, handleDragOver, handleDragStart, resetDragState, sensors],
  );

  return {
    dndContextProps,
    activeDrag,
    draggingHopIdx,
    isDragging,
    isPaletteDragging,
    disableSlotDroppables,
    dropSlot,
    dropCardIdx,
    canvasScale,
    setCanvasScale,
    resetDragState,
  };
}
