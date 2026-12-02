import { useEffect, useState } from 'react';
import type { RefObject } from 'react';

export function useContainerWidth(
  ref: RefObject<HTMLElement | null>,
  disabled: boolean,
  defaultWidth = 1080,
): number {
  const [measuredWidth, setMeasuredWidth] = useState<number>(defaultWidth);

  useEffect(() => {
    const el = ref.current;
    if (!el || disabled) return undefined;

    const updateWidth = () => {
      const next = el.clientWidth;
      if (next > 0) {
        setMeasuredWidth(next);
      }
    };

    updateWidth();
    if (typeof ResizeObserver === 'function') {
      const observer = new ResizeObserver((entries) => {
        for (const entry of entries) {
          if (entry.contentRect.width > 0) {
            setMeasuredWidth(entry.contentRect.width);
          }
        }
      });
      observer.observe(el);
      return () => observer.disconnect();
    }
    return undefined;
  }, [ref, disabled]);

  return measuredWidth;
}
