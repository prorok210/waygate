import { useQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useI18n } from '@/i18n';
import { nodesQueries } from '../api/nodes.queries';

function isValidHostInfo(raw: unknown): raw is Schemas['NodeHostInfoDTO'] {
  if (!raw || typeof raw !== 'object') return false;
  const candidate = raw as Partial<Schemas['NodeHostInfoDTO']>;
  return Boolean(
    candidate.cpu &&
    typeof candidate.cpu === 'object' &&
    candidate.memory &&
    typeof candidate.memory === 'object' &&
    candidate.connections &&
    typeof candidate.connections === 'object' &&
    Array.isArray(candidate.disks) &&
    Array.isArray(candidate.interfaces),
  );
}

export function useNodeHostDiagnostics(nodeId: number, enabled = true) {
  const { t } = useI18n();
  const hostQuery = useQuery({
    ...nodesQueries.hostinfo(nodeId),
    enabled: enabled && nodeId > 0,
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
    info: isValidHostInfo(hostQuery.data) ? hostQuery.data : undefined,
    isLoading: hostQuery.isLoading,
    isFetching: hostQuery.isFetching,
    errorInfo,
    refetch: () => void hostQuery.refetch(),
  };
}
