import { useCallback, useEffect, useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { readProbePreferences } from '@/common/probePreferences';
import { useToast } from '@/common/ui';
import { useI18n, usePlural } from '@/i18n';
import { chainsApi, chainsKeys } from '../api/chains.queries';
import { summarizeProbeFailure } from '../model/canvasProbeView';
import {
  computeTotalProbeRtt,
  isProbeResultDegraded,
  summarizeDegradedProbeError,
} from '../model/probeStates';

export interface ChainProbeError {
  code?: string;
  message: string;
}

export interface ProbeAllProgress {
  running: boolean;
  completed: number;
  total: number;
  passed: number;
  failed: number;
}

const IDLE_PROBE_ALL: ProbeAllProgress = {
  running: false,
  completed: 0,
  total: 0,
  passed: 0,
  failed: 0,
};

export interface RunProbeOutcome {
  ok: boolean;
  result?: Schemas['ChainProbeResultDTO'];
  error?: ChainProbeError;
}

function buildPersistedProbePatch(result: Schemas['ChainProbeResultDTO']) {
  const degraded = isProbeResultDegraded(result);
  const status: 'ok' | 'degraded' | 'failed' = !result.ok ? 'failed' : degraded ? 'degraded' : 'ok';
  const rttMs = result.ok ? computeTotalProbeRtt(result) : 0;
  const failure = summarizeProbeFailure(result);
  const degradedErr = summarizeDegradedProbeError(result);
  const failErr =
    failure?.kind === 'hop' && failure.error && !failure.error.toLowerCase().startsWith('hop ')
      ? `hop ${failure.hopOrder}: ${failure.error}`
      : failure?.error || result.error || '';
  const error = !result.ok ? failErr : degradedErr;
  const probedAt = result.probed_at ?? new Date().toISOString();
  return {
    last_probe_ok: result.ok,
    last_probe_status: status,
    last_probe_rtt_ms: rttMs,
    last_probe_error: error,
    last_probe_at: probedAt,
  };
}

export function useChainProbes() {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const plural = usePlural();

  const [probeResultsByChainId, setProbeResultsByChainId] = useState<
    Record<number, Schemas['ChainProbeResultDTO']>
  >({});
  const [probeErrorByChainId, setProbeErrorByChainId] = useState<Record<number, ChainProbeError>>({});
  const [probingChainIds, setProbingChainIds] = useState<ReadonlySet<number>>(() => new Set());
  const [probeAllProgress, setProbeAllProgress] = useState<ProbeAllProgress>(IDLE_PROBE_ALL);

  const inFlightProbesRef = useRef<Map<number, Promise<RunProbeOutcome>>>(new Map());
  const probeAllRunningRef = useRef(false);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const runProbe = useCallback(
    async ({
      chainId,
      probeUrl,
      payloadProbe = false,
      payloadBytes,
      silent = false,
    }: {
      chainId: number;
      probeUrl?: string;
      payloadProbe?: boolean;
      payloadBytes?: number;
      silent?: boolean;
    }): Promise<RunProbeOutcome> => {
      const existing = inFlightProbesRef.current.get(chainId);
      if (existing) {
        return existing;
      }

      setProbingChainIds((prev) => {
        const next = new Set(prev);
        next.add(chainId);
        return next;
      });

      const promise: Promise<RunProbeOutcome> = (async () => {
        try {
          const resolvedUrl = probeUrl?.trim() || readProbePreferences().probeUrl || undefined;
          const body: {
            probe_url?: string;
            payload_probe?: boolean;
            payload_bytes?: number;
          } = {};
          if (resolvedUrl) body.probe_url = resolvedUrl;
          if (payloadProbe) body.payload_probe = true;
          if (typeof payloadBytes === 'number' && payloadBytes > 0) body.payload_bytes = payloadBytes;
          const result = await chainsApi.probe(chainId, Object.keys(body).length > 0 ? body : undefined);
          const persistedPatch = buildPersistedProbePatch(result);
          queryClient.setQueryData<Schemas['ChainListResponse']>(chainsKeys.all(), (old) => {
            if (!old) return old;
            return {
              ...old,
              items: old.items.map((item) => (item.id === chainId ? { ...item, ...persistedPatch } : item)),
            };
          });
          queryClient.setQueryData<Schemas['ChainDTO']>(chainsKeys.detail(chainId), (old) =>
            old ? { ...old, ...persistedPatch } : old,
          );
          if (!mountedRef.current) {
            return { ok: result.ok, result };
          }
          setProbeResultsByChainId((prev) => ({ ...prev, [chainId]: result }));
          setProbeErrorByChainId((prev) => {
            if (!(chainId in prev)) return prev;
            const copy = { ...prev };
            delete copy[chainId];
            return copy;
          });
          if (!silent) {
            const degraded = isProbeResultDegraded(result);
            toast({
              severity: result.ok && !degraded ? 'success' : 'warning',
              title: !result.ok
                ? t('chains.probePartialFailToast')
                : degraded
                  ? t('chains.probeDegradedToast', { rtt: computeTotalProbeRtt(result) })
                  : t('chains.probePassedToast', { rtt: computeTotalProbeRtt(result) }),
              description: degraded
                ? result.error || undefined
                : result.gateway_probe?.egress_ip
                  ? t('chains.probeEgressToastDesc', { ip: result.gateway_probe.egress_ip })
                  : result.error || undefined,
            });
          }
          return { ok: result.ok, result };
        } catch (err) {
          const payload: ChainProbeError =
            err instanceof ApiError
              ? { code: err.code, message: err.error }
              : { message: err instanceof Error ? err.message : t('chains.probeRequestFailedFallback') };
          if (mountedRef.current) {
            setProbeResultsByChainId((prev) => {
              if (!(chainId in prev)) return prev;
              const copy = { ...prev };
              delete copy[chainId];
              return copy;
            });
            setProbeErrorByChainId((prev) => ({
              ...prev,
              [chainId]: payload,
            }));
            if (!silent) {
              toast({
                severity: 'error',
                title: t('chains.probeErrorToast'),
                description: payload.message,
              });
            }
          }
          return { ok: false, error: payload };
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
      })();

      inFlightProbesRef.current.set(chainId, promise);
      return promise;
    },
    [queryClient, toast, t],
  );

  const runProbeAll = useCallback(
    async (chainIds: readonly number[], options?: { concurrency?: number }) => {
      if (probeAllRunningRef.current) return;
      const uniqueIds = Array.from(new Set(chainIds));
      if (uniqueIds.length === 0) return;

      probeAllRunningRef.current = true;
      setProbeAllProgress({
        running: true,
        completed: 0,
        total: uniqueIds.length,
        passed: 0,
        failed: 0,
      });

      const concurrency = Math.max(1, options?.concurrency ?? 2);
      let cursor = 0;
      let completed = 0;
      let passed = 0;
      let failed = 0;

      const worker = async () => {
        while (cursor < uniqueIds.length) {
          const idx = cursor;
          cursor += 1;
          const chainId = uniqueIds[idx]!;
          const outcome = await runProbe({ chainId, silent: true });
          if (!mountedRef.current) return;
          completed += 1;
          if (outcome.ok) {
            passed += 1;
          } else {
            failed += 1;
          }
          setProbeAllProgress({
            running: completed < uniqueIds.length,
            completed,
            total: uniqueIds.length,
            passed,
            failed,
          });
        }
      };

      try {
        const workerCount = Math.min(concurrency, uniqueIds.length);
        await Promise.all(Array.from({ length: workerCount }, () => worker()));

        if (mountedRef.current) {
          if (failed === 0) {
            toast({
              severity: 'success',
              title: plural(passed, {
                one: t('chains.probeAllPassedToastOne'),
                few: t('chains.probeAllPassedToastFew'),
                many: t('chains.probeAllPassedToast'),
                other: t('chains.probeAllPassedToast'),
              }),
            });
          } else if (passed === 0) {
            toast({
              severity: 'error',
              title: plural(failed, {
                one: t('chains.probeAllFailedToastOne'),
                few: t('chains.probeAllFailedToastFew'),
                many: t('chains.probeAllFailedToast'),
                other: t('chains.probeAllFailedToast'),
              }),
            });
          } else {
            toast({
              severity: 'warning',
              title: plural(
                uniqueIds.length,
                {
                  one: t('chains.probeAllMixedToastOne'),
                  few: t('chains.probeAllMixedToastFew'),
                  many: t('chains.probeAllMixedToast'),
                  other: t('chains.probeAllMixedToast'),
                },
                { total: uniqueIds.length, passed, failed },
              ),
            });
          }
        }
      } finally {
        probeAllRunningRef.current = false;
        if (mountedRef.current) {
          setProbeAllProgress((prev) => ({ ...prev, running: false }));
        }
      }
    },
    [plural, runProbe, toast, t],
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
    probeAllProgress,
    runProbe,
    runProbeAll,
    clearProbe,
  };
}
