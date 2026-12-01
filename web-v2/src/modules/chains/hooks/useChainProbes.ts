import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiError } from '@/api/client';
import type { ChainProbeResultDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { chainsApi } from '../api/chains.queries';
import { computeTotalProbeRtt } from '../model/probeStates';

export interface ChainProbeError {
  code?: string;
  message: string;
}

export function useChainProbes() {
  const { toast } = useToast();
  const { t } = useI18n();

  const [probeResultsByChainId, setProbeResultsByChainId] = useState<Record<number, ChainProbeResultDTO>>({});
  const [probeErrorByChainId, setProbeErrorByChainId] = useState<Record<number, ChainProbeError>>({});
  const [probingChainIds, setProbingChainIds] = useState<ReadonlySet<number>>(() => new Set());

  const inFlightProbesRef = useRef<Set<number>>(new Set());
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const runProbe = useCallback(
    async ({ chainId, probeUrl }: { chainId: number; probeUrl?: string }) => {
      if (inFlightProbesRef.current.has(chainId)) return;
      inFlightProbesRef.current.add(chainId);
      setProbingChainIds((prev) => {
        const next = new Set(prev);
        next.add(chainId);
        return next;
      });

      try {
        const result = await chainsApi.probe(chainId, probeUrl ? { probe_url: probeUrl } : undefined);
        if (!mountedRef.current) return;
        setProbeResultsByChainId((prev) => ({ ...prev, [chainId]: result }));
        setProbeErrorByChainId((prev) => {
          if (!(chainId in prev)) return prev;
          const copy = { ...prev };
          delete copy[chainId];
          return copy;
        });
        toast({
          severity: result.ok ? 'success' : 'warning',
          title: result.ok
            ? t('chains.probePassedToast', { rtt: computeTotalProbeRtt(result) })
            : t('chains.probePartialFailToast'),
          description: result.gateway_probe?.egress_ip
            ? t('chains.probeEgressToastDesc', { ip: result.gateway_probe.egress_ip })
            : result.error || undefined,
        });
      } catch (err) {
        if (!mountedRef.current) return;
        const payload: ChainProbeError =
          err instanceof ApiError
            ? { code: err.code, message: err.error }
            : { message: err instanceof Error ? err.message : 'Probe request failed.' };
        setProbeErrorByChainId((prev) => ({
          ...prev,
          [chainId]: payload,
        }));
        toast({
          severity: 'error',
          title: t('chains.probeErrorToast'),
          description: payload.message,
        });
      } finally {
        inFlightProbesRef.current.delete(chainId);
        if (mountedRef.current) {
          setProbingChainIds((prev) => {
            if (!prev.has(chainId)) return prev;
            const next = new Set(prev);
            next.delete(chainId);
            return next;
          });
        }
      }
    },
    [toast, t],
  );

  const clearProbe = useCallback((chainId: number) => {
    setProbeResultsByChainId((prev) => {
      if (!(chainId in prev)) return prev;
      const copy = { ...prev };
      delete copy[chainId];
      return copy;
    });
    setProbeErrorByChainId((prev) => {
      if (!(chainId in prev)) return prev;
      const copy = { ...prev };
      delete copy[chainId];
      return copy;
    });
  }, []);

  return {
    probeResultsByChainId,
    probeErrorByChainId,
    probingChainIds,
    runProbe,
    clearProbe,
  };
}
