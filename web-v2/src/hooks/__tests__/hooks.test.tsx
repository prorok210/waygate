import { act, renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { hasDirtyGuardForNode } from '../../api/sse';
import { useDirtyGuard } from '../useDirtyGuard';

describe('useDirtyGuard (legacy shim path)', () => {
  it('prevents unload when dirty and flags non-clobbering remote updates', () => {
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
