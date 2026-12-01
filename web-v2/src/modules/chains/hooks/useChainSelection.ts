import { useCallback, useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';
import type { ChainDTO } from '@/api/types';

export interface UseChainSelectionResult {
  selectedChain: ChainDTO | null;
  rawSelectedParam: string | null;
  parsedParamId: number | null;
  unknownChainRequested: boolean;
  selectChain: (chainId: number) => void;
  handleChainDeleted: (deletedId: number) => void;
}

export function useChainSelection(
  chains: readonly ChainDTO[],
  isPending: boolean,
  isError: boolean,
): UseChainSelectionResult {
  const [searchParams, setSearchParams] = useSearchParams();

  const rawSelectedParam = searchParams.get('chain');
  const parsedParamId =
    rawSelectedParam !== null && /^\d+$/.test(rawSelectedParam)
      ? Number.parseInt(rawSelectedParam, 10)
      : null;

  const selectedChain = useMemo(() => {
    if (chains.length === 0) return null;
    if (parsedParamId !== null) {
      return chains.find((c) => c.id === parsedParamId) ?? null;
    }
    return chains[0] ?? null;
  }, [chains, parsedParamId]);

  const unknownChainRequested =
    !isPending && !isError && rawSelectedParam !== null && rawSelectedParam !== '' && selectedChain === null;

  const selectChain = useCallback(
    (chainId: number) => {
      const next = new URLSearchParams(searchParams);
      next.set('chain', String(chainId));
      setSearchParams(next, { replace: false });
    },
    [searchParams, setSearchParams],
  );

  const handleChainDeleted = useCallback(
    (deletedId: number) => {
      if (parsedParamId !== deletedId) return;
      const remaining = chains.filter((c) => c.id !== deletedId);
      const next = new URLSearchParams(searchParams);
      if (remaining[0]) {
        next.set('chain', String(remaining[0].id));
      } else {
        next.delete('chain');
      }
      setSearchParams(next, { replace: true });
    },
    [chains, parsedParamId, searchParams, setSearchParams],
  );

  return {
    selectedChain,
    rawSelectedParam,
    parsedParamId,
    unknownChainRequested,
    selectChain,
    handleChainDeleted,
  };
}
