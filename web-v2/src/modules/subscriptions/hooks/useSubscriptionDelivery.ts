import { useEffect, useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type {
  ChainDTO,
  NodeDTO,
  PatchSubscriptionRequest,
  SubscriptionDTO,
  SubscriptionFormatsDTO,
  SubscriptionPreviewDTO,
} from '@/api/types';
import { sanitizeSvgToDataUri } from '@/common/sanitizeSvg';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { subscriptionsApi, subscriptionsKeys } from '../api/subscriptions.queries';
import { buildDerivedFormatUrl, detectBoundChainUsesXhttp } from '../model/formatters';

export type DeliveryFormatTab = keyof SubscriptionFormatsDTO;

async function writeClipboardText(text: string): Promise<boolean> {
  if (
    typeof navigator !== 'undefined' &&
    navigator.clipboard &&
    typeof navigator.clipboard.writeText === 'function'
  ) {
    await navigator.clipboard.writeText(text);
    return true;
  }
  return false;
}

export interface UseSubscriptionDeliveryOptions {
  open: boolean;
  subscriptionId: number | null;
  initialSubscription?: SubscriptionDTO | null;
  chains?: readonly ChainDTO[];
  nodes?: readonly NodeDTO[];
}

export function useSubscriptionDelivery({
  open,
  subscriptionId,
  initialSubscription,
  chains,
  nodes,
}: UseSubscriptionDeliveryOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [activeTab, setActiveTab] = useState<DeliveryFormatTab>('vless');
  const [rotateConfirmOpen, setRotateConfirmOpen] = useState(false);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) {
        clearTimeout(copyTimerRef.current);
      }
    };
  }, []);

  const enabled = open && subscriptionId !== null;

  const subQuery = useQuery({
    queryKey: subscriptionsKeys.detail(subscriptionId ?? 0),
    queryFn: () => subscriptionsApi.get(subscriptionId!),
    enabled,
    initialData:
      initialSubscription && initialSubscription.id === subscriptionId ? initialSubscription : undefined,
  });

  const linksQuery = useQuery<SubscriptionPreviewDTO>({
    queryKey: subscriptionsKeys.links(subscriptionId ?? 0),
    queryFn: () => subscriptionsApi.links(subscriptionId!),
    enabled,
  });

  const sub = subQuery.data ?? (initialSubscription?.id === subscriptionId ? initialSubscription : undefined);
  const preview = linksQuery.data;

  const safeQrUri = useMemo(() => sanitizeSvgToDataUri(preview?.qr_svg), [preview?.qr_svg]);

  const hasXhttpNode = useMemo(() => detectBoundChainUsesXhttp(sub, chains, nodes), [sub, chains, nodes]);

  const singboxApiUnprocessable = linksQuery.error instanceof ApiError && linksQuery.error.status === 422;

  const isInactive = Boolean(sub && (sub.status !== 'active' || sub.user_status !== 'active'));
  const subUrl = preview?.sub_url ?? sub?.sub_url ?? '';
  const xrayUrl = useMemo(() => buildDerivedFormatUrl(subUrl, 'xray'), [subUrl]);
  const xrayJsonUrl = useMemo(() => buildDerivedFormatUrl(subUrl, 'xray-json'), [subUrl]);

  const subErrorMessage = subQuery.isError
    ? subQuery.error instanceof ApiError
      ? subQuery.error.error
      : t('subscriptions.deliveryDrawer.loadError')
    : null;

  const linksErrorMessage =
    linksQuery.isError && !singboxApiUnprocessable
      ? linksQuery.error instanceof ApiError
        ? linksQuery.error.error
        : t('subscriptions.deliveryDrawer.formatLoadError')
      : null;

  const handleCopy = async (key: string, text: string, label: string) => {
    if (!text) return;
    try {
      await writeClipboardText(text);
      setCopiedKey(key);
      if (copyTimerRef.current !== null) {
        clearTimeout(copyTimerRef.current);
      }
      copyTimerRef.current = setTimeout(() => {
        setCopiedKey((curr) => (curr === key ? null : curr));
      }, 2000);
      toast({ severity: 'success', title: t('subscriptions.toasts.copiedTitle', { label }) });
    } catch {
      toast({
        severity: 'error',
        title: t('subscriptions.toasts.clipboardUnavailableTitle'),
        description: t('subscriptions.toasts.clipboardUnavailableDesc'),
      });
    }
  };

  const invalidateSubscriptionData = async (id: number, userId?: number) => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: subscriptionsKeys.detail(id) }),
      queryClient.invalidateQueries({ queryKey: subscriptionsKeys.links(id) }),
      queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
      queryClient.invalidateQueries({ queryKey: ['users'] }),
      ...(userId ? [queryClient.invalidateQueries({ queryKey: ['users', userId] })] : []),
    ]);
  };

  const rotateMutation = useMutation({
    mutationFn: (id: number) => subscriptionsApi.rotateToken(id),
    onSuccess: async (updated) => {
      setRotateConfirmOpen(false);
      queryClient.setQueryData(subscriptionsKeys.detail(updated.id), updated);
      await invalidateSubscriptionData(updated.id, updated.user_id);
      toast({
        severity: 'success',
        title: t('subscriptions.toasts.rotatedTitle'),
        description: t('subscriptions.toasts.rotatedDesc', { name: updated.name }),
      });
    },
    onError: (err) => {
      const message = err instanceof ApiError ? err.error : t('subscriptions.toasts.rotateFailedDesc');
      toast({ severity: 'error', title: t('subscriptions.toasts.rotateFailedTitle'), description: message });
    },
  });

  const quickReactivateMutation = useMutation({
    mutationFn: (payload: { id: number; patch: PatchSubscriptionRequest }) =>
      subscriptionsApi.patch(payload.id, payload.patch),
    onSuccess: async (updated) => {
      queryClient.setQueryData(subscriptionsKeys.detail(updated.id), updated);
      await invalidateSubscriptionData(updated.id, updated.user_id);
      toast({
        severity: 'success',
        title: t('subscriptions.toasts.updatedTitle'),
        description: t('subscriptions.toasts.statusUpdatedDesc', {
          name: updated.name,
          status: updated.status,
        }),
      });
    },
    onError: (err) => {
      const message = err instanceof ApiError ? err.error : t('subscriptions.toasts.updateFailedDesc');
      toast({ severity: 'error', title: t('subscriptions.toasts.updateFailedTitle'), description: message });
    },
  });

  const quickAction = (() => {
    if (!sub || sub.user_status !== 'active') return undefined;
    if (sub.status === 'disabled') {
      return {
        label: t('common.enable'),
        loading: quickReactivateMutation.isPending,
        onClick: () => quickReactivateMutation.mutate({ id: sub.id, patch: { status: 'active' } }),
      };
    }
    if (sub.status === 'limited') {
      return {
        label: t('subscriptions.resetTraffic'),
        loading: quickReactivateMutation.isPending,
        onClick: () => quickReactivateMutation.mutate({ id: sub.id, patch: { reset_traffic: true } }),
      };
    }
    if (sub.status === 'expired') {
      return {
        label: t('subscriptions.form.clearExpiry'),
        loading: quickReactivateMutation.isPending,
        onClick: () => quickReactivateMutation.mutate({ id: sub.id, patch: { expire_at: null } }),
      };
    }
    return undefined;
  })();

  return {
    sub,
    preview,
    safeQrUri,
    hasXhttpNode,
    singboxApiUnprocessable,
    isInactive,
    subUrl,
    xrayUrl,
    xrayJsonUrl,
    activeTab,
    setActiveTab,
    rotateConfirmOpen,
    setRotateConfirmOpen,
    copiedKey,
    handleCopy,
    subLoading: subQuery.isLoading && !sub,
    subErrorMessage,
    retrySub: () => void subQuery.refetch(),
    linksLoading: linksQuery.isLoading,
    linksErrorMessage,
    retryLinks: () => void linksQuery.refetch(),
    quickAction,
    rotating: rotateMutation.isPending,
    confirmRotate: async () => {
      if (sub) {
        await rotateMutation.mutateAsync(sub.id);
      }
    },
  };
}
