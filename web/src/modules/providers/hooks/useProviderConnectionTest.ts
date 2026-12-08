import { useCallback, useEffect, useRef, useState } from 'react';
import type { ProviderDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { providersApi } from '../api/providers.queries';
import { toConnectionTestState } from '../model/providerHelpers';
import type { ProviderConnectionTestState } from '../model/providerHelpers';
import { formatProviderApiError } from './useProviderMutations';

export function useProviderConnectionTest() {
  const { toast } = useToast();
  const { t } = useI18n();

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

  const recordTestState = useCallback((id: number, state: ProviderConnectionTestState) => {
    setTestStatesById((prev) => ({ ...prev, [id]: state }));
  }, []);

  const runConnectionTest = useCallback(
    async (provider: ProviderDTO) => {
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

        if (res.ok) {
          const hintParts = [
            t('providers.connectionLatencyMs', { ms: res.latency_ms }),
            res.account_hint,
          ].filter(Boolean);
          toast({
            severity: 'success',
            title: t('providers.toastTestSuccess', { name: provider.name }),
            description: hintParts.join(' · ') || res.detail,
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
    [t, toast],
  );

  return {
    testingIds,
    testStatesById,
    runConnectionTest,
    recordTestState,
    clearTestState,
  };
}
