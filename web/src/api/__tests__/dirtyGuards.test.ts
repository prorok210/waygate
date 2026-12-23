import { describe, expect, it, vi } from 'vitest';
import {
  ALL_DIRTY_GUARD_SCOPES,
  hasAnyDirtyGuard,
  hasDirtyGuardForNode,
  hasDirtyGuardForScope,
  registerDirtyGuard,
} from '../dirtyGuards';

describe('dirtyGuards', () => {
  it('evaluates every declared DirtyGuardScope independently and clears on unregister', () => {
    for (const scope of ALL_DIRTY_GUARD_SCOPES) {
      const onRemoteUpdate = vi.fn();
      const unregister = registerDirtyGuard({
        scope,
        isDirty: () => true,
        onRemoteUpdate,
      });

      expect(hasDirtyGuardForScope(scope)).toBe(true);
      expect(onRemoteUpdate).toHaveBeenCalledTimes(1);
      expect(hasAnyDirtyGuard([scope])).toBe(true);
      expect(hasAnyDirtyGuard()).toBe(true);

      const unrelated = ALL_DIRTY_GUARD_SCOPES.find((candidate) => candidate !== scope)!;
      expect(hasDirtyGuardForScope(unrelated)).toBe(false);

      unregister();
      expect(hasDirtyGuardForScope(scope)).toBe(false);
    }

    expect(hasAnyDirtyGuard()).toBe(false);
  });

  it('preserves nodeId matching and node-scoped fallback behavior in hasDirtyGuardForNode', () => {
    const node7Cb = vi.fn();
    const nodeGenericCb = vi.fn();
    const cleanCb = vi.fn();

    const unreg7 = registerDirtyGuard({ nodeId: 7, isDirty: () => true, onRemoteUpdate: node7Cb });
    const unregGeneric = registerDirtyGuard({
      scope: 'node',
      isDirty: () => true,
      onRemoteUpdate: nodeGenericCb,
    });
    const unregClean = registerDirtyGuard({ nodeId: 7, isDirty: () => false, onRemoteUpdate: cleanCb });

    try {
      expect(hasDirtyGuardForNode(7)).toBe(true);
      expect(node7Cb).toHaveBeenCalledTimes(1);
      expect(nodeGenericCb).toHaveBeenCalledTimes(1);
      expect(cleanCb).not.toHaveBeenCalled();

      expect(hasDirtyGuardForNode(99)).toBe(true);
      expect(node7Cb).toHaveBeenCalledTimes(1);
      expect(nodeGenericCb).toHaveBeenCalledTimes(2);
    } finally {
      unreg7();
      unregGeneric();
      unregClean();
    }

    expect(hasDirtyGuardForNode(7)).toBe(false);
  });
});
