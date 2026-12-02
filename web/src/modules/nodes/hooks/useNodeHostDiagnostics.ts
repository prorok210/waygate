import { useQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useI18n } from '@/i18n';
import { nodesQueries } from '../api/nodes.queries';

export function useNodeHostDiagnostics(nodeId: number) {
  const { t } = useI18n();
  const hostQuery = useQuery({
    ...nodesQueries.hostinfo(nodeId),
    retry: false,
  });

  let errorInfo: { code: string; message: string } | null = null;
  if (hostQuery.isError) {
    const err = hostQuery.error;
    const code = err instanceof ApiError ? err.code : 'hostinfo_unavailable';
    const message =
      err instanceof ApiError
        ? t('nodes.host.probeFailed', { status: err.status, error: err.error })
        : err instanceof Error
          ? err.message
          : t('nodes.host.unavailableFallback');
    errorInfo = { code, message };
  }

  return {
    info: hostQuery.data,
    isLoading: hostQuery.isLoading,
    isFetching: hostQuery.isFetching,
    errorInfo,
    refetch: () => void hostQuery.refetch(),
  };
}
