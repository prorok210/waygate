export const CANVAS_ENTRY_WIDTH = 112;
export const CANVAS_HOP_WIDTH = 248;
export const CANVAS_EDGE_WIDTH = 124;
export const CANVAS_EGRESS_WIDTH = 148;
export const CANVAS_PADDING_X = 16;
export const CANVAS_VIEWPORT_INSET_X = 16;
export const CANVAS_DEFAULT_HEIGHT = 276;

export const CANVAS_MIN_SCALE = 0.45;
export const CANVAS_DEFAULT_READABLE_MIN_SCALE = 0.85;
export const CANVAS_COMPACT_AUTO_FIT_MIN_SCALE = 0.45;
export const CANVAS_MAX_SCALE = 1.5;
export const CANVAS_ZOOM_STEP = 0.1;

export function computeNaturalCanvasWidth(hopCount: number): number {
  const safeHops = Math.max(1, hopCount);
  return (
    CANVAS_PADDING_X * 2 +
    CANVAS_ENTRY_WIDTH +
    safeHops * CANVAS_HOP_WIDTH +
    (safeHops + 1) * CANVAS_EDGE_WIDTH +
    CANVAS_EGRESS_WIDTH
  );
}

export function computeAutoFitScale(
  containerWidth: number,
  contentWidth: number,
  minScale = CANVAS_MIN_SCALE,
): number {
  if (!Number.isFinite(containerWidth) || !Number.isFinite(contentWidth)) {
    return 1;
  }
  if (containerWidth <= 0 || contentWidth <= 0) {
    return 1;
  }
  const availableWidth = Math.max(0, containerWidth - CANVAS_VIEWPORT_INSET_X);
  const floorScale = Math.max(CANVAS_MIN_SCALE, Math.min(1, minScale));
  if (availableWidth <= 0) {
    return floorScale;
  }
  if (availableWidth >= contentWidth) {
    return 1;
  }
  const raw = availableWidth / contentWidth;
  return Math.max(floorScale, Math.min(1, Number(raw.toFixed(4))));
}

export function clampManualScale(scale: number): number {
  if (!Number.isFinite(scale)) return 1;
  return Math.max(CANVAS_MIN_SCALE, Math.min(CANVAS_MAX_SCALE, Number(scale.toFixed(2))));
}

export function stepZoomScale(currentScale: number, direction: 'in' | 'out'): number {
  const delta = direction === 'in' ? CANVAS_ZOOM_STEP : -CANVAS_ZOOM_STEP;
  return clampManualScale(Math.round((currentScale + delta) * 100) / 100);
}

export function formatZoomPercent(scale: number): string {
  return `${Math.round(scale * 100)}%`;
}
