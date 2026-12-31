import { useEffect, useRef, useState } from 'react';

export function useProgressiveSlice<T>(items: readonly T[], enabled: boolean, initialCount = 30, step = 30) {
  const [visibleCount, setVisibleCount] = useState(initialCount);
  const sentinelRef = useRef<HTMLDivElement | null>(null);

  const visibleItems = items.slice(0, visibleCount);
  const remaining = Math.max(0, items.length - visibleItems.length);

  useEffect(() => {
    if (!enabled || remaining === 0 || typeof IntersectionObserver === 'undefined') return;
    const el = sentinelRef.current;
    if (!el) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          setVisibleCount((prev) => prev + step);
        }
      },
      { rootMargin: '160px' },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [enabled, remaining, step, visibleItems.length]);

  const loadMore = () => setVisibleCount((prev) => prev + step);
  const reset = () => setVisibleCount(initialCount);

  return { visibleItems, remaining, sentinelRef, loadMore, reset };
}
