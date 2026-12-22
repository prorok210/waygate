import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { gatewaysApi, gatewaysKeys } from '../api/gateways.queries';
import { useI18n } from '@/i18n';
import { clusterKeys } from '@/modules/cluster';

export function formatGatewayApiError(err: unknown, fallback: string): string {
  if (err instanceof ApiError) {
    return `${err.code} (${err.status}): ${err.error}`;
  }
  return err instanceof Error ? err.message : fallback;
}

export function isGatewayConflictError(err: unknown): err is ApiError {
  return err instanceof ApiError && err.status === 409;
}

export function useSaveGatewayMutation(options: {
  onSuccess: (gateway: Schemas['GatewayDTO']) => void;
  onError: (message: string) => void;
}) {
  const queryClient = useQueryClient();
  const { t } = useI18n();

  return useMutation({
    mutationFn: (vars: {
      id?: number;
      create?: Schemas['CreateGatewayRequest'];
      patch?: Schemas['PatchGatewayRequest'];
    }) => {
      if (vars.id !== undefined && vars.patch) {
        return gatewaysApi.patch(vars.id, vars.patch);
      }
      return gatewaysApi.create(vars.create!);
    },
    onSuccess: (gw) => {
      void queryClient.invalidateQueries({ queryKey: gatewaysKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      options.onSuccess(gw);
    },
    onError: (err) => {
      options.onError(formatGatewayApiError(err, t('gateways.saveErrorFallback')));
    },
  });
}

export function useDeleteGatewayMutation(options: {
  onSuccess: (gw: Schemas['GatewayDTO']) => void;
  onConflict: (gw: Schemas['GatewayDTO'], errorMessage: string) => void;
  onError: (message: string) => void;
}) {
  const queryClient = useQueryClient();
  const { t } = useI18n();

  return useMutation({
    mutationFn: (gw: Schemas['GatewayDTO']) => gatewaysApi.remove(gw.id),
    onSuccess: (_, gw) => {
      void queryClient.invalidateQueries({ queryKey: gatewaysKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      options.onSuccess(gw);
    },
    onError: (err, gw) => {
      if (isGatewayConflictError(err)) {
        options.onConflict(gw, err.error);
        return;
      }
      options.onError(err instanceof Error ? err.message : t('gateways.deleteErrorFallback'));
    },
  });
}

export function useProbeGatewayMutation(options: {
  onSuccess: (res: Schemas['ProbeResultDTO']) => void;
  onError: (message: string) => void;
}) {
  const queryClient = useQueryClient();
  const { t } = useI18n();

  return useMutation({
    mutationFn: ({ id, body }: { id: number; body?: Schemas['ProbeGatewayRequest'] }) =>
      gatewaysApi.probe(id, body),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: gatewaysKeys.all() });
      options.onSuccess(res);
    },
    onError: (err) => {
      options.onError(formatGatewayApiError(err, t('gateways.probeErrorFallback')));
    },
  });
}

export function useProbeRawGatewayMutation(options: {
  onSuccess: (res: Schemas['ProbeResultDTO']) => void;
  onError: (message: string) => void;
}) {
  const { t } = useI18n();

  return useMutation({
    mutationFn: (body: Schemas['ProbeRawGatewayRequest']) => gatewaysApi.probeRaw(body),
    onSuccess: (res) => {
      options.onSuccess(res);
    },
    onError: (err) => {
      options.onError(formatGatewayApiError(err, t('gateways.probeErrorFallback')));
    },
  });
}
