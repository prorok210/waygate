import { act, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useDiscardConfirm } from '../useDiscardConfirm';
import { useLimitPlusOnePagination } from '../useLimitPlusOnePagination';
import { useReducedMotion } from '../useReducedMotion';

describe('common/hooks', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });
  it('useLimitPlusOnePagination slices limit+1 rows and clamps pageSize', () => {
    const { result } = renderHook(() => useLimitPlusOnePagination({ pageSize: 2 }));
    expect(result.current.requestLimit).toBe(3);
    expect(result.current.offset).toBe(0);

    const first = result.current.slicePage(['a', 'b', 'c']);
    expect(first).toEqual({ visibleItems: ['a', 'b'], hasNext: true, hasPrev: false });

    act(() => {
      result.current.nextPage();
    });
    expect(result.current.page).toBe(1);
    expect(result.current.offset).toBe(2);

    const second = result.current.slicePage(['c']);
    expect(second).toEqual({ visibleItems: ['c'], hasNext: false, hasPrev: true });

    act(() => {
      result.current.prevPage();
    });
    expect(result.current.page).toBe(0);

    const { result: clamped } = renderHook(() => useLimitPlusOnePagination({ pageSize: 999 }));
    expect(clamped.current.pageSize).toBe(499);
    expect(clamped.current.requestLimit).toBe(500);

    const { result: nanFallback } = renderHook(() => useLimitPlusOnePagination({ pageSize: Number.NaN }));
    expect(nanFallback.current.pageSize).toBe(50);
    expect(nanFallback.current.requestLimit).toBe(51);

    const { result: infFallback } = renderHook(() =>
      useLimitPlusOnePagination({ pageSize: Number.POSITIVE_INFINITY }),
    );
    expect(infFallback.current.pageSize).toBe(50);
    expect(infFallback.current.requestLimit).toBe(51);
  });

  it('useReducedMotion tracks media query changes', () => {
    let listener: ((e: MediaQueryListEvent) => void) | null = null;
    vi.spyOn(window, 'matchMedia').mockImplementation((query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: (_type: string, cb: EventListenerOrEventListenerObject) => {
        listener = cb as (e: MediaQueryListEvent) => void;
      },
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    }));

    const { result } = renderHook(() => useReducedMotion());
    expect(result.current).toBe(false);

    act(() => {
      listener?.({ matches: true } as MediaQueryListEvent);
    });
    expect(result.current).toBe(true);
  });

  it('useDiscardConfirm resets whenever open or dirty becomes false', () => {
    const { result, rerender } = renderHook(
      ({ open, dirty }: { open: boolean; dirty: boolean }) => useDiscardConfirm(open, dirty),
      { initialProps: { open: true, dirty: true } },
    );

    expect(result.current.confirmDiscardOpen).toBe(false);

    act(() => {
      result.current.setConfirmDiscardOpen(true);
    });
    expect(result.current.confirmDiscardOpen).toBe(true);

    // Programmatic close resets confirmation so reopening while dirty does not leak stale state
    rerender({ open: false, dirty: false });
    expect(result.current.confirmDiscardOpen).toBe(false);

    rerender({ open: true, dirty: true });
    expect(result.current.confirmDiscardOpen).toBe(false);

    // Dirty toggle true -> false -> true while open also clears confirmation
    act(() => {
      result.current.setConfirmDiscardOpen(true);
    });
    expect(result.current.confirmDiscardOpen).toBe(true);

    rerender({ open: true, dirty: false });
    expect(result.current.confirmDiscardOpen).toBe(false);

    rerender({ open: true, dirty: true });
    expect(result.current.confirmDiscardOpen).toBe(false);
  });
});
