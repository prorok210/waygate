import { useCallback, useEffect, useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import type { GatewayDTO, GatewayListResponse, NodeDTO } from '@/api/types';
import { readProbePreferences } from '@/common/probePreferences';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { gatewaysApi, gatewaysKeys } from '../api/gateways.queries';
import { formatGatewayApiError } from './useGatewayMutations';

export function useDirectGatewayProbe(enabledNodes?: readonly NodeDTO[], nodesReady = true) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [probingIds, setProbingIds] = useState<ReadonlySet<number>>(() => new Set());
  const [probeErrorsById, setProbeErrorsById] = useState<Readonly<Record<number, string>>>({});

  const inFlightRef = useRef<Set<number>>(new Set());
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const runProbe = useCallback(
    async (gw: GatewayDTO) => {
      if (inFlightRef.current.has(gw.id)) return;
      inFlightRef.current.add(gw.id);

      setProbingIds((prev) => {
        const next = new Set(prev);
        next.add(gw.id);
        return next;
      });

      const prefs = readProbePreferences();
      const canUseNodeId =
        prefs.nodeId !== null &&
        (!nodesReady || !enabledNodes || enabledNodes.some((node) => node.id === prefs.nodeId));
      const body = {
        node_id: canUseNodeId ? (prefs.nodeId ?? undefined) : undefined,
        probe_url: prefs.probeUrl || undefined,
      };

      try {
        const res = await gatewaysApi.probe(gw.id, body);
        const probedAt = res.probed_at ?? new Date().toISOString();
        const errMsg = res.ok ? '' : res.error || t('gateways.probeErrorFallback');

        queryClient.setQueryData<GatewayListResponse>(gatewaysKeys.all(), (old) => {
          if (!old) return old;
          return {
            ...old,
            items: old.items.map((item) =>
              item.id === gw.id
                ? {
                    ...item,
                    last_probe_at: probedAt,
                    last_probe_ok: res.ok,
                    last_probe_rtt_ms: res.rtt_ms,
                    last_probe_egress_ip: res.egress_ip ?? '',
                    last_probe_error: errMsg,
                  }
                : item,
            ),
          };
        });
        void queryClient.invalidateQueries({ queryKey: gatewaysKeys.all() });

        if (!mountedRef.current) return;
        setProbeErrorsById((prev) => {
          if (res.ok) {
            if (!(gw.id in prev)) return prev;
            const copy = { ...prev };
            delete copy[gw.id];
            return copy;
          }
          return { ...prev, [gw.id]: errMsg };
        });

        if (res.ok) {
          toast({
            severity: 'success',
            title: t('gateways.probeSucceededToast', { name: gw.name }),
            description: t('gateways.probeSucceededMeta', {
              rtt: res.rtt_ms,
              ip: res.egress_ip || '—',
            }),
          });
        } else {
          toast({
            severity: 'warning',
            title: t('gateways.probeFailedToast', { name: gw.name }),
            description: t('gateways.probeFailedMeta', {
              rtt: res.rtt_ms,
              error: errMsg,
            }),
          });
        }
      } catch (err) {
        const message = formatGatewayApiError(err, t('gateways.probeErrorFallback'));
        if (mountedRef.current) {
          setProbeErrorsById((prev) => ({ ...prev, [gw.id]: message }));
          toast({
            severity: 'error',
            title: t('gateways.probeFailedToast', { name: gw.name }),
            description: message,
          });
        }
      } finally {
        inFlightRef.current.delete(gw.id);
        if (mountedRef.current) {
          setProbingIds((prev) => {
            if (!prev.has(gw.id)) return prev;
            const next = new Set(prev);
            next.delete(gw.id);
            return next;
          });
        }
      }
    },
    [enabledNodes, nodesReady, queryClient, t, toast],
  );

  return {
    probingIds,
    probeErrorsById,
    runProbe,
  };
}
