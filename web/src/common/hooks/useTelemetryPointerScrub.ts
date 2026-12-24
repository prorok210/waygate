import { useCallback, useEffect, useRef } from 'react';
import type { PointerEvent } from 'react';

export interface UseTelemetryPointerScrubOptions {
  sourceCount: number;
  minTs: number;
  maxTs: number;
  yAxisWidth: number;
  rightMargin: number;
  onHoverTsChange: (ts: number | null) => void;
  onHoverYChange?: (y: number | null) => void;
}

export function useTelemetryPointerScrub({
  sourceCount,
  minTs,
  maxTs,
  yAxisWidth,
  rightMargin,
  onHoverTsChange,
  onHoverYChange,
}: UseTelemetryPointerScrubOptions) {
  const hostElRef = useRef<HTMLDivElement | null>(null);
  const cachedRectRef = useRef<{ left: number; top: number; width: number; height: number } | null>(null);
  const rafIdRef = useRef<number | null>(null);
  const pendingPointerRef = useRef<{ clientX: number; clientY: number } | null>(null);

  const refreshCachedRect = useCallback((el: HTMLDivElement | null) => {
    if (!el) {
      cachedRectRef.current = null;
      return null;
    }
    const rect = el.getBoundingClientRect();
    const cached = { left: rect.left, top: rect.top, width: rect.width, height: rect.height };
    cachedRectRef.current = cached;
    return cached;
  }, []);

  const cancelPendingRaf = useCallback(() => {
    if (rafIdRef.current !== null && typeof cancelAnimationFrame !== 'undefined') {
      cancelAnimationFrame(rafIdRef.current);
      rafIdRef.current = null;
    }
    pendingPointerRef.current = null;
  }, []);

  useEffect(() => {
    if (typeof window === 'undefined') return;
    const invalidateRect = () => {
      cachedRectRef.current = null;
    };
    window.addEventListener('scroll', invalidateRect, { passive: true, capture: true });
    window.addEventListener('resize', invalidateRect, { passive: true });
    return () => {
      window.removeEventListener('scroll', invalidateRect, true);
      window.removeEventListener('resize', invalidateRect);
    };
  }, []);

  const bindHostElement = useCallback(
    (node: HTMLDivElement | null) => {
      hostElRef.current = node;
      if (!node) {
        cachedRectRef.current = null;
        cancelPendingRaf();
        return;
      }
      refreshCachedRect(node);
    },
    [cancelPendingRaf, refreshCachedRect],
  );

  const emitHoverForClientPos = useCallback(
    (clientX: number, clientY: number, fallbackEl: HTMLDivElement | null) => {
      if (sourceCount === 0) return;
      const cached =
        cachedRectRef.current && cachedRectRef.current.width > 0
          ? cachedRectRef.current
          : refreshCachedRect(fallbackEl ?? hostElRef.current);
      if (!cached || cached.width <= 0) return;
      onHoverYChange?.(Math.max(0, Math.min(cached.height, clientY - cached.top)));
      if (maxTs <= minTs) {
        onHoverTsChange(minTs);
        return;
      }
      const activeLeft = cached.left + yAxisWidth;
      const activeWidth = Math.max(1, cached.width - yAxisWidth - rightMargin);
      const ratio = Math.max(0, Math.min(1, (clientX - activeLeft) / activeWidth));
      onHoverTsChange(minTs + ratio * (maxTs - minTs));
    },
    [maxTs, minTs, onHoverTsChange, onHoverYChange, refreshCachedRect, rightMargin, sourceCount, yAxisWidth],
  );

  const emitHoverRef = useRef(emitHoverForClientPos);
  useEffect(() => {
    emitHoverRef.current = emitHoverForClientPos;
  }, [emitHoverForClientPos]);

  const handlePointerEnter = useCallback(
    (event: PointerEvent<HTMLDivElement>) => {
      refreshCachedRect(event.currentTarget);
    },
    [refreshCachedRect],
  );

  const handlePointerDown = useCallback(
    (event: PointerEvent<HTMLDivElement>) => {
      cancelPendingRaf();
      refreshCachedRect(event.currentTarget);
      emitHoverForClientPos(event.clientX, event.clientY, event.currentTarget);
    },
    [cancelPendingRaf, emitHoverForClientPos, refreshCachedRect],
  );

  const handlePointerMove = useCallback(
    (event: PointerEvent<HTMLDivElement>) => {
      if (sourceCount === 0) return;
      const clientX = event.clientX;
      const clientY = event.clientY;
      const target = event.currentTarget;
      if (typeof requestAnimationFrame === 'undefined') {
        emitHoverRef.current(clientX, clientY, target);
        return;
      }
      if (rafIdRef.current === null) {
        emitHoverRef.current(clientX, clientY, target);
        rafIdRef.current = requestAnimationFrame(() => {
          rafIdRef.current = null;
          const latest = pendingPointerRef.current;
          pendingPointerRef.current = null;
          if (latest !== null) {
            emitHoverRef.current(latest.clientX, latest.clientY, target);
          }
        });
        return;
      }
      pendingPointerRef.current = { clientX, clientY };
    },
    [sourceCount],
  );

  const handlePointerLeave = useCallback(() => {
    cancelPendingRaf();
    onHoverTsChange(null);
    onHoverYChange?.(null);
  }, [cancelPendingRaf, onHoverTsChange, onHoverYChange]);

  return {
    bindHostElement,
    refreshCachedRect,
    cancelPendingRaf,
    handlePointerEnter,
    handlePointerDown,
    handlePointerMove,
    handlePointerLeave,
  };
}
