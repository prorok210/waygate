export type PatchbayMode = 'desktop' | 'tablet' | 'mobile';
export type PatchbayItemKind = 'entry' | 'hop' | 'egress';
export type PatchbayConnectorKind = 'horizontal' | 'wrap' | 'vertical';

export interface PatchbayLayoutNode {
  id: string;
  kind: PatchbayItemKind;
  hopIndex?: number;
  row: number;
  col: number;
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface PatchbayConnector {
  id: string;
  edgeIndex: number;
  kind: PatchbayConnectorKind;
  pathD: string;
  arrowPoints: string;
  pillX: number;
  pillY: number;
  fromNodeId: string;
  toNodeId: string;
}

export interface PatchbayGeometry {
  width: number;
  height: number;
  rows: number;
  maxPerRow: number;
  mode: PatchbayMode;
  nodes: PatchbayLayoutNode[];
  connectors: PatchbayConnector[];
}

export interface ComputePatchbayGeometryInput {
  hopCount: number;
  mode: PatchbayMode;
  maxPerRow?: number;
}

export const PATCHBAY_ENTRY_W = 132;
export const PATCHBAY_ENTRY_H = 38;
export const PATCHBAY_HOP_W = 212;
export const PATCHBAY_HOP_H = 96;
export const PATCHBAY_EGRESS_W = 228;
export const PATCHBAY_EGRESS_H = 38;

const PADDING_X = 16;
const PADDING_Y = 20;
const GAP_X = 88;
const ROW_GAP_Y = 66;
const MOBILE_GAP_Y = 48;
const WRAP_CONTROL_OFFSET_X = 44;
const WRAP_MID_INSET_X = 18;

export function resolvePatchbayMode(containerWidth: number): {
  mode: PatchbayMode;
  maxPerRow: number;
} {
  if (containerWidth < 640) {
    return { mode: 'mobile', maxPerRow: 1 };
  }
  if (containerWidth < 960) {
    return { mode: 'tablet', maxPerRow: 3 };
  }
  return { mode: 'desktop', maxPerRow: 5 };
}

function makeRightArrowPoints(tipX: number, tipY: number): string {
  return `${tipX - 7},${tipY - 4} ${tipX},${tipY} ${tipX - 7},${tipY + 4}`;
}

function makeDownArrowPoints(tipX: number, tipY: number): string {
  return `${tipX - 4},${tipY - 7} ${tipX},${tipY} ${tipX + 4},${tipY - 7}`;
}

function getItemDimensions(kind: PatchbayItemKind): { width: number; height: number } {
  switch (kind) {
    case 'entry':
      return { width: PATCHBAY_ENTRY_W, height: PATCHBAY_ENTRY_H };
    case 'egress':
      return { width: PATCHBAY_EGRESS_W, height: PATCHBAY_EGRESS_H };
    case 'hop':
    default:
      return { width: PATCHBAY_HOP_W, height: PATCHBAY_HOP_H };
  }
}

export function computePatchbayGeometry({
  hopCount,
  mode,
  maxPerRow: explicitMaxPerRow,
}: ComputePatchbayGeometryInput): PatchbayGeometry {
  const safeHopCount = Math.max(0, hopCount);
  const maxPerRow = mode === 'mobile' ? 1 : Math.max(2, explicitMaxPerRow ?? (mode === 'tablet' ? 3 : 5));

  const descriptors: Array<{ id: string; kind: PatchbayItemKind; hopIndex?: number }> = [
    { id: 'entry', kind: 'entry' },
    ...Array.from({ length: safeHopCount }, (_, idx) => ({
      id: `hop-${idx}`,
      kind: 'hop' as const,
      hopIndex: idx,
    })),
    { id: 'egress', kind: 'egress' },
  ];

  if (mode === 'mobile') {
    const mobileColumnWidth = 264;
    const width = mobileColumnWidth + PADDING_X * 2;
    const centerX = width / 2;
    const nodes: PatchbayLayoutNode[] = [];
    let currentY = PADDING_Y;

    descriptors.forEach((desc, idx) => {
      const dims = getItemDimensions(desc.kind);
      const itemWidth = desc.kind === 'hop' ? mobileColumnWidth : dims.width;
      nodes.push({
        id: desc.id,
        kind: desc.kind,
        hopIndex: desc.hopIndex,
        row: idx,
        col: 0,
        x: centerX - itemWidth / 2,
        y: currentY,
        width: itemWidth,
        height: dims.height,
      });
      currentY += dims.height + (idx < descriptors.length - 1 ? MOBILE_GAP_Y : 0);
    });

    const connectors: PatchbayConnector[] = [];
    for (let i = 0; i < nodes.length - 1; i += 1) {
      const from = nodes[i];
      const to = nodes[i + 1];
      if (!from || !to) continue;
      const y1 = from.y + from.height;
      const y2 = to.y;
      connectors.push({
        id: `edge-${i}`,
        edgeIndex: i,
        kind: 'vertical',
        pathD: `M ${centerX} ${y1} L ${centerX} ${y2 - 6}`,
        arrowPoints: makeDownArrowPoints(centerX, y2),
        pillX: centerX,
        pillY: (y1 + y2) / 2,
        fromNodeId: from.id,
        toNodeId: to.id,
      });
    }

    return {
      width,
      height: currentY + PADDING_Y,
      rows: nodes.length,
      maxPerRow: 1,
      mode,
      nodes,
      connectors,
    };
  }

  // Desktop / Tablet multi-row deterministic grid
  const rowCount = Math.ceil(descriptors.length / maxPerRow);
  const rowsItems: Array<Array<{ id: string; kind: PatchbayItemKind; hopIndex?: number }>> = [];
  for (let r = 0; r < rowCount; r += 1) {
    rowsItems.push(descriptors.slice(r * maxPerRow, (r + 1) * maxPerRow));
  }

  const rowHeight = PATCHBAY_HOP_H;
  const hasWrap = rowCount > 1;
  const leftPad = PADDING_X + (hasWrap ? WRAP_CONTROL_OFFSET_X * 0.5 : 0);
  const rightPad = PADDING_X + (hasWrap ? WRAP_CONTROL_OFFSET_X * 0.75 : 0);
  const nodes: PatchbayLayoutNode[] = [];
  let maxRowRight = 0;

  rowsItems.forEach((rowItems, rowIdx) => {
    const rowTop = PADDING_Y + rowIdx * (rowHeight + ROW_GAP_Y);
    let cursorX = leftPad;

    rowItems.forEach((desc, colIdx) => {
      const dims = getItemDimensions(desc.kind);
      const y = rowTop + (rowHeight - dims.height) / 2;
      nodes.push({
        id: desc.id,
        kind: desc.kind,
        hopIndex: desc.hopIndex,
        row: rowIdx,
        col: colIdx,
        x: cursorX,
        y,
        width: dims.width,
        height: dims.height,
      });
      cursorX += dims.width;
      if (colIdx < rowItems.length - 1) {
        cursorX += GAP_X;
      }
    });

    maxRowRight = Math.max(maxRowRight, cursorX);
  });

  const connectors: PatchbayConnector[] = [];
  for (let i = 0; i < nodes.length - 1; i += 1) {
    const from = nodes[i];
    const to = nodes[i + 1];
    if (!from || !to) continue;

    const xOut = from.x + from.width;
    const yOut = from.y + from.height / 2;
    const xIn = to.x;
    const yIn = to.y + to.height / 2;

    if (from.row === to.row) {
      connectors.push({
        id: `edge-${i}`,
        edgeIndex: i,
        kind: 'horizontal',
        pathD: `M ${xOut} ${yOut} L ${xIn - 6} ${yIn}`,
        arrowPoints: makeRightArrowPoints(xIn, yIn),
        pillX: (xOut + xIn) / 2,
        pillY: yOut,
        fromNodeId: from.id,
        toNodeId: to.id,
      });
    } else {
      // Smooth G2 cubic Bezier S-curve with horizontal tangents (zero 90-deg elbows)
      const yMid = PADDING_Y + from.row * (rowHeight + ROW_GAP_Y) + rowHeight + ROW_GAP_Y / 2;
      const rightStartX = xOut - WRAP_MID_INSET_X;
      const leftEndX = xIn + WRAP_MID_INSET_X;
      const c1x = xOut + WRAP_CONTROL_OFFSET_X;
      const c2x = xIn - WRAP_CONTROL_OFFSET_X;

      const pathD = [
        `M ${xOut} ${yOut}`,
        `C ${c1x} ${yOut}, ${c1x} ${yMid}, ${rightStartX} ${yMid}`,
        `L ${leftEndX} ${yMid}`,
        `C ${c2x} ${yMid}, ${c2x} ${yIn}, ${xIn - 6} ${yIn}`,
      ].join(' ');

      connectors.push({
        id: `edge-${i}`,
        edgeIndex: i,
        kind: 'wrap',
        pathD,
        arrowPoints: makeRightArrowPoints(xIn, yIn),
        pillX: (xOut + xIn) / 2,
        pillY: yMid,
        fromNodeId: from.id,
        toNodeId: to.id,
      });
    }
  }

  const totalWidth = Math.max(480, maxRowRight + rightPad);
  const totalHeight = PADDING_Y * 2 + rowCount * rowHeight + Math.max(0, rowCount - 1) * ROW_GAP_Y;

  return {
    width: totalWidth,
    height: totalHeight,
    rows: rowCount,
    maxPerRow,
    mode,
    nodes,
    connectors,
  };
}
