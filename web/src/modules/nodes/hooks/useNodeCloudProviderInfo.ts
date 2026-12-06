import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { CloudServerDTO, NodeDetailDTO, NodeProviderInfoDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesApi, nodesKeys, nodesQueries } from '../api/nodes.queries';

export interface UseNodeCloudProviderInfoResult {
  enabled: boolean;
  serverId: string;
  providerName: string;
  data: NodeProviderInfoDTO | undefined;
  isLoading: boolean;
  isFetching: boolean;
  error: string | null;
  isSyncingIp: boolean;
  refresh: () => void;
  syncIpFromProvider: (server: CloudServerDTO) => void;
}

export function useNodeCloudProviderInfo(detail: NodeDetailDTO): UseNodeCloudProviderInfoResult {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const { node, ip_provider } = detail;

  const serverId = (ip_provider?.meta?.server_id ?? '').trim();
  const enabled = Boolean(
    node.id > 0 && ip_provider?.capabilities.can_discover_servers && serverId.length > 0,
  );

  const infoQuery = useQuery({
    ...nodesQueries.providerInfo(node.id),
    enabled,
    retry: false,
  });

  const syncIpMutation = useMutation({
    mutationFn: (server: CloudServerDTO) => {
      const current = infoQuery.data;
      const patch: { public_ipv4?: string; public_ipv6?: string } = {};
      if (
        server.public_ipv4?.trim() &&
        (current?.ipv4_drift || server.public_ipv4.trim() !== node.public_ipv4)
      ) {
        patch.public_ipv4 = server.public_ipv4.trim();
      }
      if (
        server.public_ipv6?.trim() &&
        (current?.ipv6_drift || server.public_ipv6.trim() !== node.public_ipv6)
      ) {
        patch.public_ipv6 = server.public_ipv6.trim();
      } else if (current?.ipv6_drift && !server.public_ipv6?.trim()) {
        patch.public_ipv6 = '';
      }
      return nodesApi.patch(node.id, patch);
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.providerInfo(node.id) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.list() });
      toast({
        severity: 'success',
        title: t('nodes.cloudStatus.syncSuccessTitle'),
        description: t('nodes.cloudStatus.syncSuccessDesc', { name: node.name }),
      });
    },
    onError: (err) => {
      const msg =
        err instanceof ApiError
          ? `${err.code}: ${err.error}`
          : err instanceof Error
            ? err.message
            : String(err);
      toast({
        severity: 'error',
        title: t('nodes.cloudStatus.errorPrefix'),
        description: msg,
      });
    },
  });

  const data = infoQuery.data;
  const errObj = infoQuery.error;
  const errorText = data?.error
    ? data.error_code === 'server_not_found'
      ? t('nodes.cloudStatus.notFound', { id: serverId })
      : `${data.error_code ?? 'provider_error'}: ${data.error}`
    : errObj
      ? errObj instanceof ApiError
        ? errObj.status === 404
          ? t('nodes.cloudStatus.notFound', { id: serverId })
          : `${errObj.code}: ${errObj.error}`
        : errObj instanceof Error
          ? errObj.message
          : String(errObj)
      : null;

  return {
    enabled,
    serverId,
    providerName: ip_provider?.name ?? '',
    data,
    isLoading: enabled && infoQuery.isLoading,
    isFetching: enabled && infoQuery.isFetching,
    error: enabled ? errorText : null,
    isSyncingIp: syncIpMutation.isPending,
    refresh: () => {
      if (!enabled) return;
      void infoQuery.refetch();
    },
    syncIpFromProvider: (server) => syncIpMutation.mutate(server),
  };
}
