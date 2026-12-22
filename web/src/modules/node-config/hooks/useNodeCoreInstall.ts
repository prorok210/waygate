import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { nodesApi, nodesKeys, nodesQueries } from '@/modules/nodes';
import { isCoreInstallActive, isCoreInstallTerminal } from '@/modules/nodes';

const CORE_INSTALL_POLL_INTERVAL_MS = 1500;

function buildTerminalKey(status: Schemas['CoreInstallStatusDTO']): string {
  return `${status.job_id ?? ''}:${status.state}:${status.finished_at ?? ''}:${status.version ?? ''}`;
}

export function useNodeCoreInstall(nodeId: number | null, enabled = true) {
  const queryClient = useQueryClient();
  const [dismissedKey, setDismissedKey] = useState<string | null>(null);
  const awaitingTerminalRef = useRef(false);
  const lastInvalidatedKeyRef = useRef<string | null>(null);
  const trackedNodeIdRef = useRef<number | null>(nodeId);

  const queryEnabled = enabled && nodeId !== null;

  const statusQuery = useQuery({
    ...nodesQueries.coreInstallStatus(nodeId ?? 0),
    enabled: queryEnabled,
    retry: false,
    refetchInterval: (query) => {
      const state = query.state.data?.state;
      return isCoreInstallActive(state) ? CORE_INSTALL_POLL_INTERVAL_MS : false;
    },
  });

  useEffect(() => {
    if (trackedNodeIdRef.current !== nodeId) {
      trackedNodeIdRef.current = nodeId;
      awaitingTerminalRef.current = false;
      lastInvalidatedKeyRef.current = null;
      setDismissedKey(null);
    }
  }, [nodeId]);

  const rawStatus = statusQuery.isError ? null : (statusQuery.data ?? null);
  const currentState = rawStatus?.state;

  useEffect(() => {
    if (nodeId === null || !rawStatus) return;

    if (isCoreInstallActive(rawStatus.state)) {
      awaitingTerminalRef.current = true;
      return;
    }

    if (isCoreInstallTerminal(rawStatus.state) && awaitingTerminalRef.current) {
      const terminalKey = buildTerminalKey(rawStatus);
      awaitingTerminalRef.current = false;
      if (lastInvalidatedKeyRef.current !== terminalKey) {
        lastInvalidatedKeyRef.current = terminalKey;
        void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(nodeId) });
        void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      }
    }
  }, [nodeId, queryClient, rawStatus]);

  const installMutation = useMutation({
    mutationFn: (body: Schemas['InstallNodeCoreRequest']) => nodesApi.installCore(nodeId!, body),
    onSuccess: (res, variables) => {
      if (nodeId === null) return;
      setDismissedKey(null);
      awaitingTerminalRef.current = true;
      const seededStatus: Schemas['CoreInstallStatusDTO'] = {
        job_id: res.job_id,
        core_type: res.core_type,
        state: res.state,
        version: res.version,
        reinstall: variables.reinstall,
        progress_pct: res.state === 'succeeded' ? 100 : 5,
      };
      queryClient.setQueryData<Schemas['CoreInstallStatusDTO']>(
        nodesKeys.coreInstallStatus(nodeId),
        seededStatus,
      );
      void queryClient.invalidateQueries({ queryKey: nodesKeys.coreInstallStatus(nodeId) });
    },
    onError: (err) => {
      if (nodeId === null) return;
      if (err instanceof ApiError && err.status === 409 && err.code === 'install_in_progress') {
        setDismissedKey(null);
        awaitingTerminalRef.current = true;
        void queryClient.invalidateQueries({ queryKey: nodesKeys.coreInstallStatus(nodeId) });
      }
    },
  });

  const isActive = isCoreInstallActive(currentState);
  const isTerminal = isCoreInstallTerminal(currentState);
  const currentTerminalKey = rawStatus && isTerminal ? buildTerminalKey(rawStatus) : null;
  const visibleStatus =
    rawStatus && (isActive || (isTerminal && currentTerminalKey !== dismissedKey)) ? rawStatus : null;

  const dismissBanner = () => {
    if (currentTerminalKey) {
      setDismissedKey(currentTerminalKey);
    }
  };

  return {
    status: rawStatus,
    visibleStatus,
    isActive,
    isTerminal,
    statusQuery,
    installMutation,
    dismissBanner,
    startInstall: (body: Schemas['InstallNodeCoreRequest']) => installMutation.mutateAsync(body),
  };
}
