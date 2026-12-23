import { useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { registerDirtyGuard, type DirtyGuardScope } from '@/api/sseClient';
import { I18nContext } from '@/i18n';

export interface UseDirtyGuardOptions {
  isDirty: boolean;
  scope?: DirtyGuardScope;
  nodeId?: number;
  message?: string;
}

export function useDirtyGuard({ isDirty, scope, nodeId, message }: UseDirtyGuardOptions) {
  const i18n = useContext(I18nContext);
  const effectiveMessage =
    message ?? i18n?.t('common.unsavedLeave') ?? 'You have unsaved changes. Leave without saving?';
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
      event.returnValue = effectiveMessage;
    };

    window.addEventListener('beforeunload', handleBeforeUnload);
    return () => window.removeEventListener('beforeunload', handleBeforeUnload);
  }, [isDirty, effectiveMessage]);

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
