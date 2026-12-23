import { useEffect, useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { sanitizeSvgToDataUri } from '@/common/sanitizeSvg';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { subscriptionsApi, subscriptionsKeys } from '../api/subscriptions.queries';
import { buildDerivedFormatUrl, detectBoundChainUsesXhttp } from '../model/formatters';

export type DeliveryFormatTab = keyof Schemas['SubscriptionFormatsDTO'];

export const PRIMARY_DELIVERY_SOURCE_ID = 'primary';
const DEFAULT_SUB_ORIGIN_STORAGE_KEY = 'waygate.sub_delivery.default_origin';

export interface DeliverySourceOption {
  id: string;
  isPrimary: boolean;
  index: number;
  host: string;
  subUrl: string;
  formats?: Schemas['SubscriptionFormatsDTO'];
  qrSvg?: string;
}

function readSavedDefaultOrigin(): string {
  try {
    const val =
      typeof window !== 'undefined' ? window.localStorage.getItem(DEFAULT_SUB_ORIGIN_STORAGE_KEY) : null;
    return val && val.trim().length > 0 ? val : PRIMARY_DELIVERY_SOURCE_ID;
  } catch {
    return PRIMARY_DELIVERY_SOURCE_ID;
  }
}

function writeSavedDefaultOrigin(originId: string): void {
  try {
    if (typeof window !== 'undefined') {
      window.localStorage.setItem(DEFAULT_SUB_ORIGIN_STORAGE_KEY, originId);
    }
  } catch {
    // Ignore storage quota/privacy mode errors cleanly.
  }
}

function extractSourceHost(rawUrl: string): string {
  try {
    return new URL(rawUrl).host;
  } catch {
    return '';
  }
}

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
  initialSubscription?: Schemas['SubscriptionDTO'] | null;
  chains?: readonly Schemas['ChainDTO'][];
  nodes?: readonly Schemas['NodeDTO'][];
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
  const { canMutate, isViewer } = useOptionalAuth();

  const [activeTab, setActiveTab] = useState<DeliveryFormatTab>('vless');
  const [rotateConfirmOpen, setRotateConfirmOpen] = useState(false);
  const [rotateCredentials, setRotateCredentials] = useState(true);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [defaultSourceId, setDefaultSourceId] = useState<string>(() => readSavedDefaultOrigin());
  const [sourceSelection, setSourceSelection] = useState<{ scopeKey: string; sourceId: string } | null>(null);
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const selectionScopeKey = `${open ? 'open' : 'closed'}:${subscriptionId ?? 'none'}`;
  const selectedSourceOverride =
    sourceSelection && sourceSelection.scopeKey === selectionScopeKey ? sourceSelection.sourceId : null;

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

  const linksQuery = useQuery<Schemas['SubscriptionPreviewDTO']>({
    queryKey: subscriptionsKeys.links(subscriptionId ?? 0),
    queryFn: () => subscriptionsApi.links(subscriptionId!),
    enabled: enabled && canMutate,
  });

  const sub = subQuery.data ?? (initialSubscription?.id === subscriptionId ? initialSubscription : undefined);
  const preview = linksQuery.data;

  const primarySubUrl = preview?.sub_url ?? sub?.sub_url ?? '';

  const deliverySources = useMemo<DeliverySourceOption[]>(() => {
    const primary: DeliverySourceOption = {
      id: PRIMARY_DELIVERY_SOURCE_ID,
      isPrimary: true,
      index: 0,
      host: extractSourceHost(primarySubUrl),
      subUrl: primarySubUrl,
      formats: preview?.formats,
      qrSvg: preview?.qr_svg,
    };
    const mirrors = (preview?.mirrors ?? []).map((mirror, idx) => ({
      id: mirror.base_url,
      isPrimary: false,
      index: idx + 1,
      host: extractSourceHost(mirror.base_url || mirror.sub_url),
      subUrl: mirror.sub_url,
      formats: mirror.formats,
      qrSvg: mirror.qr_svg,
    }));
    return [primary, ...mirrors];
  }, [primarySubUrl, preview?.formats, preview?.mirrors, preview?.qr_svg]);

  const effectiveDefaultSourceId = useMemo(() => {
    if (deliverySources.some((src) => src.id === defaultSourceId)) {
      return defaultSourceId;
    }
    return PRIMARY_DELIVERY_SOURCE_ID;
  }, [defaultSourceId, deliverySources]);

  const activeSource = useMemo(() => {
    if (selectedSourceOverride !== null) {
      const explicit = deliverySources.find((src) => src.id === selectedSourceOverride);
      if (explicit) return explicit;
    }
    return deliverySources.find((src) => src.id === effectiveDefaultSourceId) ?? deliverySources[0];
  }, [deliverySources, effectiveDefaultSourceId, selectedSourceOverride]);

  const safeQrUri = useMemo(() => sanitizeSvgToDataUri(activeSource?.qrSvg), [activeSource?.qrSvg]);

  const hasXhttpNode = useMemo(() => detectBoundChainUsesXhttp(sub, chains, nodes), [sub, chains, nodes]);

  const singboxApiUnprocessable = linksQuery.error instanceof ApiError && linksQuery.error.status === 422;

  const isInactive = Boolean(sub && (sub.status !== 'active' || sub.user_status !== 'active'));
  const subUrl = activeSource?.subUrl ?? primarySubUrl;
  const activeFormats = activeSource?.formats ?? preview?.formats;
  const xrayUrl = useMemo(() => buildDerivedFormatUrl(subUrl, 'xray'), [subUrl]);
  const xrayJsonUrl = useMemo(() => buildDerivedFormatUrl(subUrl, 'xray-json'), [subUrl]);

  const selectSource = (sourceId: string) => {
    setSourceSelection({ scopeKey: selectionScopeKey, sourceId });
  };

  const setAsDefaultSource = (sourceId: string) => {
    writeSavedDefaultOrigin(sourceId);
    setDefaultSourceId(sourceId);
    setSourceSelection({ scopeKey: selectionScopeKey, sourceId });
    toast({
      severity: 'success',
      title: t('subscriptions.deliveryDrawer.mirrorDefaultSaved'),
    });
  };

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
    mutationFn: ({ id, rotate_credentials }: { id: number; rotate_credentials: boolean }) =>
      subscriptionsApi.rotateToken(id, { rotate_credentials }),
    onSuccess: async (updated, variables) => {
      setRotateConfirmOpen(false);
      queryClient.setQueryData(subscriptionsKeys.detail(updated.id), updated);
      await invalidateSubscriptionData(updated.id, updated.user_id);
      toast({
        severity: 'success',
        title: t('subscriptions.toasts.rotatedTitle'),
        description: variables.rotate_credentials
          ? t('subscriptions.toasts.rotatedWithCredsDesc', { name: updated.name })
          : t('subscriptions.toasts.rotatedDesc', { name: updated.name }),
      });
    },
    onError: (err) => {
      const message = err instanceof ApiError ? err.error : t('subscriptions.toasts.rotateFailedDesc');
      toast({ severity: 'error', title: t('subscriptions.toasts.rotateFailedTitle'), description: message });
    },
  });

  const quickReactivateMutation = useMutation({
    mutationFn: (payload: { id: number; patch: Schemas['PatchSubscriptionRequest'] }) =>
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
    if (!canMutate || !sub || sub.user_status !== 'active') return undefined;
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
    deliverySources,
    activeSourceId: activeSource?.id ?? PRIMARY_DELIVERY_SOURCE_ID,
    defaultSourceId: effectiveDefaultSourceId,
    selectSource,
    setAsDefaultSource,
    activeFormats,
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
    openRotateConfirm: () => {
      setRotateCredentials(true);
      setRotateConfirmOpen(true);
    },
    rotateCredentials,
    setRotateCredentials,
    copiedKey,
    handleCopy,
    canViewLinks: canMutate,
    isViewer,
    subLoading: subQuery.isLoading && !sub,
    subErrorMessage,
    retrySub: () => void subQuery.refetch(),
    linksLoading: canMutate && linksQuery.isLoading,
    linksErrorMessage: canMutate ? linksErrorMessage : null,
    retryLinks: () => void linksQuery.refetch(),
    quickAction,
    rotating: rotateMutation.isPending,
    confirmRotate: async () => {
      if (sub) {
        await rotateMutation.mutateAsync({ id: sub.id, rotate_credentials: rotateCredentials });
      }
    },
  };
}
