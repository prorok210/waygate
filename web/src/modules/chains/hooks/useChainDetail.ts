import { useQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { chainsQueries } from '../api/chains.queries';

export function useChainDetail(rawId: string | undefined, enabled: boolean) {
  const trimmedId = (rawId ?? '').trim();
  const parsedId = enabled && /^\d+$/.test(trimmedId) ? Number.parseInt(trimmedId, 10) : Number.NaN;
  const validChainId = Number.isSafeInteger(parsedId) && parsedId > 0 ? parsedId : null;

  const detailQuery = useQuery({
    ...chainsQueries.detail(validChainId ?? 0),
    enabled: enabled && validChainId !== null,
    retry: false,
  });

  const isNotFoundError =
    detailQuery.isError && detailQuery.error instanceof ApiError && detailQuery.error.status === 404;

  return {
    validChainId,
    detailQuery,
    isNotFoundError,
  };
}
