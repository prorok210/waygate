import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { CreateNodeJoinTokenResponse, NodeConnectionMode } from '@/api/types';
import { ApiError } from '@/api/client';
import { useI18n } from '@/i18n';
import { nodesMutations } from '../api/nodes.mutations';
import { nodesKeys, nodesQueries } from '../api/nodes.queries';
import { buildCloudInitSnippet, type JoinOutputFormat } from '../model/cloudInitSnippet';

export interface UseReverseJoinTokenOptions {
  open: boolean;
}

export function formatCountdown(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '0s';
  const hrs = Math.floor(seconds / 3600);
  const mins = Math.floor((seconds % 3600) / 60);
  const secs = Math.floor(seconds % 60);
  if (hrs > 0) return `${hrs}h ${mins}m ${secs}s`;
  if (mins > 0) return `${mins}m ${secs}s`;
  return `${secs}s`;
}

export function useReverseJoinToken({ open }: UseReverseJoinTokenOptions) {
  const queryClient = useQueryClient();
  const { t } = useI18n();

  const [selectedMode, setSelectedMode] = useState<NodeConnectionMode | null>(null);
  const [outputFormat, setOutputFormatState] = useState<JoinOutputFormat>('cli');
  const [nodeName, setNodeName] = useState('');
  const [ttlMinutes, setTtlMinutes] = useState('15');
  const [generated, setGenerated] = useState<CreateNodeJoinTokenResponse | null>(null);
  const [nowMs, setNowMs] = useState<number>(() => Date.now());
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const copyRequestIdRef = useRef(0);

  const tokensQuery = useQuery({
    ...nodesQueries.joinTokens(),
    enabled: open,
    retry: false,
  });

  const tunnelEnabled = tokensQuery.data?.tunnel_enabled ?? false;

  // Default to reverse-tunnel one-command onboarding whenever waygated has agent_tunnel_listen
  // enabled; fall back smoothly to direct mode when the tunnel listener is disabled (or mocked off).
  const connectionMode: NodeConnectionMode =
    selectedMode ?? (tokensQuery.isSuccess ? (tunnelEnabled ? 'reverse' : 'direct') : 'direct');

  const createMutation = useMutation(nodesMutations.createJoinToken());
  const revokeMutation = useMutation(nodesMutations.revokeJoinToken());

  useEffect(() => {
    if (!generated) return;
    const id = window.setInterval(() => {
      setNowMs(Date.now());
    }, 1000);
    return () => window.clearInterval(id);
  }, [generated]);

  const remainingSec = (() => {
    if (!generated) return 0;
    const expiresMs = Date.parse(generated.expires_at);
    if (Number.isNaN(expiresMs)) return 0;
    return Math.max(0, Math.ceil((expiresMs - nowMs) / 1000));
  })();

  useEffect(() => {
    if (!copied) return;
    const id = window.setTimeout(() => setCopied(false), 2000);
    return () => window.clearTimeout(id);
  }, [copied]);

  const handleGenerate = () => {
    setError(null);
    const parsedTtl = Number.parseInt(ttlMinutes, 10);
    const ttl = Number.isFinite(parsedTtl) && parsedTtl >= 1 && parsedTtl <= 1440 ? parsedTtl : 15;
    const trimmedName = nodeName.trim();

    createMutation.mutate(
      {
        node_name: trimmedName || undefined,
        ttl_minutes: ttl,
      },
      {
        onSuccess: (res) => {
          copyRequestIdRef.current += 1;
          setNowMs(Date.now());
          setGenerated(res);
          setCopied(false);
          void queryClient.invalidateQueries({ queryKey: nodesKeys.joinTokens() });
        },
        onError: (err) => {
          if (err instanceof ApiError) {
            setError(err.message);
          } else if (err instanceof Error) {
            setError(err.message);
          } else {
            setError(t('nodes.addDrawer.reverseErrorFallback'));
          }
        },
      },
    );
  };

  const handleRevoke = () => {
    if (!generated) return;
    setError(null);
    revokeMutation.mutate(generated.id, {
      onSuccess: () => {
        copyRequestIdRef.current += 1;
        setGenerated(null);
        setCopied(false);
        void queryClient.invalidateQueries({ queryKey: nodesKeys.joinTokens() });
      },
      onError: (err) => {
        setError(err instanceof Error ? err.message : t('nodes.addDrawer.reverseRevokeErrorFallback'));
      },
    });
  };

  const setOutputFormat = (next: JoinOutputFormat) => {
    copyRequestIdRef.current += 1;
    setOutputFormatState(next);
    setCopied(false);
    setError(null);
  };

  const handleCopyCommand = () => {
    if (!generated) return;
    const textToCopy =
      outputFormat === 'cloud-init'
        ? buildCloudInitSnippet({
            serverUrl: generated.server_url,
            token: generated.token,
            caSha256: generated.ca_sha256,
            nodeName: generated.node_name,
          })
        : generated.join_command;
    if (!textToCopy) return;
    const reqId = ++copyRequestIdRef.current;
    if (typeof navigator === 'undefined' || typeof navigator.clipboard?.writeText !== 'function') {
      setCopied(false);
      setError(t('nodes.addDrawer.reverseCopyError'));
      return;
    }
    void navigator.clipboard.writeText(textToCopy).then(
      () => {
        if (copyRequestIdRef.current !== reqId) return;
        setError(null);
        setCopied(true);
      },
      () => {
        if (copyRequestIdRef.current !== reqId) return;
        setCopied(false);
        setError(t('nodes.addDrawer.reverseCopyError'));
      },
    );
  };

  const reset = () => {
    copyRequestIdRef.current += 1;
    setSelectedMode(null);
    setOutputFormatState('cli');
    setNodeName('');
    setTtlMinutes('15');
    setGenerated(null);
    setCopied(false);
    setError(null);
  };

  return {
    connectionMode,
    setConnectionMode: setSelectedMode,
    outputFormat,
    setOutputFormat,
    tunnelEnabled,
    loadingStatus: tokensQuery.isLoading,
    serverUrl: tokensQuery.data?.server_url ?? '',
    nodeName,
    setNodeName,
    ttlMinutes,
    setTtlMinutes,
    generated,
    remainingSec,
    isExpired: Boolean(generated) && remainingSec <= 0,
    copied,
    error,
    isGenerating: createMutation.isPending,
    isRevoking: revokeMutation.isPending,
    handleGenerate,
    handleRevoke,
    handleCopyCommand,
    reset,
  };
}
