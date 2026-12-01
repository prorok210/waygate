import { describe, expect, it } from 'vitest';
import { computePatchbayGeometry, resolvePatchbayMode } from '../patchbayGeometry';

describe('patchbayGeometry', () => {
  it('computes single-row horizontal segments and arrowheads when items <= maxPerRow', () => {
    const geo = computePatchbayGeometry({
      hopCount: 3,
      mode: 'desktop',
      maxPerRow: 5,
    });

    expect(geo.rows).toBe(1);
    expect(geo.nodes).toHaveLength(5); // entry + 3 hops + egress
    expect(geo.connectors).toHaveLength(4);
    expect(geo.connectors.every((c) => c.kind === 'horizontal')).toBe(true);
    for (const conn of geo.connectors) {
      expect(conn.pathD.startsWith('M ')).toBe(true);
      expect(conn.pathD).toContain(' L ');
      expect(conn.pathD).not.toContain(' C ');
      expect(conn.arrowPoints.split(' ')).toHaveLength(3);
    }
  });

  it('computes multi-row G2 cubic Bezier wrap connectors on tablet (2-lane wrap)', () => {
    const geo = computePatchbayGeometry({
      hopCount: 3,
      mode: 'tablet',
      maxPerRow: 3,
    });

    expect(geo.rows).toBe(2);
    expect(geo.nodes).toHaveLength(5);
    expect(geo.connectors).toHaveLength(4);

    // Edge 2 wraps from row 0 col 2 -> row 1 col 0
    const wrapEdge = geo.connectors[2];
    expect(wrapEdge?.kind).toBe('wrap');
    expect(wrapEdge?.pathD).toMatch(/^M .+ C .+ L .+ C /);

    // Pill is centered vertically in the mid-lane channel between row 0 and row 1
    const row0Node = geo.nodes[0]!;
    const row1Node = geo.nodes[3]!;
    expect(wrapEdge!.pillY).toBeGreaterThan(row0Node.y + row0Node.height);
    expect(wrapEdge!.pillY).toBeLessThan(row1Node.y);
  });

  it('computes vertical stepped pipeline with downward arrowheads on mobile', () => {
    const geo = computePatchbayGeometry({
      hopCount: 2,
      mode: 'mobile',
    });

    expect(geo.rows).toBe(4);
    expect(geo.maxPerRow).toBe(1);
    expect(geo.connectors).toHaveLength(3);
    expect(geo.connectors.every((c) => c.kind === 'vertical')).toBe(true);

    const firstConn = geo.connectors[0]!;
    expect(firstConn.pillX).toBe(geo.width / 2);
    // Downward triangle points share y for base and have tip below
    const pts = firstConn.arrowPoints.split(' ').map((p) => p.split(',').map(Number));
    expect(pts[1]![1]).toBeGreaterThan(pts[0]![1]!);
    expect(pts[1]![1]).toBeGreaterThan(pts[2]![1]!);
  });

  it('resolves responsive breakpoints deterministically', () => {
    expect(resolvePatchbayMode(390)).toEqual({ mode: 'mobile', maxPerRow: 1 });
    expect(resolvePatchbayMode(820)).toEqual({ mode: 'tablet', maxPerRow: 3 });
    expect(resolvePatchbayMode(1280)).toEqual({ mode: 'desktop', maxPerRow: 5 });
  });

  it('fits 1-hop modal preview and 2-hop tablet wrap without overflowing container bounds', () => {
    const modalOneHop = computePatchbayGeometry({
      hopCount: 1,
      mode: 'tablet',
      maxPerRow: 4,
    });
    expect(modalOneHop.rows).toBe(1);
    expect(modalOneHop.width).toBeLessThanOrEqual(790);

    const tabletTwoHop = computePatchbayGeometry({
      hopCount: 2,
      mode: 'tablet',
      maxPerRow: 3,
    });
    expect(tabletTwoHop.rows).toBe(2);
    expect(tabletTwoHop.width).toBeLessThanOrEqual(846);
  });
});
