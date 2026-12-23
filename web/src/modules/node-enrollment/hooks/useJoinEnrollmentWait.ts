import { useContext, useEffect, useState } from 'react';
import { SSEControlsContext } from '@/modules/live';

export interface EnrolledNodeMatch {
  nodeId: number;
  name: string;
}

export function useJoinEnrollmentWait(
  open: boolean,
  tokenId: number | null,
  expectedName: string,
): EnrolledNodeMatch | null {
  const sseControls = useContext(SSEControlsContext);
  const [matchState, setMatchState] = useState<{
    tokenId: number | null;
    match: EnrolledNodeMatch | null;
  }>({ tokenId: null, match: null });

  const normalizedExpected = expectedName.trim().toLowerCase();

  useEffect(() => {
    if (!open || tokenId === null || !sseControls) return;
    return sseControls.subscribe('node_status', (ev) => {
      if (ev.action === 'deleted') return;
      if (ev.action !== 'created' && !ev.last_seen_at) return;
      const evName = (ev.name ?? '').trim().toLowerCase();
      const matchesName = Boolean(normalizedExpected && evName === normalizedExpected);
      const isCreated = ev.action === 'created';
      if (!matchesName && (!isCreated || normalizedExpected)) return;
      setMatchState({
        tokenId,
        match: { nodeId: ev.node_id, name: ev.name || expectedName || `#${ev.node_id}` },
      });
    });
  }, [open, tokenId, normalizedExpected, expectedName, sseControls]);

  if (!open || tokenId === null || matchState.tokenId !== tokenId) {
    return null;
  }
  return matchState.match;
}
