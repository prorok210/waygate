import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import {
  CANVAS_COMPACT_AUTO_FIT_MIN_SCALE,
  CANVAS_EDGE_WIDTH,
  CANVAS_EGRESS_WIDTH,
  CANVAS_ENTRY_WIDTH,
  CANVAS_HOP_WIDTH,
  CANVAS_MAX_SCALE,
  CANVAS_MIN_SCALE,
  CANVAS_PADDING_X,
  clampManualScale,
  computeAutoFitScale,
  computeNaturalCanvasWidth,
  formatZoomPercent,
  stepZoomScale,
} from '../model/canvasLayout';
import {
  type CanvasEdgeLabels,
  resolveCanvasEdgeView,
  resolveCanvasEgressNodeState,
  resolveCanvasHopProbeState,
  summarizeProbeFailure,
} from '../model/canvasProbeView';
import type { ChainDraft, ChainHopDraft } from '../model/chainDraft';
import { isInteractiveDragDescendant } from '../hooks/useChainDnd';
import {
  CANVAS_DROPZONE_ID,
  computeSlotReorderTarget,
  makeCatalogGatewayDragId,
  makeCatalogNodeDragId,
  makeDropSlotId,
  parseDropSlotId,
  resolveDropAction,
  resolveDropFeedback,
  scaleSortableTransform,
} from '../model/dragHelpers';
import { makeNode } from './fixtures';

const EDGE_LABELS: CanvasEdgeLabels = {
  probing: 'Probing…',
  skippedRelay: 'Skipped · —',
  skippedFail: 'Skipped (upstream failed)',
  failedShort: 'Failed ✗',
  directOk: 'Direct ✓',
  dropLabel: 'Drop',
  privateOverlay: 'Private',
};

const THREE_HOPS: ChainHopDraft[] = [
  {
    clientKey: 'h0',
    kind: 'node',
    nodeId: 1,
    gatewayId: null,
    transitFamily: 'ipv4',
    transitInboundTag: '',
    fallbackTransitInboundTag: '',
    transitUuid: '',
  },
  {
    clientKey: 'h1',
    kind: 'node',
    nodeId: 2,
    gatewayId: null,
    transitFamily: 'wg0',
    transitInboundTag: '',
    fallbackTransitInboundTag: '',
    transitUuid: '',
  },
  {
    clientKey: 'h2',
    kind: 'gateway',
    nodeId: null,
    gatewayId: 10,
    transitFamily: 'auto',
    transitInboundTag: '',
    fallbackTransitInboundTag: '',
    transitUuid: '',
  },
];

describe('canvasLayout zoom & auto-fit math', () => {
  it('computes natural canvas width from Clients + N hops + (N+1) edges + Egress', () => {
    const expectedOne =
      CANVAS_PADDING_X * 2 +
      CANVAS_ENTRY_WIDTH +
      1 * CANVAS_HOP_WIDTH +
      2 * CANVAS_EDGE_WIDTH +
      CANVAS_EGRESS_WIDTH;
    expect(computeNaturalCanvasWidth(1)).toBe(expectedOne);
    expect(computeNaturalCanvasWidth(0)).toBe(expectedOne);

    const threeWidth = computeNaturalCanvasWidth(3);
    const sixWidth = computeNaturalCanvasWidth(6);
    expect(threeWidth).toBe(expectedOne + 2 * (CANVAS_HOP_WIDTH + CANVAS_EDGE_WIDTH));
    expect(sixWidth).toBeGreaterThan(threeWidth);
  });

  it('keeps scale at 1.0 when viewport fits, scales down smoothly when overflowing, and floors at 0.45', () => {
    const w3 = computeNaturalCanvasWidth(3);
    expect(computeAutoFitScale(w3 + 100, w3)).toBe(1);

    const halfScale = computeAutoFitScale(Math.round(w3 * 0.72) + 16, w3);
    expect(halfScale).toBeGreaterThan(0.7);
    expect(halfScale).toBeLessThan(0.75);

    const w16 = computeNaturalCanvasWidth(16);
    expect(computeAutoFitScale(800, w16)).toBe(CANVAS_MIN_SCALE);
    expect(computeAutoFitScale(0, w3)).toBe(1);
    expect(computeAutoFitScale(Number.NaN, w3)).toBe(1);

    // Auto-fit allows scaling down cleanly so 2-4 hop chains never clip off the right edge
    for (const hops of [2, 3, 4]) {
      const scale = computeAutoFitScale(
        1040,
        computeNaturalCanvasWidth(hops),
        CANVAS_COMPACT_AUTO_FIT_MIN_SCALE,
      );
      expect(scale).toBeGreaterThanOrEqual(CANVAS_MIN_SCALE);
      expect(scale).toBeLessThanOrEqual(1);
    }
    expect(CANVAS_COMPACT_AUTO_FIT_MIN_SCALE).toBe(CANVAS_MIN_SCALE);
  });

  it('steps manual zoom cleanly within [0.45, 1.50] and formats rounded percentage', () => {
    expect(stepZoomScale(1, 'out')).toBe(0.9);
    expect(stepZoomScale(1, 'in')).toBe(1.1);
    expect(stepZoomScale(CANVAS_MIN_SCALE, 'out')).toBe(CANVAS_MIN_SCALE);
    expect(stepZoomScale(CANVAS_MAX_SCALE, 'in')).toBe(CANVAS_MAX_SCALE);
    expect(clampManualScale(2.4)).toBe(CANVAS_MAX_SCALE);
    expect(clampManualScale(0.1)).toBe(CANVAS_MIN_SCALE);
    expect(formatZoomPercent(0.846)).toBe('85%');
    expect(formatZoomPercent(1)).toBe('100%');
  });

  it('computes slot reorder targets accurately without off-by-one drift', () => {
    expect(computeSlotReorderTarget(0, 0, 3)).toBeNull();
    expect(computeSlotReorderTarget(0, 1, 3)).toBeNull();
    expect(computeSlotReorderTarget(0, 2, 3)).toBe(1);
    expect(computeSlotReorderTarget(0, 3, 3)).toBe(2);
    expect(computeSlotReorderTarget(2, 0, 3)).toBe(0);
    expect(computeSlotReorderTarget(2, 1, 3)).toBe(1);
    expect(computeSlotReorderTarget(2, 2, 3)).toBeNull();
    expect(computeSlotReorderTarget(2, 3, 3)).toBeNull();
  });

  it('scales sortable transforms accurately for zoomed canvas coordinates and parses dnd-kit IDs', () => {
    expect(scaleSortableTransform(null, 0.5)).toBeNull();
    expect(scaleSortableTransform({ x: 120, y: 0, scaleX: 1, scaleY: 1 }, 1)).toEqual({
      x: 120,
      y: 0,
      scaleX: 1,
      scaleY: 1,
    });
    expect(scaleSortableTransform({ x: 120, y: -30, scaleX: 1, scaleY: 1 }, 0.5)).toEqual({
      x: 240,
      y: -60,
      scaleX: 1,
      scaleY: 1,
    });
    expect(scaleSortableTransform({ x: 90, y: 0, scaleX: 1, scaleY: 1 }, 1.5)).toEqual({
      x: 60,
      y: 0,
      scaleX: 1,
      scaleY: 1,
    });
    expect(scaleSortableTransform({ x: 50, y: 0, scaleX: 1, scaleY: 1 }, 0)).toEqual({
      x: 50,
      y: 0,
      scaleX: 1,
      scaleY: 1,
    });

    expect(makeCatalogNodeDragId(7)).toBe('catalog-node-7');
    expect(makeCatalogGatewayDragId(12)).toBe('catalog-gw-12');
    expect(makeDropSlotId(3)).toBe('slot-3');
    expect(parseDropSlotId('slot-3')).toBe(3);
    expect(parseDropSlotId('slot-0')).toBe(0);
    expect(parseDropSlotId('hop-1')).toBeNull();
    expect(parseDropSlotId('slot-abc')).toBeNull();
  });

  it('resolves drop feedback and actions for catalog items and track hops across slots, cards, and canvas dropzone', () => {
    const haproxy = makeNode({ id: 1, name: 'edge-eu-01', core_type: 'haproxy' });
    const xray = makeNode({ id: 2, name: 'core-de-02', core_type: 'xray' });
    const nodesById = new Map([
      [haproxy.id, haproxy],
      [xray.id, xray],
    ]);
    const draft: ChainDraft = {
      name: 'demo',
      label: '',
      entryPort: 443,
      clientInboundTag: '',
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: THREE_HOPS,
    };

    // Catalog node over append canvas dropzone highlights append slot and inserts at end
    expect(
      resolveDropFeedback(
        { source: 'palette', kind: 'node', id: 99 },
        CANVAS_DROPZONE_ID,
        { type: 'canvas' },
        draft,
        nodesById,
      ),
    ).toEqual({
      dropSlot: { index: 3, state: 'valid' },
      dropCardIdx: null,
    });
    expect(
      resolveDropAction(
        { source: 'palette', kind: 'node', id: 99 },
        CANVAS_DROPZONE_ID,
        { type: 'canvas' },
        draft,
      ),
    ).toEqual({
      type: 'insert',
      kind: 'node',
      id: 99,
      insertAt: 3,
    });

    // Catalog gateway over Slot 0 reports invalid feedback
    expect(
      resolveDropFeedback(
        { source: 'palette', kind: 'gateway', id: 11 },
        'slot-0',
        { type: 'slot', slotIndex: 0 },
        draft,
        nodesById,
      ),
    ).toEqual({
      dropSlot: { index: 0, state: 'invalid' },
      dropCardIdx: null,
    });

    // Track hop over non-adjacent slot computes exact reorder target; adjacent slot is a no-op
    expect(
      resolveDropAction(
        { source: 'track', type: 'hop', hopKey: 'h0', index: 0 },
        'slot-3',
        { type: 'slot', slotIndex: 3 },
        draft,
      ),
    ).toEqual({
      type: 'reorder',
      fromIdx: 0,
      toIdx: 2,
    });
    expect(
      resolveDropAction(
        { source: 'track', type: 'hop', hopKey: 'h0', index: 0 },
        'slot-1',
        { type: 'slot', slotIndex: 1 },
        draft,
      ),
    ).toBeNull();

    // Track hop directly over another hop card reorders to that card's index
    expect(
      resolveDropAction(
        { source: 'track', type: 'hop', hopKey: 'h2', index: 2 },
        'h0',
        { type: 'hop', source: 'track', hopKey: 'h0', index: 0 },
        draft,
      ),
    ).toEqual({
      type: 'reorder',
      fromIdx: 2,
      toIdx: 0,
    });

    // Track hop over canvas dropzone is ignored
    expect(
      resolveDropAction(
        { source: 'track', type: 'hop', hopKey: 'h0', index: 0 },
        CANVAS_DROPZONE_ID,
        { type: 'canvas' },
        draft,
      ),
    ).toBeNull();
  });

  it('skips drag start on interactive descendants inside a card while allowing direct catalog button drags', () => {
    const card = document.createElement('div');
    const titleSpan = document.createElement('span');
    const removeBtn = document.createElement('button');
    const removeIcon = document.createElement('span');
    const combobox = document.createElement('div');
    combobox.setAttribute('role', 'combobox');
    removeBtn.appendChild(removeIcon);
    card.append(titleSpan, removeBtn, combobox);

    expect(isInteractiveDragDescendant(card, card)).toBe(false);
    expect(isInteractiveDragDescendant(titleSpan, card)).toBe(false);
    expect(isInteractiveDragDescendant(removeBtn, card)).toBe(true);
    expect(isInteractiveDragDescendant(removeIcon, card)).toBe(true);
    expect(isInteractiveDragDescendant(combobox, card)).toBe(true);

    const catalogButton = document.createElement('button');
    const catalogLabel = document.createElement('span');
    catalogButton.appendChild(catalogLabel);

    expect(isInteractiveDragDescendant(catalogButton, catalogButton)).toBe(false);
    expect(isInteractiveDragDescendant(catalogLabel, catalogButton)).toBe(false);
  });
});

describe('canvasProbeView & summarizeProbeFailure', () => {
  it('maps skipped relay, healthy link, crimson hop break point, and downstream skipped egress', () => {
    const failingProbe: Schemas['ChainProbeResultDTO'] = {
      chain_id: 1,
      ok: false,
      error: 'hop 1 failed',
      hops: [
        {
          hop_order: 0,
          from_kind: 'node',
          from_node_id: 1,
          from_node_name: 'edge-eu-01',
          from_gateway_id: null,
          from_gateway_name: null,
          to_kind: 'node',
          to_node_id: 2,
          to_node_name: 'core-de-02',
          to_gateway_id: null,
          to_gateway_name: null,
          transit_family: 'wg0',
          target: '10.250.0.2:8444',
          ok: true,
          rtt_ms: 4,
          skipped: true,
        },
        {
          hop_order: 1,
          from_kind: 'node',
          from_node_id: 2,
          from_node_name: 'core-de-02',
          from_gateway_id: null,
          from_gateway_name: null,
          to_kind: 'gateway',
          to_node_id: null,
          to_node_name: null,
          to_gateway_id: 10,
          to_gateway_name: 'gw-egress-01',
          transit_family: 'auto',
          target: '203.0.113.77:443',
          ok: false,
          rtt_ms: 0,
          error: 'connection refused',
        },
      ],
      gateway_probe: {
        ok: false,
        rtt_ms: 0,
        egress_ip: '',
        error: 'skipped: upstream failed',
      },
    };

    expect(summarizeProbeFailure(failingProbe)).toEqual({
      kind: 'hop',
      hopOrder: 1,
      error: 'connection refused',
    });

    // Edge 1 (Hop 0 -> Hop 1): Skipped relay
    const edge1 = resolveCanvasEdgeView({
      edgeIndex: 1,
      hops: THREE_HOPS,
      egressMode: 'gateway',
      probeResult: failingProbe,
      probing: false,
      labels: EDGE_LABELS,
    });
    expect(edge1.state).toBe('skipped-wg0');
    expect(edge1.label).toBe('Skipped · —');
    expect(edge1.isBreakPoint).toBe(false);

    // Edge 2 (Hop 1 -> Hop 2): Exact crimson break point
    const edge2 = resolveCanvasEdgeView({
      edgeIndex: 2,
      hops: THREE_HOPS,
      egressMode: 'gateway',
      probeResult: failingProbe,
      probing: false,
      labels: EDGE_LABELS,
    });
    expect(edge2.state).toBe('fail');
    expect(edge2.dashed).toBe(true);
    expect(edge2.isBreakPoint).toBe(true);
    expect(edge2.errorText).toContain('connection refused');
    expect(edge2.errorText).toContain('203.0.113.77:443');

    // Edge 3 (Egress): Downstream skipped-fail
    const edge3 = resolveCanvasEdgeView({
      edgeIndex: 3,
      hops: THREE_HOPS,
      egressMode: 'gateway',
      probeResult: failingProbe,
      probing: false,
      labels: EDGE_LABELS,
    });
    expect(edge3.state).toBe('skipped-fail');
    expect(edge3.isBreakPoint).toBe(false);

    // Hop & Egress node states
    expect(resolveCanvasHopProbeState({ hopIndex: 0, probeResult: failingProbe, probing: false })).toBe(
      'skipped-wg0',
    );
    expect(resolveCanvasHopProbeState({ hopIndex: 1, probeResult: failingProbe, probing: false })).toBe('ok');
    expect(resolveCanvasHopProbeState({ hopIndex: 2, probeResult: failingProbe, probing: false })).toBe(
      'fail',
    );
    expect(
      resolveCanvasEgressNodeState({ egressMode: 'gateway', probeResult: failingProbe, probing: false }),
    ).toBe('skipped-fail');
  });

  it('marks egress edge & node as break point when all hops pass but gateway egress probe fails', () => {
    const egressFailProbe: Schemas['ChainProbeResultDTO'] = {
      chain_id: 1,
      ok: false,
      hops: [
        {
          hop_order: 0,
          from_kind: 'node',
          from_node_id: 1,
          from_node_name: 'edge-eu-01',
          from_gateway_id: null,
          from_gateway_name: null,
          to_kind: 'node',
          to_node_id: 2,
          to_node_name: 'core-de-02',
          to_gateway_id: null,
          to_gateway_name: null,
          transit_family: 'wg0',
          target: '10.250.0.2:8444',
          ok: true,
          rtt_ms: 14,
        },
      ],
      gateway_probe: {
        ok: false,
        rtt_ms: 0,
        egress_ip: '',
        error: 'dial timeout',
      },
    };

    expect(summarizeProbeFailure(egressFailProbe)).toEqual({
      kind: 'egress',
      error: 'dial timeout',
    });

    const hops2 = THREE_HOPS.slice(0, 2);
    const edge1 = resolveCanvasEdgeView({
      edgeIndex: 1,
      hops: hops2,
      egressMode: 'gateway',
      probeResult: egressFailProbe,
      probing: false,
      labels: EDGE_LABELS,
    });
    expect(edge1.state).toBe('ok');
    expect(edge1.label).toBe('Private · 14 ms ✓');

    const egressEdge = resolveCanvasEdgeView({
      edgeIndex: 2,
      hops: hops2,
      egressMode: 'gateway',
      probeResult: egressFailProbe,
      probing: false,
      labels: EDGE_LABELS,
    });
    expect(egressEdge.state).toBe('fail');
    expect(egressEdge.isBreakPoint).toBe(true);
    expect(egressEdge.errorText).toBe('dial timeout');
    expect(
      resolveCanvasEgressNodeState({ egressMode: 'gateway', probeResult: egressFailProbe, probing: false }),
    ).toBe('fail');
  });

  it('maps real backend 1-based hop_order (to.hop.HopOrder = 1, 2, ...) onto inter-hop canvas edges and break points', () => {
    const backendTwoHopFail: Schemas['ChainProbeResultDTO'] = {
      chain_id: 2,
      ok: false,
      error: 'simulated transit probe failure',
      hops: [
        {
          hop_order: 1,
          from_kind: 'node',
          from_node_id: 1,
          from_node_name: 'edge-eu-01',
          from_gateway_id: null,
          from_gateway_name: null,
          to_kind: 'node',
          to_node_id: 2,
          to_node_name: 'core-de-02',
          to_gateway_id: null,
          to_gateway_name: null,
          transit_family: 'wg0',
          target: '10.250.0.2:8444',
          ok: false,
          rtt_ms: 0,
          error: 'simulated transit probe failure',
        },
      ],
      gateway_probe: {
        ok: false,
        rtt_ms: 0,
        egress_ip: '',
        error: 'skipped: upstream failed',
      },
    };

    const twoHops = THREE_HOPS.slice(0, 2);
    const transitEdge = resolveCanvasEdgeView({
      edgeIndex: 1,
      hops: twoHops,
      egressMode: 'gateway',
      probeResult: backendTwoHopFail,
      probing: false,
      labels: EDGE_LABELS,
    });
    expect(transitEdge.state).toBe('fail');
    expect(transitEdge.dashed).toBe(true);
    expect(transitEdge.isBreakPoint).toBe(true);
    expect(transitEdge.errorText).toContain('simulated transit probe failure');
    expect(transitEdge.errorText).toContain('10.250.0.2:8444');
    expect(resolveCanvasHopProbeState({ hopIndex: 0, probeResult: backendTwoHopFail, probing: false })).toBe(
      'ok',
    );
    expect(resolveCanvasHopProbeState({ hopIndex: 1, probeResult: backendTwoHopFail, probing: false })).toBe(
      'fail',
    );

    const backendThreeHop: Schemas['ChainProbeResultDTO'] = {
      chain_id: 3,
      ok: false,
      error: 'connection refused',
      hops: [
        {
          hop_order: 1,
          from_kind: 'node',
          from_node_id: 1,
          from_node_name: 'edge-eu-01',
          from_gateway_id: null,
          from_gateway_name: null,
          to_kind: 'node',
          to_node_id: 2,
          to_node_name: 'core-de-02',
          to_gateway_id: null,
          to_gateway_name: null,
          transit_family: 'wg0',
          target: '10.250.0.2:8444',
          ok: true,
          rtt_ms: 19,
        },
        {
          hop_order: 2,
          from_kind: 'node',
          from_node_id: 2,
          from_node_name: 'core-de-02',
          from_gateway_id: null,
          from_gateway_name: null,
          to_kind: 'gateway',
          to_node_id: null,
          to_node_name: null,
          to_gateway_id: 10,
          to_gateway_name: 'gw-egress-01',
          transit_family: 'auto',
          target: '203.0.113.77:443',
          ok: false,
          rtt_ms: 0,
          error: 'connection refused',
        },
      ],
    };

    const edge1 = resolveCanvasEdgeView({
      edgeIndex: 1,
      hops: THREE_HOPS,
      egressMode: 'gateway',
      probeResult: backendThreeHop,
      probing: false,
      labels: EDGE_LABELS,
    });
    expect(edge1.state).toBe('ok');
    expect(edge1.label).toBe('Private · 19 ms ✓');

    const edge2 = resolveCanvasEdgeView({
      edgeIndex: 2,
      hops: THREE_HOPS,
      egressMode: 'gateway',
      probeResult: backendThreeHop,
      probing: false,
      labels: EDGE_LABELS,
    });
    expect(edge2.state).toBe('fail');
    expect(edge2.isBreakPoint).toBe(true);
    expect(edge2.errorText).toContain('connection refused');
    expect(resolveCanvasHopProbeState({ hopIndex: 0, probeResult: backendThreeHop, probing: false })).toBe(
      'ok',
    );
    expect(resolveCanvasHopProbeState({ hopIndex: 1, probeResult: backendThreeHop, probing: false })).toBe(
      'ok',
    );
    expect(resolveCanvasHopProbeState({ hopIndex: 2, probeResult: backendThreeHop, probing: false })).toBe(
      'fail',
    );
  });
});
