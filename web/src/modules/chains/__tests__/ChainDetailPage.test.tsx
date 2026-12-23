import { useLocation } from '@tanstack/react-router';
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { clusterApi } from '@/modules/cluster';
import { gatewaysApi } from '@/modules/gateways';
import { nodesApi } from '@/modules/nodes';
import { subscriptionsApi } from '@/modules/subscriptions';
import { ChainDetailPage } from '@/pages/ChainDetailPage';
import { getRadixSelectOptions, renderWithRoutes, selectRadixOption } from '@/test/testUtils';
import { chainsApi } from '../api/chains.queries';
import { SAMPLE_CHAINS, SAMPLE_GATEWAYS, SAMPLE_NODES, makeGateway, makeNode } from './fixtures';

const FORBIDDEN_DEV_JARGON_RE =
  /POST \/api\/v1\/chains|PATCH \/api\/v1\/chains|TerminatingHopIdx|\[TERM\]|FAIL-CLOSED GRAPH VERIFIED|Reverse-topological|egress-first|\bL4\b/i;

function makeRect(left: number, top: number, width: number, height: number): DOMRect {
  return {
    x: left,
    y: top,
    left,
    top,
    width,
    height,
    right: left + width,
    bottom: top + height,
    toJSON: () => ({}),
  } as DOMRect;
}

function assignChainDndRects(scale = 1) {
  const catalogItems = document.querySelectorAll<HTMLElement>(
    '[data-testid^="catalog-node-"], [data-testid^="catalog-gateway-"]',
  );
  catalogItems.forEach((el, idx) => {
    const rect = makeRect(20, 140 + idx * 56, 240, 48);
    el.getBoundingClientRect = () => rect;
  });

  const viewport = document.querySelector<HTMLElement>('[data-testid="zoomable-canvas-viewport"]');
  if (viewport) {
    const viewportRect = makeRect(300, 100, 1100, 360);
    viewport.getBoundingClientRect = () => viewportRect;
  }

  const slotWidth = Math.round(136 * scale);
  const hopWidth = Math.round(248 * scale);
  const rowHeight = Math.round(220 * scale);
  let cursorX = 320;
  for (let i = 0; i < 20; i += 1) {
    const slot = document.querySelector<HTMLElement>(`[data-testid="canvas-drop-slot-${i}"]`);
    if (slot) {
      const slotRect = makeRect(cursorX, 160, slotWidth, rowHeight);
      slot.getBoundingClientRect = () => slotRect;
      cursorX += slotWidth;
    }
    const hop = document.querySelector<HTMLElement>(`[data-testid="canvas-hop-node-${i}"]`);
    if (hop) {
      const hopRect = makeRect(cursorX, 160, hopWidth, rowHeight);
      hop.getBoundingClientRect = () => hopRect;
      cursorX += hopWidth;
    } else if (!slot) {
      break;
    }
  }
}

function dispatchPointer(
  target: EventTarget,
  type: 'pointerdown' | 'pointermove' | 'pointerup',
  clientX: number,
  clientY: number,
) {
  const event = new PointerEvent(type, {
    bubbles: true,
    cancelable: true,
    clientX,
    clientY,
    button: 0,
    isPrimary: true,
    pointerId: 1,
  });
  target.dispatchEvent(event);
}

async function pointerDrag(
  source: HTMLElement,
  target: HTMLElement | { x: number; y: number },
  options: { scale?: number; onOver?: () => void } = {},
) {
  const scale = options.scale ?? 1;
  assignChainDndRects(scale);

  const sourceRect = source.getBoundingClientRect();
  const startX = sourceRect.left + sourceRect.width / 2;
  const startY = sourceRect.top + sourceRect.height / 2;

  act(() => {
    dispatchPointer(source, 'pointerdown', startX, startY);
  });
  act(() => {
    dispatchPointer(document, 'pointermove', startX + 12, startY);
  });

  assignChainDndRects(scale);
  const point =
    target instanceof HTMLElement
      ? (() => {
          const r = target.getBoundingClientRect();
          return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
        })()
      : target;

  act(() => {
    dispatchPointer(document, 'pointermove', point.x, point.y);
  });

  options.onOver?.();

  await act(async () => {
    dispatchPointer(document, 'pointerup', point.x, point.y);
    // Allow @dnd-kit AnimationManager microtask + AbstractPointerSensor 50ms click-guard cleanup
    await new Promise((resolve) => setTimeout(resolve, 60));
  });
}

function LocationProbe() {
  const { pathname } = useLocation();
  return <span data-testid="detail-pathname">{pathname}</span>;
}

function renderChainDetail(initialEntry: string, lang: 'en' | 'ru' = 'en') {
  return renderWithRoutes(
    [
      { path: '/chains', element: <div data-testid="chains-list-route">Chains List</div> },
      { path: '/chains/new', element: <ChainDetailPage mode="create" /> },
      { path: '/chains/$id', element: <ChainDetailPage mode="edit" /> },
    ],
    { initialEntries: [initialEntry], lang, extra: <LocationProbe /> },
  );
}

describe('ChainDetailPage & Interactive Live Canvas', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: SAMPLE_NODES });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: SAMPLE_GATEWAYS });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: SAMPLE_CHAINS });
    vi.spyOn(subscriptionsApi, 'list').mockResolvedValue({
      total: 1,
      items: [
        {
          id: 1,
          user_id: 1,
          name: 'sub-1',
          status: 'active',
          sub_token: 'example-sub-token',
          sub_url: 'https://sub.example.com/sub/example-sub-token',
          user_display_name: 'Alice',
          user_status: 'active',
          username: 'alice',
          vless_uuid: '11111111-2222-4333-8444-555555555555',
          xray_email: 'alice/sub-1',
          chain_ids: [1],
          chains: [],
          traffic_limit_bytes: 0,
          traffic_used_bytes: 0,
          traffic_reset_strategy: 'none',
          last_reset_at: null,
          expire_at: null,
          note: '',
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
        },
      ],
    });
  });

  it('renders existing chain detail with breadcrumbs, status pill, inline editing, dirty guard ConfirmDialog, Apply Now, and Delete', async () => {
    vi.spyOn(chainsApi, 'get').mockResolvedValue(SAMPLE_CHAINS[0]!);
    const patchSpy = vi.spyOn(chainsApi, 'patch').mockResolvedValue({
      ...SAMPLE_CHAINS[0]!,
      label: 'EU Relay Updated',
      updated_at: '2026-02-01T00:00:00Z',
    });
    const removeSpy = vi.spyOn(chainsApi, 'remove').mockResolvedValue({ ok: true });

    const { container } = renderChainDetail('/chains/1');

    expect(await screen.findByRole('heading', { name: 'eu-xhttp-relay' })).toBeInTheDocument();
    expect(screen.getByRole('navigation', { name: 'Breadcrumb' })).toHaveTextContent('Chains/eu-xhttp-relay');
    expect(screen.getByRole('button', { name: 'Probe Chain' })).toHaveAttribute('data-variant', 'secondary');
    expect(screen.getByRole('button', { name: 'Save Draft' })).toHaveAttribute('data-variant', 'secondary');
    expect(screen.getByRole('button', { name: 'Save Draft' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Apply Now' })).toHaveAttribute('data-variant', 'primary');
    expect(screen.getByRole('button', { name: 'Apply Now' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Delete' })).toHaveAttribute('data-variant', 'danger-outline');
    expect(container.textContent).not.toMatch(FORBIDDEN_DEV_JARGON_RE);

    // Hop role badges render on their own unclipped row below the Hop header bar
    const rolePill0 = screen.getByTestId('canvas-hop-role-0');
    const rolePill1 = screen.getByTestId('canvas-hop-role-1');
    expect(rolePill0).toHaveTextContent('Entry Relay');
    expect(rolePill1).toHaveTextContent('Client Termination');
    expect(rolePill1.querySelector('.truncate')).toBeNull();

    // Inline edit marks dirty and enables Save Draft and Apply Now
    fireEvent.change(screen.getByLabelText(/Display Label/i), { target: { value: 'EU Relay Updated' } });
    expect(screen.getByText('Modified (Unsaved)')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save Draft' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'Apply Now' })).toBeEnabled();

    // Cancel in edit mode reverts unsaved draft in-place without navigating away
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    await waitFor(() => {
      expect(screen.queryByText('Modified (Unsaved)')).not.toBeInTheDocument();
      expect(screen.getByLabelText(/Display Label/i)).toHaveValue('EU Relay');
    });

    // Re-apply inline edit before Save Draft
    fireEvent.change(screen.getByLabelText(/Display Label/i), { target: { value: 'EU Relay Updated' } });
    expect(screen.getByText('Modified (Unsaved)')).toBeInTheDocument();

    // Save Draft calls PATCH, clears dirty state, and shows honest draft toast without opening apply modal
    fireEvent.click(screen.getByRole('button', { name: 'Save Draft' }));
    await waitFor(() => {
      expect(patchSpy).toHaveBeenCalledWith(
        1,
        expect.objectContaining({
          name: 'eu-xhttp-relay',
          label: 'EU Relay Updated',
        }),
      );
    });
    expect(
      await screen.findByText('Queued in Pending Changes. Active sessions remain untouched until applied.'),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByText('Modified (Unsaved)')).not.toBeInTheDocument();
    });
    expect(screen.getByRole('button', { name: 'Save Draft' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Apply Now' })).toBeDisabled();
    expect(screen.queryByTestId('apply-changes-modal')).not.toBeInTheDocument();

    // Delete opens ConfirmDialog with bound subscriptions count and navigates back to /chains
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }));
    const deleteDialog = await screen.findByRole('alertdialog');
    expect(within(deleteDialog).getByText(/unlinks it from 1 bound subscription\./i)).toBeInTheDocument();
    fireEvent.click(within(deleteDialog).getByRole('button', { name: 'Delete Chain' }));
    await waitFor(() => {
      expect(removeSpy).toHaveBeenCalledWith(1);
    });
    expect(await screen.findByTestId('chains-list-route')).toBeInTheDocument();
  });

  it('supports @dnd-kit full-card hop dragging, DragOverlay, catalog drop, move buttons, keyboard reorder, and inline transit Select', async () => {
    const user = userEvent.setup({ delay: null });
    const extraXray = makeNode({ id: 3, name: 'exit-nl-03', core_type: 'xray' });
    const extraGw = makeGateway({ id: 11, name: 'gw-transit-02', protocol: 'trojan' });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [...SAMPLE_NODES, extraXray] });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: [...SAMPLE_GATEWAYS, extraGw] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });

    renderChainDetail('/chains/new');
    expect(await screen.findByRole('heading', { name: 'Create Chain' })).toBeInTheDocument();

    // Hop 0 initializes to core-de-02 (id=2); search & click exit-nl-03 from catalog to append Hop 1
    fireEvent.change(screen.getByLabelText('Search resource catalog'), { target: { value: 'exit-nl' } });
    fireEvent.click(screen.getByTestId('catalog-node-3'));

    expect(document.querySelector('#hop-target-0')).toHaveAttribute('data-value', '2');
    expect(document.querySelector('#hop-target-1')).toHaveAttribute('data-value', '3');

    // ENTIRE hop card is sortable via @dnd-kit (no legacy HTML5 draggable attribute) with cursor-grab
    const hop0Card = screen.getByTestId('canvas-hop-node-0');
    expect(hop0Card).not.toHaveAttribute('draggable');
    expect(hop0Card).toHaveAttribute('aria-roledescription', 'sortable');
    expect(hop0Card.className).toContain('cursor-grab');

    // Drag whole Hop 0 card onto append Drop Slot 2 -> shows DragOverlay, marks slot valid, reorders [2, 3] into [3, 2]
    const slot2 = screen.getByTestId('canvas-drop-slot-2');
    await pointerDrag(hop0Card, slot2, {
      onOver: () => {
        expect(screen.getByTestId('chain-drag-overlay-hop')).toBeInTheDocument();
        expect(screen.getByTestId('canvas-hop-node-0')).toHaveAttribute('data-dragging', 'true');
        expect(screen.getByTestId('canvas-drop-slot-2')).toHaveAttribute('data-drop-state', 'valid');
      },
    });
    expect(screen.queryByTestId('chain-drag-overlay-hop')).not.toBeInTheDocument();
    expect(document.querySelector('#hop-target-0')).toHaveAttribute('data-value', '3');
    expect(document.querySelector('#hop-target-1')).toHaveAttribute('data-value', '2');

    // Drag Hop 1 card directly onto Hop 0 card -> reorders [3, 2] back into [2, 3]
    await pointerDrag(screen.getByTestId('canvas-hop-node-1'), screen.getByTestId('canvas-hop-node-0'), {
      onOver: () => {
        expect(screen.getByTestId('chain-drag-overlay-hop')).toBeInTheDocument();
        expect(screen.getByTestId('canvas-hop-node-0')).toHaveAttribute('data-drop-state', 'valid');
      },
    });
    expect(screen.queryByTestId('chain-drag-overlay-hop')).not.toBeInTheDocument();
    expect(document.querySelector('#hop-target-0')).toHaveAttribute('data-value', '2');
    expect(document.querySelector('#hop-target-1')).toHaveAttribute('data-value', '3');

    // Interactive descendants (buttons/comboboxes) inside CanvasHopNode skip pointer drag activation
    const moveLeftBtn = screen.getByRole('button', { name: 'Move Hop 1 left' });
    assignChainDndRects(1);
    const btnRect = moveLeftBtn.getBoundingClientRect();
    act(() => {
      dispatchPointer(moveLeftBtn, 'pointerdown', btnRect.left + 4, btnRect.top + 4);
      dispatchPointer(document, 'pointermove', btnRect.left + 40, btnRect.top + 4);
    });
    expect(screen.queryByTestId('chain-drag-overlay-hop')).not.toBeInTheDocument();
    act(() => {
      dispatchPointer(document, 'pointerup', btnRect.left + 40, btnRect.top + 4);
    });

    // Explicit Move Left / Move Right buttons swap cleanly
    fireEvent.click(moveLeftBtn);
    expect(document.querySelector('#hop-target-0')).toHaveAttribute('data-value', '3');
    expect(document.querySelector('#hop-target-1')).toHaveAttribute('data-value', '2');
    fireEvent.click(screen.getByRole('button', { name: 'Move Hop 0 right' }));
    expect(document.querySelector('#hop-target-0')).toHaveAttribute('data-value', '2');
    expect(document.querySelector('#hop-target-1')).toHaveAttribute('data-value', '3');

    // Direct keyboard ArrowRight on focused Hop 0 card swaps to [3, 2]
    fireEvent.keyDown(screen.getByTestId('canvas-hop-node-0'), { key: 'ArrowRight' });
    expect(document.querySelector('#hop-target-0')).toHaveAttribute('data-value', '3');
    expect(document.querySelector('#hop-target-1')).toHaveAttribute('data-value', '2');

    // @dnd-kit KeyboardSensor (Space -> ArrowRight -> Space) swaps back to [2, 3]
    assignChainDndRects(1);
    const kbHop0 = screen.getByTestId('canvas-hop-node-0');
    kbHop0.focus();
    await act(async () => {
      fireEvent.keyDown(kbHop0, { key: ' ', code: 'Space' });
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    expect(screen.getByTestId('chain-drag-overlay-hop')).toBeInTheDocument();
    act(() => {
      fireEvent.keyDown(document, { key: 'ArrowRight', code: 'ArrowRight' });
    });
    await act(async () => {
      fireEvent.keyDown(document, { key: ' ', code: 'Space' });
      await Promise.resolve();
    });
    expect(screen.queryByTestId('chain-drag-overlay-hop')).not.toBeInTheDocument();
    expect(document.querySelector('#hop-target-0')).toHaveAttribute('data-value', '2');
    expect(document.querySelector('#hop-target-1')).toHaveAttribute('data-value', '3');

    // @dnd-kit KeyboardSensor Escape cancels cleanly without reordering
    const kbCancelHop0 = screen.getByTestId('canvas-hop-node-0');
    kbCancelHop0.focus();
    await act(async () => {
      fireEvent.keyDown(kbCancelHop0, { key: ' ', code: 'Space' });
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    expect(screen.getByTestId('chain-drag-overlay-hop')).toBeInTheDocument();
    act(() => {
      fireEvent.keyDown(document, { key: 'ArrowRight', code: 'ArrowRight' });
    });
    await act(async () => {
      fireEvent.keyDown(document, { key: 'Escape', code: 'Escape' });
      await Promise.resolve();
    });
    expect(screen.queryByTestId('chain-drag-overlay-hop')).not.toBeInTheDocument();
    expect(document.querySelector('#hop-target-0')).toHaveAttribute('data-value', '2');
    expect(document.querySelector('#hop-target-1')).toHaveAttribute('data-value', '3');

    // Inline transit family custom Select updates Hop 1 transit to Private / Overlay (API value: wg0)
    const transitSelect = document.querySelector('#hop-transit-1') as HTMLElement;
    await selectRadixOption(user, transitSelect, 'wg0');
    expect(transitSelect).toHaveAttribute('data-value', 'wg0');
    expect(transitSelect).toHaveTextContent('Private / Overlay');
    expect(screen.getByRole('button', { name: 'Private IP' })).toBeInTheDocument();

    // Drag gateway from Resource Catalog onto Slot 0 -> marked invalid and rejected
    fireEvent.change(screen.getByLabelText('Search resource catalog'), { target: { value: '' } });
    await user.click(screen.getByRole('tab', { name: /Gateways/i }));
    const gwBtn = await screen.findByTestId('catalog-gateway-11');
    await pointerDrag(gwBtn, screen.getByTestId('canvas-drop-slot-0'), {
      onOver: () => {
        expect(screen.getByTestId('chain-drag-overlay-catalog')).toHaveAttribute(
          'data-catalog-kind',
          'gateway',
        );
        expect(screen.getByTestId('canvas-drop-slot-0')).toHaveAttribute('data-drop-state', 'invalid');
      },
    });
    expect(document.querySelector('#hop-target-0')).toHaveAttribute('data-value', '2');

    // Drag gateway from Resource Catalog onto Drop Slot 2 -> inserts cleanly
    await pointerDrag(gwBtn, screen.getByTestId('canvas-drop-slot-2'), {
      onOver: () => {
        expect(screen.getByTestId('canvas-drop-slot-2')).toHaveAttribute('data-drop-state', 'valid');
      },
    });
    expect(document.querySelector('#hop-target-2')).toHaveAttribute('data-value', '11');

    // Remove Hop 2 via × button
    fireEvent.click(screen.getByRole('button', { name: 'Remove Hop 2' }));
    expect(screen.queryByTestId('canvas-hop-node-2')).not.toBeInTheDocument();

    // Drag unused node from Resource Catalog onto open canvas dropzone whitespace -> appends cleanly
    await user.click(screen.getByRole('tab', { name: /Nodes/i }));
    const edgeNodeBtn = await screen.findByTestId('catalog-node-1');
    await pointerDrag(
      edgeNodeBtn,
      { x: 360, y: 420 },
      {
        onOver: () => {
          expect(screen.getByTestId('chain-drag-overlay-catalog')).toHaveAttribute(
            'data-catalog-kind',
            'node',
          );
          expect(screen.getByTestId('canvas-drop-slot-2')).toHaveAttribute('data-drop-state', 'valid');
        },
      },
    );
    expect(document.querySelector('#hop-target-2')).toHaveAttribute('data-value', '1');

    // Dragging a catalog item and releasing outside the canvas cancels cleanly without inserting
    await user.click(screen.getByRole('tab', { name: /Gateways/i }));
    const gwCancelBtn = await screen.findByTestId('catalog-gateway-10');
    await pointerDrag(gwCancelBtn, { x: 100, y: 200 });
    expect(screen.queryByTestId('canvas-hop-node-3')).not.toBeInTheDocument();
  });

  it('automatically scales down long chains on auto-fit, allows manual -/+ zoom, and restores auto-fit via Fit button', async () => {
    const manyNodes = Array.from({ length: 6 }, (_, idx) =>
      makeNode({ id: 20 + idx, name: `node-eu-0${idx + 1}`, core_type: 'xray' }),
    );
    const sixHopChain: Schemas['ChainDTO'] = {
      id: 42,
      name: 'long-six-hop-chain',
      label: 'Long Route',
      entry_port: 443,
      egress_mode: 'direct',
      gateway_id: null,
      enabled: true,
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
      hops: manyNodes.map((n, idx) => ({
        id: 100 + idx,
        hop_order: idx,
        kind: 'node',
        node_id: n.id,
        node_name: n.name,
        gateway_id: null,
        gateway_name: '',
        transit_family: idx === 0 ? 'ipv4' : 'wg0',
        transit_inbound_tag: '',
        fallback_transit_inbound_tag: '',
        transit_uuid: '',
      })),
    };

    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: manyNodes });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [sixHopChain] });
    vi.spyOn(chainsApi, 'get').mockResolvedValue(sixHopChain);

    renderChainDetail('/chains/42');
    await screen.findByRole('heading', { name: 'long-six-hop-chain' });

    // Default container width (1040px) vs 6-hop natural width (~2808px) scales down to 0.45 floor
    const transformLayer = screen.getByTestId('canvas-transform-layer');
    // Default mode renders at readable scale (0.85-1.0) without auto-fit squeeze
    expect(transformLayer).toHaveAttribute('data-auto-fit', 'false');
    const readableScale = Number(transformLayer.getAttribute('data-zoom-scale'));
    expect(readableScale).toBeGreaterThanOrEqual(0.85);
    expect(readableScale).toBeLessThanOrEqual(1);

    // Clicking Fit enables auto-fit and scales down to the 0.45 floor
    fireEvent.click(screen.getByTestId('canvas-zoom-fit-btn'));
    expect(transformLayer).toHaveAttribute('data-auto-fit', 'true');
    const autoScale = Number(transformLayer.getAttribute('data-zoom-scale'));
    expect(autoScale).toBeLessThan(readableScale);
    expect(autoScale).toBeGreaterThanOrEqual(0.45);
    expect(screen.getByTestId('canvas-zoom-readout')).toHaveTextContent(`${Math.round(autoScale * 100)}%`);

    // Clicking + disables auto-fit and increases scale
    fireEvent.click(screen.getByRole('button', { name: 'Zoom in canvas' }));
    expect(transformLayer).toHaveAttribute('data-auto-fit', 'false');
    const zoomedInScale = Number(transformLayer.getAttribute('data-zoom-scale'));
    expect(zoomedInScale).toBeGreaterThan(autoScale);

    // Clicking Fit re-enables auto-fit and returns to autoScale
    fireEvent.click(screen.getByTestId('canvas-zoom-fit-btn'));
    expect(transformLayer).toHaveAttribute('data-auto-fit', 'true');
    expect(Number(transformLayer.getAttribute('data-zoom-scale'))).toBe(autoScale);

    // Dragging on a zoomed-out canvas (< 100%) matches overlay scale and reorders accurately
    await pointerDrag(screen.getByTestId('canvas-hop-node-0'), screen.getByTestId('canvas-hop-node-1'), {
      scale: autoScale,
      onOver: () => {
        const overlay = screen.getByTestId('chain-drag-overlay-hop');
        expect(Number(overlay.getAttribute('data-overlay-scale'))).toBeCloseTo(autoScale, 2);
      },
    });
    expect(document.querySelector('#hop-target-0')).toHaveAttribute('data-value', '21');
    expect(document.querySelector('#hop-target-1')).toHaveAttribute('data-value', '20');

    // ResizeObserver container resize updates auto-fit scale dynamically on a 2-hop chain
    const observers: Array<{ cb: ResizeObserverCallback; targets: Element[] }> = [];
    const originalRO = globalThis.ResizeObserver;
    class MockResizeObserver {
      private entry: { cb: ResizeObserverCallback; targets: Element[] };
      constructor(cb: ResizeObserverCallback) {
        this.entry = { cb, targets: [] };
        observers.push(this.entry);
      }
      observe(el: Element) {
        this.entry.targets.push(el);
      }
      unobserve() {}
      disconnect() {}
    }
    globalThis.ResizeObserver = MockResizeObserver as unknown as typeof ResizeObserver;
    try {
      vi.spyOn(chainsApi, 'get').mockResolvedValue(SAMPLE_CHAINS[0]!);
      vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: SAMPLE_NODES });
      const resizedView = renderChainDetail('/chains/1');
      await within(resizedView.container).findByRole('heading', { name: 'eu-xhttp-relay' });

      const layer = within(resizedView.container).getByTestId('canvas-transform-layer');
      const readout = within(resizedView.container).getByTestId('canvas-zoom-readout');

      // Initial 2-hop chain at 1040px viewport auto-fits cleanly with widened connector edges (0.85..1.00)
      const initialTwoHopScale = Number(layer.getAttribute('data-zoom-scale'));
      expect(initialTwoHopScale).toBeGreaterThanOrEqual(0.85);
      expect(initialTwoHopScale).toBeLessThanOrEqual(1);

      // Shrink viewport to 900px (< 2-hop natural width 1052px) -> scales down smoothly within [0.85, 0.90]
      for (const obs of observers) {
        obs.cb(
          obs.targets.map((target) => ({
            target,
            contentRect: { width: 900, height: 280 } as DOMRectReadOnly,
          })) as ResizeObserverEntry[],
          {} as ResizeObserver,
        );
      }
      await waitFor(() => {
        const s = Number(layer.getAttribute('data-zoom-scale'));
        expect(s).toBeLessThan(initialTwoHopScale);
        expect(s).toBeGreaterThanOrEqual(0.45);
      });

      // Shrink viewport to 760px -> readable mode holds at 0.85 floor; clicking Fit scales smoothly below 0.85
      const scaleAt900 = Number(layer.getAttribute('data-zoom-scale'));
      fireEvent.click(within(resizedView.container).getByTestId('canvas-zoom-fit-btn'));
      for (const obs of observers) {
        obs.cb(
          obs.targets.map((target) => ({
            target,
            contentRect: { width: 760, height: 280 } as DOMRectReadOnly,
          })) as ResizeObserverEntry[],
          {} as ResizeObserver,
        );
      }
      await waitFor(() => {
        const scaleAt760 = Number(layer.getAttribute('data-zoom-scale'));
        expect(scaleAt760).toBeLessThan(scaleAt900);
        expect(scaleAt760).toBeGreaterThanOrEqual(0.45);
        expect(readout.textContent).toBe(`${Math.round(scaleAt760 * 100)}%`);
      });
      resizedView.unmount();
    } finally {
      globalThis.ResizeObserver = originalRO;
    }
  });

  it('visualizes skipped relay, healthy RTT, crimson broken-link indicator + error callout directly on the canvas and renders ChainProbeTable below', async () => {
    const threeHopChain: Schemas['ChainDTO'] = {
      ...SAMPLE_CHAINS[0]!,
      hops: [
        ...SAMPLE_CHAINS[0]!.hops,
        {
          id: 3,
          hop_order: 2,
          kind: 'gateway',
          node_id: null,
          node_name: '',
          gateway_id: 10,
          gateway_name: 'gw-egress-01',
          transit_family: 'auto',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
      ],
    };
    const extraGw = makeGateway({ id: 11, name: 'gw-egress-02', protocol: 'vless' });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: [...SAMPLE_GATEWAYS, extraGw] });
    vi.spyOn(chainsApi, 'get').mockResolvedValue({ ...threeHopChain, gateway_id: 11 });

    const breakProbe: Schemas['ChainProbeResultDTO'] = {
      chain_id: 1,
      ok: false,
      error: 'hop 1 connection refused',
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
          error: 'Connection refused · dial timeout',
        },
      ],
      gateway_probe: {
        ok: false,
        rtt_ms: 0,
        egress_ip: '',
        error: 'skipped: upstream failed',
      },
    };
    const probeSpy = vi.spyOn(chainsApi, 'probe').mockResolvedValue(breakProbe);

    renderChainDetail('/chains/1');
    await screen.findByRole('heading', { name: 'eu-xhttp-relay' });

    // Before first probe: collapsed prompt bar with optional probe URL override
    expect(screen.getByTestId('chain-probe-prompt-collapsed')).toBeInTheDocument();
    expect(screen.queryByTestId('chain-probe-table')).not.toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('Probe URL override'), {
      target: { value: 'https://probe.example.com/check' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Probe Chain' }));

    await waitFor(() => {
      expect(probeSpy).toHaveBeenCalledWith(1, { probe_url: 'https://probe.example.com/check' });
    });

    // Edge 1: Skipped relay muted pill
    expect(await screen.findByTestId('canvas-edge-pill-1')).toHaveTextContent('Skipped · —');

    // Edge 2: Crimson broken-link indicator (✕ badge) + concise error callout directly below link
    expect(screen.getByTestId('canvas-edge-break-2')).toBeInTheDocument();
    expect(screen.getByTestId('canvas-edge-error-2')).toHaveTextContent('Connection refused · dial timeout');

    // Failing Hop 2 card gets crimson fail state + badge
    expect(screen.getByTestId('canvas-hop-node-2')).toHaveAttribute('data-probe-state', 'fail');
    expect(screen.getByTestId('canvas-hop-probe-fail-2')).toBeInTheDocument();

    // Downstream egress marked skipped
    expect(screen.getByTestId('canvas-egress-node')).toHaveAttribute('data-probe-state', 'skipped');

    // Stepwise ChainProbeTable expanded below canvas
    expect(screen.getByTestId('chain-probe-table')).toBeInTheDocument();
    expect(screen.getByTestId('probe-row-rtt-hop-edge-0')).toHaveTextContent('—');

    // Clearing probe restores collapsed prompt
    fireEvent.click(screen.getByRole('button', { name: 'Clear probe results for eu-xhttp-relay' }));
    expect(screen.getByTestId('chain-probe-prompt-collapsed')).toBeInTheDocument();
  });

  it('suppresses stale probe overlays and probe table when draft topology is edited and clears them on save', async () => {
    const threeHopChain: Schemas['ChainDTO'] = {
      ...SAMPLE_CHAINS[0]!,
      gateway_id: 11,
      hops: [
        ...SAMPLE_CHAINS[0]!.hops,
        {
          id: 3,
          hop_order: 2,
          kind: 'gateway',
          node_id: null,
          node_name: '',
          gateway_id: 10,
          gateway_name: 'gw-egress-01',
          transit_family: 'auto',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
      ],
    };
    const extraGw = makeGateway({ id: 11, name: 'gw-egress-02', protocol: 'vless' });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: [...SAMPLE_GATEWAYS, extraGw] });
    vi.spyOn(chainsApi, 'get').mockResolvedValue(threeHopChain);
    vi.spyOn(chainsApi, 'probe').mockResolvedValue({
      chain_id: 1,
      ok: false,
      error: 'hop 1 connection refused',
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
          error: 'Connection refused · dial timeout',
        },
      ],
    });
    const savedTwoHopChain: Schemas['ChainDTO'] = {
      ...SAMPLE_CHAINS[0]!,
      gateway_id: 11,
      updated_at: '2026-02-02T00:00:00Z',
    };
    const patchSpy = vi.spyOn(chainsApi, 'patch').mockResolvedValue(savedTwoHopChain);

    renderChainDetail('/chains/1');
    await screen.findByRole('heading', { name: 'eu-xhttp-relay' });

    fireEvent.click(screen.getByRole('button', { name: 'Probe Chain' }));
    expect(await screen.findByTestId('canvas-edge-break-2')).toBeInTheDocument();
    expect(screen.getByTestId('canvas-edge-error-2')).toHaveTextContent('Connection refused · dial timeout');
    expect(screen.getByTestId('canvas-hop-probe-fail-2')).toBeInTheDocument();
    expect(screen.getByTestId('chain-probe-table')).toBeInTheDocument();

    // Removing Hop 2 marks draft dirty -> stale break overlay, error banner, and probe table disappear immediately
    fireEvent.click(screen.getByRole('button', { name: 'Remove Hop 2' }));
    expect(screen.queryByTestId('canvas-edge-break-2')).not.toBeInTheDocument();
    expect(screen.queryByTestId('canvas-edge-error-2')).not.toBeInTheDocument();
    expect(screen.queryByTestId('canvas-hop-probe-fail-2')).not.toBeInTheDocument();
    expect(screen.queryByText(/Connection refused · dial timeout/)).not.toBeInTheDocument();
    expect(screen.queryByTestId('chain-probe-table')).not.toBeInTheDocument();
    expect(screen.getByTestId('chain-probe-prompt-collapsed')).toBeInTheDocument();
    expect(screen.getByTestId('canvas-hop-node-1')).toHaveAttribute('data-probe-state', 'idle');

    // Saving modified topology clears stored probe state so stale failures never snap back after Save Draft
    fireEvent.click(screen.getByRole('button', { name: 'Save Draft' }));
    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(screen.queryByText('Modified (Unsaved)')).not.toBeInTheDocument());
    expect(screen.queryByTestId('chain-probe-table')).not.toBeInTheDocument();
    expect(screen.getByTestId('chain-probe-prompt-collapsed')).toBeInTheDocument();
    expect(screen.getByTestId('canvas-hop-node-1')).toHaveAttribute('data-probe-state', 'idle');
  });

  it('preserves draft on 502 rollback in create mode, validates strict Entry Port, and navigates to /chains/:id on 201', async () => {
    const createSpy = vi
      .spyOn(chainsApi, 'create')
      .mockRejectedValueOnce(
        new ApiError({
          status: 502,
          code: 'reconcile_failed',
          error: 'cluster reconcile failed',
        }),
      )
      .mockResolvedValueOnce({
        id: 7,
        name: 'new-direct-chain',
        label: 'New Direct',
        entry_port: 2443,
        egress_mode: 'direct',
        gateway_id: null,
        enabled: true,
        hops: [
          {
            id: 10,
            hop_order: 0,
            kind: 'node',
            node_id: 2,
            node_name: 'core-de-02',
            gateway_id: null,
            gateway_name: '',
            transit_family: 'ipv4',
            transit_inbound_tag: '',
            fallback_transit_inbound_tag: '',
            transit_uuid: '',
          },
        ],
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      });
    vi.spyOn(chainsApi, 'get').mockResolvedValue({
      id: 7,
      name: 'new-direct-chain',
      label: 'New Direct',
      entry_port: 2443,
      egress_mode: 'direct',
      gateway_id: null,
      enabled: true,
      hops: [
        {
          id: 10,
          hop_order: 0,
          kind: 'node',
          node_id: 2,
          node_name: 'core-de-02',
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
      ],
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    });

    const { container } = renderChainDetail('/chains/new');
    await screen.findByRole('heading', { name: 'Create Chain' });
    expect(container.textContent).not.toMatch(FORBIDDEN_DEV_JARGON_RE);

    // Deferred name required error until blur
    const nameInput = screen.getByLabelText(/Chain Name/i);
    expect(nameInput).not.toHaveAttribute('aria-invalid', 'true');
    expect(screen.getByRole('button', { name: 'Apply Now' })).toBeDisabled();
    fireEvent.blur(nameInput);
    expect(nameInput).toHaveAttribute('aria-invalid', 'true');

    // Fill name & label
    fireEvent.change(nameInput, { target: { value: 'new-direct-chain' } });
    fireEvent.change(screen.getByLabelText(/Display Label/i), { target: { value: 'New Direct' } });

    // Strict port validation rejects 1e3 and out-of-range ports, while blank uses the explicit node default
    const portInput = screen.getByLabelText(/Entry Port/i);
    fireEvent.change(portInput, { target: { value: '1e3' } });
    expect(screen.getByRole('button', { name: 'Apply Now' })).toBeDisabled();
    fireEvent.change(portInput, { target: { value: '65536' } });
    expect(screen.getByRole('button', { name: 'Apply Now' })).toBeDisabled();
    fireEvent.change(portInput, { target: { value: '' } });
    expect(screen.getByRole('button', { name: 'Apply Now' })).toBeEnabled();
    fireEvent.change(portInput, { target: { value: '2443' } });
    expect(screen.getByRole('button', { name: 'Apply Now' })).toBeEnabled();

    // First submit returns 502 with rollback detail and preserves draft
    fireEvent.click(screen.getByRole('button', { name: 'Apply Now' }));
    expect(await screen.findByText('cluster reconcile failed')).toBeInTheDocument();
    expect(screen.getByText(/Rollback confirmed: database changes were reverted/i)).toBeInTheDocument();
    expect(nameInput).toHaveValue('new-direct-chain');

    // Retry succeeds -> navigates to /chains/7
    fireEvent.click(screen.getByRole('button', { name: 'Save Draft' }));
    await waitFor(() => {
      expect(createSpy).toHaveBeenCalledTimes(2);
    });
    await waitFor(() => {
      expect(screen.getByTestId('detail-pathname')).toHaveTextContent('/chains/7');
    });
  });

  it('handles HAProxy-only eligibility and invalid/404 chain IDs cleanly', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [SAMPLE_NODES[0]!] });

    const createView = renderChainDetail('/chains/new');
    await screen.findByRole('heading', { name: 'Create Chain' });
    const hop0Target = document.querySelector('#hop-target-0') as HTMLElement;
    expect(hop0Target).toHaveAttribute('data-value', '');
    const opts = await getRadixSelectOptions(user, hop0Target);
    expect(opts.find((o) => o.value === '1')?.disabled).toBe(true);
    expect(screen.getByRole('button', { name: 'Apply Now' })).toBeDisabled();
    createView.unmount();

    const invalidView = renderChainDetail('/chains/not-a-number');
    expect(await screen.findByText('Invalid chain ID')).toBeInTheDocument();
    invalidView.unmount();

    vi.spyOn(chainsApi, 'get').mockRejectedValue(
      new ApiError({ status: 404, code: 'not_found', error: 'chain not found' }),
    );
    renderChainDetail('/chains/999');
    expect(
      await screen.findByText('Chain #999 does not exist or has already been removed.'),
    ).toBeInTheDocument();
  });

  it('localizes catalog insert warnings and unexpected save fallback errors in RU mode', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(chainsApi, 'get').mockResolvedValue(SAMPLE_CHAINS[0]!);
    vi.spyOn(chainsApi, 'patch').mockRejectedValue('unexpected non-error save failure');

    renderChainDetail('/chains/1', 'ru');
    await screen.findByRole('heading', { name: 'eu-xhttp-relay' });
    const ruRolePill1 = screen.getByTestId('canvas-hop-role-1');
    expect(ruRolePill1).toHaveTextContent('Терминация клиентов');
    expect(ruRolePill1.querySelector('.truncate')).toBeNull();

    // Drag gateway from Resource Catalog onto Slot 0 -> RU warning toast
    await user.click(screen.getByRole('tab', { name: /Шлюзы/i }));
    const gwBtn = await screen.findByTestId('catalog-gateway-10');
    await pointerDrag(gwBtn, screen.getByTestId('canvas-drop-slot-0'));
    expect(await screen.findByText('Хоп 0 должен быть управляемым узлом.')).toBeInTheDocument();

    // Drag gateway already selected as chain egress onto append Slot 2 -> RU warning toast
    await pointerDrag(gwBtn, screen.getByTestId('canvas-drop-slot-2'));
    expect(await screen.findByText('Этот шлюз уже выбран как выход цепочки.')).toBeInTheDocument();

    // Drag already-used node onto append Slot 2 -> RU warning toast
    await user.click(screen.getByRole('tab', { name: /Узлы/i }));
    const nodeBtn = await screen.findByTestId('catalog-node-2');
    await pointerDrag(nodeBtn, screen.getByTestId('canvas-drop-slot-2'));
    expect(await screen.findByText('Этот узел уже используется в цепочке.')).toBeInTheDocument();

    // Non-Error save rejection displays RU fallback error message
    fireEvent.change(screen.getByLabelText(/Отображаемая метка/i), { target: { value: 'EU Updated' } });
    fireEvent.click(screen.getByRole('button', { name: 'Применить сейчас' }));
    expect(await screen.findByText('Не удалось сохранить цепочку.')).toBeInTheDocument();
  });

  it('disables core_type="none" nodes in Resource Catalog and hop target picker with localized hints (EN and RU)', async () => {
    const user = userEvent.setup({ delay: null });
    const unconfiguredNode = makeNode({
      id: 99,
      name: 'agent-fresh-99',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      public_ipv4: '198.51.100.99',
    });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [unconfiguredNode, ...SAMPLE_NODES] });

    const enView = renderChainDetail('/chains/new', 'en');
    await screen.findByRole('heading', { name: 'Create Chain' });

    // Catalog item is disabled and displays EN hint
    const catalogBtn = screen.getByTestId('catalog-node-99');
    expect(catalogBtn).toBeDisabled();
    expect(catalogBtn).toHaveAttribute('data-unconfigured', 'true');
    expect(catalogBtn).toHaveTextContent('Configure a core on this node first');

    // Hop 0 auto-selected configured Xray node (not unconfigured node #99), and picker disables #99 with hint
    const hop0Target = document.querySelector('#hop-target-0') as HTMLElement;
    expect(hop0Target).not.toHaveAttribute('data-value', '99');
    const enOpts = await getRadixSelectOptions(user, hop0Target);
    const noneOptEn = enOpts.find((o) => o.value === '99');
    expect(noneOptEn?.disabled).toBe(true);
    expect(noneOptEn?.text).toContain('Configure a core on this node first');
    enView.unmount();

    // RU localization check
    renderChainDetail('/chains/new', 'ru');
    await screen.findByRole('heading', { name: 'Создать цепочку' });
    const ruCatalogBtn = screen.getByTestId('catalog-node-99');
    expect(ruCatalogBtn).toBeDisabled();
    expect(ruCatalogBtn).toHaveTextContent('Сначала настройте ядро на узле');
    const ruHop0Target = document.querySelector('#hop-target-0') as HTMLElement;
    const ruOpts = await getRadixSelectOptions(user, ruHop0Target);
    const noneOptRu = ruOpts.find((o) => o.value === '99');
    expect(noneOptRu?.disabled).toBe(true);
    expect(noneOptRu?.text).toContain('Сначала настройте ядро на узле');
  });

  it('displays resolved default entry port without :Auto on ChainDetailPage SubHeaderStrip and Canvas entry node', async () => {
    const autoChain: Schemas['ChainDTO'] = {
      ...SAMPLE_CHAINS[0]!,
      entry_port: 0,
    };
    vi.spyOn(chainsApi, 'get').mockResolvedValue(autoChain);

    const { container } = renderChainDetail('/chains/1');
    await screen.findByRole('heading', { name: 'eu-xhttp-relay' });

    expect(container.textContent).not.toMatch(/:Auto\b/i);
    expect(screen.getByText(/Entry :443 \(default\)/)).toBeInTheDocument();
    const entryNode = screen.getByTestId('canvas-entry-node');
    expect(entryNode).toHaveTextContent('Clients :443');
    expect(entryNode).toHaveTextContent('default');
  });

  it('brackets IPv6 gateway endpoints in the egress gateway selector', async () => {
    const user = userEvent.setup({ delay: null });
    const ipv6Gw = makeGateway({
      id: 19,
      name: 'gw-ipv6-egress',
      protocol: 'vless',
      summary: { host: '2001:db8::55', port: 443, protocol: 'vless' },
    });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: [...SAMPLE_GATEWAYS, ipv6Gw] });

    renderChainDetail('/chains/new');
    await screen.findByRole('heading', { name: 'Create Chain' });

    await user.click(screen.getByRole('radio', { name: 'Gateway' }));
    const gwSelect = document.querySelector('#chain-egress-gateway-select') as HTMLElement;
    const opts = await getRadixSelectOptions(user, gwSelect);
    const v6Opt = opts.find((o) => o.value === '19');
    expect(v6Opt?.text).toContain('gw-ipv6-egress (vless · [2001:db8::55]:443)');
  });

  it('opens ApplyChangesModal on Apply Now and confirms pending cluster apply', async () => {
    vi.spyOn(chainsApi, 'get').mockResolvedValue(SAMPLE_CHAINS[0]!);
    const patchSpy = vi.spyOn(chainsApi, 'patch').mockResolvedValue({
      ...SAMPLE_CHAINS[0]!,
      label: 'Apply Immediately',
      updated_at: '2026-02-02T00:00:00Z',
    });
    vi.spyOn(clusterApi, 'pending').mockResolvedValue({
      has_pending: true,
      pending_count: 1,
      disruptive_count: 1,
      nodes: [
        {
          node_id: 2,
          node_name: 'core-de-02',
          core_type: 'xray',
          restart_mode: 'restart',
          disruptive: true,
          reason: 'config_changed',
        },
      ],
    });
    const applySpy = vi.spyOn(clusterApi, 'apply').mockResolvedValue({
      applied_count: 1,
      applied_nodes: [2],
      pending: {
        has_pending: false,
        pending_count: 0,
        disruptive_count: 0,
        nodes: [],
      },
    });

    renderChainDetail('/chains/1');
    await screen.findByRole('heading', { name: 'eu-xhttp-relay' });

    fireEvent.change(screen.getByLabelText(/Display Label/i), { target: { value: 'Apply Immediately' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply Now' }));

    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));
    const applyModal = await screen.findByTestId('apply-changes-modal');
    expect(await within(applyModal).findByText('core-de-02')).toBeInTheDocument();

    fireEvent.click(screen.getByTestId('apply-changes-confirm-btn'));
    await waitFor(() => expect(applySpy).toHaveBeenCalledTimes(1));
  });

  it('suppresses premature red validation banner on /chains/new until user interaction', async () => {
    renderChainDetail('/chains/new');
    await screen.findByRole('heading', { name: 'Create Chain' });

    expect(screen.queryByText('Chain name is required.')).not.toBeInTheDocument();

    const nameInput = screen.getByLabelText(/Chain Name/i);
    fireEvent.blur(nameInput);
    expect(screen.getAllByText('Chain name is required.').length).toBeGreaterThanOrEqual(1);
  });

  it('renders vertical mobile hop card list with 44px up/down/remove controls on viewports below 768px', async () => {
    vi.spyOn(chainsApi, 'get').mockResolvedValue(SAMPLE_CHAINS[0]!);
    const originalMatchMedia = window.matchMedia;
    window.matchMedia = vi.fn().mockImplementation((query: string) => ({
      matches: query.includes('767px'),
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    }));

    try {
      renderChainDetail('/chains/1');
      await screen.findByRole('heading', { name: 'eu-xhttp-relay' });

      expect(screen.getByTestId('chain-mobile-hop-list')).toBeInTheDocument();
      expect(screen.queryByTestId('zoomable-canvas-viewport')).not.toBeInTheDocument();

      const moveUpBtn = screen.getByRole('button', { name: 'Move Hop 1 up' });
      const moveDownBtn = screen.getByRole('button', { name: 'Move Hop 0 down' });
      const removeBtn = screen.getByRole('button', { name: 'Remove Hop 0' });
      expect(moveUpBtn.className).toContain('size-11');
      expect(moveDownBtn.className).toContain('size-11');
      expect(removeBtn.className).toContain('size-11');

      // Reorder Hop 1 up -> Hop 0 becomes core-de-02 (id=2), Hop 1 becomes edge-ru-01 (id=1)
      fireEvent.click(moveUpBtn);
      expect(document.querySelector('#hop-target-0')).toHaveAttribute('data-value', '2');
      expect(document.querySelector('#hop-target-1')).toHaveAttribute('data-value', '1');

      // Remove Hop 1 -> single hop remains
      fireEvent.click(screen.getByRole('button', { name: 'Remove Hop 1' }));
      expect(screen.queryByTestId('canvas-hop-node-1')).not.toBeInTheDocument();
    } finally {
      window.matchMedia = originalMatchMedia;
    }
  });

  it('keeps useBlocker active after edit-mode save when the user modifies the chain again', async () => {
    vi.spyOn(chainsApi, 'get').mockResolvedValue(SAMPLE_CHAINS[0]!);
    const patchSpy = vi.spyOn(chainsApi, 'patch').mockResolvedValue({
      ...SAMPLE_CHAINS[0]!,
      label: 'EU Relay Updated',
      updated_at: '2026-02-01T00:00:00Z',
    });

    renderChainDetail('/chains/1');
    expect(await screen.findByRole('heading', { name: 'eu-xhttp-relay' })).toBeInTheDocument();

    const labelInput = screen.getByLabelText(/Display Label/i);
    fireEvent.change(labelInput, { target: { value: 'EU Relay Updated' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save Draft' }));

    await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(screen.queryByText('Modified (Unsaved)')).not.toBeInTheDocument());

    fireEvent.change(labelInput, { target: { value: 'EU Relay Second Edit' } });
    expect(screen.getByText('Modified (Unsaved)')).toBeInTheDocument();

    const breadcrumb = screen.getByRole('navigation', { name: 'Breadcrumb' });
    fireEvent.click(within(breadcrumb).getByRole('link', { name: 'Chains' }));

    const dirtyDialog = await screen.findByRole('alertdialog');
    expect(within(dirtyDialog).getByText('Discard unsaved chain changes?')).toBeInTheDocument();
    fireEvent.click(within(dirtyDialog).getByRole('button', { name: 'Keep Editing' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(screen.getByTestId('detail-pathname')).toHaveTextContent('/chains/1');
  });
});
