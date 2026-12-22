import { useCallback, useEffect, useMemo, useState } from 'react';
import { registerDirtyGuard, type DirtyGuardScope } from '@/api/sseClient';

export interface UseDirtyGuardOptions {
  isDirty: boolean;
  scope?: DirtyGuardScope;
  nodeId?: number;
  message?: string;
}

export function useDirtyGuard({
  isDirty,
  scope,
  nodeId,
  message = 'You have unsaved changes. Leave without saving?',
}: UseDirtyGuardOptions) {
  const [hasRemoteUpdate, setHasRemoteUpdate] = useState(false);
  const [remoteUpdatedAt, setRemoteUpdatedAt] = useState<number | null>(null);

  const markRemoteUpdate = useCallback(() => {
    setHasRemoteUpdate(true);
    setRemoteUpdatedAt(Date.now());
  }, []);

  const clearRemoteUpdate = useCallback(() => {
    setHasRemoteUpdate(false);
    setRemoteUpdatedAt(null);
  }, []);

  useEffect(() => {
    if (typeof window === 'undefined' || !isDirty) {
      return;
    }

    const handleBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = message;
    };

    window.addEventListener('beforeunload', handleBeforeUnload);
    return () => window.removeEventListener('beforeunload', handleBeforeUnload);
  }, [isDirty, message]);

  useEffect(() => {
    const resolvedScope: DirtyGuardScope = scope ?? (nodeId !== undefined ? 'node' : 'form');
    return registerDirtyGuard({
      scope: resolvedScope,
      nodeId,
      isDirty: () => isDirty,
      onRemoteUpdate: markRemoteUpdate,
    });
  }, [isDirty, scope, nodeId, markRemoteUpdate]);

  return useMemo(
    () => ({
      isDirty,
      hasRemoteUpdate,
      remoteUpdatedAt,
      markRemoteUpdate,
      clearRemoteUpdate,
    }),
    [isDirty, hasRemoteUpdate, remoteUpdatedAt, markRemoteUpdate, clearRemoteUpdate],
  );
}
