import { useCallback, useEffect, useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { providersApi } from '../api/providers.queries';
import { toConnectionTestState } from '../model/providerHelpers';
import type { ProviderConnectionTestState } from '../model/providerHelpers';
import { formatProviderApiError, updateCachedProviderTestStatus } from './useProviderMutations';

export function useProviderConnectionTest() {
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [testingIds, setTestingIds] = useState<ReadonlySet<number>>(() => new Set());
  const [testStatesById, setTestStatesById] = useState<Readonly<Record<number, ProviderConnectionTestState>>>(
    {},
  );

  const inFlightRef = useRef<Set<number>>(new Set());
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const clearTestState = useCallback((id: number) => {
    setTestStatesById((prev) => {
      if (!(id in prev)) return prev;
      const next = { ...prev };
      delete next[id];
      return next;
    });
  }, []);

  const recordTestState = useCallback(
    (id: number, state: ProviderConnectionTestState, persistInCache = false) => {
      setTestStatesById((prev) => ({ ...prev, [id]: state }));
      if (persistInCache) {
        updateCachedProviderTestStatus(queryClient, id, { ok: state.ok, detail: state.detail });
      }
    },
    [queryClient],
  );

  const runConnectionTest = useCallback(
    async (provider: Schemas['ProviderDTO']) => {
      if (inFlightRef.current.has(provider.id)) return;
      inFlightRef.current.add(provider.id);

      setTestingIds((prev) => {
        const next = new Set(prev);
        next.add(provider.id);
        return next;
      });

      try {
        const res = await providersApi.testById(provider.id);
        if (!mountedRef.current) return;
        const nextState = toConnectionTestState(res);
        setTestStatesById((prev) => ({ ...prev, [provider.id]: nextState }));
        updateCachedProviderTestStatus(queryClient, provider.id, { ok: res.ok, detail: res.detail });

        if (res.ok) {
          toast({
            severity: 'success',
            title: t('providers.toastTestSuccess', { name: provider.name }),
            description: res.detail || undefined,
          });
        } else {
          toast({
            severity: 'warning',
            title: t('providers.toastTestFailed', { name: provider.name }),
            description: res.detail || t('providers.connectionTestFailedTitle'),
          });
        }
      } catch (err) {
        const message = formatProviderApiError(err, t('providers.connectionTestFailedTitle'));
        if (mountedRef.current) {
          setTestStatesById((prev) => ({ ...prev, [provider.id]: { ok: false, detail: message } }));
          toast({
            severity: 'error',
            title: t('providers.toastTestFailed', { name: provider.name }),
            description: message,
          });
        }
      } finally {
        inFlightRef.current.delete(provider.id);
        if (mountedRef.current) {
          setTestingIds((prev) => {
            if (!prev.has(provider.id)) return prev;
            const next = new Set(prev);
            next.delete(provider.id);
            return next;
          });
        }
      }
    },
    [queryClient, t, toast],
  );

  return {
    testingIds,
    testStatesById,
    runConnectionTest,
    recordTestState,
    clearTestState,
  };
}
