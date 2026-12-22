import { useCallback, useEffect, useRef } from 'react';
import type { PointerEvent } from 'react';

export interface UseTelemetryPointerScrubOptions {
  sourceCount: number;
  minTs: number;
  maxTs: number;
  yAxisWidth: number;
  rightMargin: number;
  onHoverTsChange: (ts: number | null) => void;
}

export function useTelemetryPointerScrub({
  sourceCount,
  minTs,
  maxTs,
  yAxisWidth,
  rightMargin,
  onHoverTsChange,
}: UseTelemetryPointerScrubOptions) {
  const hostElRef = useRef<HTMLDivElement | null>(null);
  const cachedRectRef = useRef<{ left: number; width: number } | null>(null);
  const rafIdRef = useRef<number | null>(null);
  const pendingClientXRef = useRef<number | null>(null);

  const refreshCachedRect = useCallback((el: HTMLDivElement | null) => {
    if (!el) {
      cachedRectRef.current = null;
      return null;
    }
    const rect = el.getBoundingClientRect();
    const cached = { left: rect.left, width: rect.width };
    cachedRectRef.current = cached;
    return cached;
  }, []);

  const cancelPendingRaf = useCallback(() => {
    if (rafIdRef.current !== null && typeof cancelAnimationFrame !== 'undefined') {
      cancelAnimationFrame(rafIdRef.current);
      rafIdRef.current = null;
    }
    pendingClientXRef.current = null;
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

  const emitHoverForClientX = useCallback(
    (clientX: number, fallbackEl: HTMLDivElement | null) => {
      if (sourceCount === 0) return;
      if (maxTs <= minTs) {
        onHoverTsChange(minTs);
        return;
      }
      const cached =
        cachedRectRef.current && cachedRectRef.current.width > 0
          ? cachedRectRef.current
          : refreshCachedRect(fallbackEl ?? hostElRef.current);
      if (!cached || cached.width <= 0) return;
      const activeLeft = cached.left + yAxisWidth;
      const activeWidth = Math.max(1, cached.width - yAxisWidth - rightMargin);
      const ratio = Math.max(0, Math.min(1, (clientX - activeLeft) / activeWidth));
      onHoverTsChange(minTs + ratio * (maxTs - minTs));
    },
    [maxTs, minTs, onHoverTsChange, refreshCachedRect, rightMargin, sourceCount, yAxisWidth],
  );

  const emitHoverRef = useRef(emitHoverForClientX);
  useEffect(() => {
    emitHoverRef.current = emitHoverForClientX;
  }, [emitHoverForClientX]);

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
      emitHoverForClientX(event.clientX, event.currentTarget);
    },
    [cancelPendingRaf, emitHoverForClientX, refreshCachedRect],
  );

  const handlePointerMove = useCallback(
    (event: PointerEvent<HTMLDivElement>) => {
      if (sourceCount === 0) return;
      const clientX = event.clientX;
      const target = event.currentTarget;
      if (typeof requestAnimationFrame === 'undefined') {
        emitHoverRef.current(clientX, target);
        return;
      }
      if (rafIdRef.current === null) {
        emitHoverRef.current(clientX, target);
        rafIdRef.current = requestAnimationFrame(() => {
          rafIdRef.current = null;
          const latestX = pendingClientXRef.current;
          pendingClientXRef.current = null;
          if (latestX !== null) {
            emitHoverRef.current(latestX, target);
          }
        });
        return;
      }
      pendingClientXRef.current = clientX;
    },
    [sourceCount],
  );

  const handlePointerLeave = useCallback(() => {
    cancelPendingRaf();
    onHoverTsChange(null);
  }, [cancelPendingRaf, onHoverTsChange]);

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
