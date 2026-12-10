import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type {
  CreateNodeJoinTokenRequest,
  CreateNodeJoinTokenResponse,
  NodeConnectionMode,
} from '@/api/types';
import { ApiError } from '@/api/client';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesMutations } from '../api/nodes.mutations';
import { nodesKeys, nodesQueries } from '../api/nodes.queries';

export function formatCountdown(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '0s';
  const hrs = Math.floor(seconds / 3600);
  const mins = Math.floor((seconds % 3600) / 60);
  const secs = Math.floor(seconds % 60);
  if (hrs > 0) return `${hrs}h ${mins}m ${secs}s`;
  if (mins > 0) return `${mins}m ${secs}s`;
  return `${secs}s`;
}

export function useReverseJoinToken() {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [selectedMode, setSelectedMode] = useState<NodeConnectionMode | null>(null);
  const [ttlMinutes, setTtlMinutes] = useState('15');
  const [generated, setGenerated] = useState<CreateNodeJoinTokenResponse | null>(null);
  const [appliedPresetTags, setAppliedPresetTags] = useState<string[]>([]);
  const [nowMs, setNowMs] = useState<number>(() => Date.now());
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const tokensQuery = useQuery({
    ...nodesQueries.joinTokens(),
    staleTime: 60_000,
    retry: false,
  });

  const tunnelEnabled = tokensQuery.data?.tunnel_enabled ?? false;

  // Default to reverse-tunnel one-command onboarding whenever waygated has agent_tunnel_listen
  // enabled (or while still loading so the dialog never flashes Direct -> One-Command);
  // fall back cleanly to direct mode when the tunnel listener is disabled or unavailable.
  const connectionMode: NodeConnectionMode =
    selectedMode ??
    (tokensQuery.isSuccess
      ? tunnelEnabled
        ? 'reverse'
        : 'direct'
      : tokensQuery.isError
        ? 'direct'
        : 'reverse');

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

  const handleGenerate = (
    request: Omit<CreateNodeJoinTokenRequest, 'ttl_minutes'>,
    presetTags: readonly string[] = [],
    onSuccess?: () => void,
  ) => {
    setError(null);
    const parsedTtl = Number.parseInt(ttlMinutes, 10);
    const ttl = Number.isFinite(parsedTtl) && parsedTtl >= 1 && parsedTtl <= 1440 ? parsedTtl : 15;
    const trimmedName = (request.node_name ?? '').trim();
    const snapshotTags = [...presetTags];

    createMutation.mutate(
      {
        ...request,
        node_name: trimmedName || undefined,
        ttl_minutes: ttl,
      },
      {
        onSuccess: (res) => {
          setNowMs(Date.now());
          setGenerated(res);
          setAppliedPresetTags(snapshotTags);
          setCopied(false);
          void queryClient.invalidateQueries({ queryKey: nodesKeys.joinTokens() });
          onSuccess?.();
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
        setGenerated(null);
        setAppliedPresetTags([]);
        setCopied(false);
        toast({
          severity: 'success',
          title: t('nodes.addDrawer.reverseRevokedToast'),
        });
        void queryClient.invalidateQueries({ queryKey: nodesKeys.joinTokens() });
      },
      onError: (err) => {
        setError(err instanceof Error ? err.message : t('nodes.addDrawer.reverseRevokeErrorFallback'));
      },
    });
  };

  const handleCopyCommand = () => {
    if (!generated?.join_command) return;
    if (typeof navigator === 'undefined' || typeof navigator.clipboard?.writeText !== 'function') {
      setCopied(false);
      setError(t('nodes.addDrawer.reverseCopyError'));
      return;
    }
    void navigator.clipboard.writeText(generated.join_command).then(
      () => {
        setError(null);
        setCopied(true);
      },
      () => {
        setCopied(false);
        setError(t('nodes.addDrawer.reverseCopyError'));
      },
    );
  };

  const clearGenerated = () => {
    setGenerated(null);
    setAppliedPresetTags([]);
    setCopied(false);
    setError(null);
  };

  const reset = () => {
    setSelectedMode(null);
    setTtlMinutes('15');
    setGenerated(null);
    setAppliedPresetTags([]);
    setCopied(false);
    setError(null);
  };

  return {
    connectionMode,
    setConnectionMode: setSelectedMode,
    tunnelEnabled,
    loadingStatus: tokensQuery.isLoading,
    serverUrl: tokensQuery.data?.server_url ?? '',
    ttlMinutes,
    setTtlMinutes,
    generated,
    appliedPresetTags,
    remainingSec,
    isExpired: Boolean(generated) && remainingSec <= 0,
    copied,
    error,
    isGenerating: createMutation.isPending,
    isRevoking: revokeMutation.isPending,
    handleGenerate,
    handleRevoke,
    handleCopyCommand,
    clearGenerated,
    reset,
  };
}
