import { act, renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { hasDirtyGuardForNode } from '../../api/sse';
import { useDirtyGuard } from '../useDirtyGuard';
import { useLimitPlusOnePagination } from '../useLimitPlusOnePagination';
import { useReducedMotion } from '../useReducedMotion';

describe('M1 hooks', () => {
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

  it('useDirtyGuard prevents unload when dirty and flags non-clobbering remote updates', () => {
    const { result, rerender } = renderHook(({ isDirty }) => useDirtyGuard({ isDirty, nodeId: 7 }), {
      initialProps: { isDirty: false },
    });

    expect(hasDirtyGuardForNode(7)).toBe(false);
    expect(result.current.hasRemoteUpdate).toBe(false);

    rerender({ isDirty: true });

    const beforeUnloadEvent = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(beforeUnloadEvent);
    expect(beforeUnloadEvent.defaultPrevented).toBe(true);

    act(() => {
      expect(hasDirtyGuardForNode(7)).toBe(true);
    });

    expect(result.current.hasRemoteUpdate).toBe(true);
    expect(result.current.remoteUpdatedAt).not.toBeNull();

    act(() => {
      result.current.clearRemoteUpdate();
    });
    expect(result.current.hasRemoteUpdate).toBe(false);
  });
});
