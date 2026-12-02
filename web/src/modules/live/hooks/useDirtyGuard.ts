import { useCallback, useEffect, useMemo, useState } from 'react';
import { registerDirtyGuard } from '@/api/sseClient';

export interface UseDirtyGuardOptions {
  isDirty: boolean;
  nodeId?: number;
  message?: string;
}

export function useDirtyGuard({
  isDirty,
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
    return registerDirtyGuard({
      nodeId,
      isDirty: () => isDirty,
      onRemoteUpdate: markRemoteUpdate,
    });
  }, [isDirty, nodeId, markRemoteUpdate]);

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
