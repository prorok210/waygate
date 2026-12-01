import { useEffect, useMemo, useRef, useState } from 'react';
import type { KeyboardEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import { ApiError } from '../../api/client';
import { chainsApi, nodesApi, queryKeys, subscriptionsApi } from '../../api/queries';
import type {
  ChainDTO,
  NodeDTO,
  SubscriptionDTO,
  SubscriptionFormatsDTO,
  SubscriptionPreviewDTO,
} from '../../api/types';
import { ArrowUpRight, Copy, Refresh } from '../../components/icons';
import {
  BentoDrillButton,
  Button,
  ConfirmDialog,
  InlineAlertBanner,
  SegmentedQuotaBar,
  Skeleton,
  SlideOverInspector,
  StatusBadge,
  useToast,
} from '../../components/ui';
import { cn } from '../../lib/cn';
import {
  buildDerivedFormatUrl,
  formatBytesGiBNumber,
  formatDateShortUTC,
  formatLimitDisplay,
  formatResetStrategy,
} from './formatters';
import { sanitizeQrSvgToDataUri } from './sanitizeQrSvg';

export type DeliveryFormatTab = keyof SubscriptionFormatsDTO;

const FORMAT_TABS: ReadonlyArray<{ id: DeliveryFormatTab; label: string }> = [
  { id: 'vless', label: 'VLESS' },
  { id: 'singbox', label: 'Sing-Box' },
  { id: 'clash', label: 'Clash' },
  { id: 'html', label: 'HTML' },
  { id: 'json', label: 'JSON' },
];

export interface SubscriptionDeliveryDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  subscriptionId: number | null;
  initialSubscription?: SubscriptionDTO | null;
  onEditSubscription?: (sub: SubscriptionDTO) => void;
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

function detectBoundChainUsesXhttp(
  sub: SubscriptionDTO | undefined,
  chains: readonly ChainDTO[] | undefined,
  nodes: readonly NodeDTO[] | undefined,
): boolean {
  if (!sub || !chains || !nodes || sub.chain_ids.length === 0) return false;
  const boundChainIds = new Set(sub.chain_ids);
  const nodeById = new Map<number, NodeDTO>();
  for (const node of nodes) {
    nodeById.set(node.id, node);
  }

  for (const chain of chains) {
    if (!boundChainIds.has(chain.id)) continue;
    for (const hop of chain.hops) {
      if (hop.kind === 'node' && hop.node_id !== null) {
        const node = nodeById.get(hop.node_id);
        if (node && node.client_transport === 'xhttp') {
          return true;
        }
      }
    }
  }
  return false;
}

export function SubscriptionDeliveryDrawer({
  open,
  onOpenChange,
  subscriptionId,
  initialSubscription,
  onEditSubscription,
}: SubscriptionDeliveryDrawerProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [activeTab, setActiveTab] = useState<DeliveryFormatTab>('vless');
  const [rotateConfirmOpen, setRotateConfirmOpen] = useState(false);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const tabRefs = useRef<Partial<Record<DeliveryFormatTab, HTMLButtonElement | null>>>({});

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) {
        clearTimeout(copyTimerRef.current);
      }
    };
  }, []);

  const enabled = open && subscriptionId !== null;

  const subQuery = useQuery({
    queryKey: queryKeys.subscriptions.detail(subscriptionId ?? 0),
    queryFn: () => subscriptionsApi.get(subscriptionId!),
    enabled,
    initialData:
      initialSubscription && initialSubscription.id === subscriptionId ? initialSubscription : undefined,
  });

  const linksQuery = useQuery<SubscriptionPreviewDTO>({
    queryKey: queryKeys.subscriptions.links(subscriptionId ?? 0),
    queryFn: () => subscriptionsApi.links(subscriptionId!),
    enabled,
  });

  const chainsQuery = useQuery({
    queryKey: queryKeys.chains.all(),
    queryFn: () => chainsApi.list(),
    enabled,
    retry: false,
  });

  const nodesQuery = useQuery({
    queryKey: queryKeys.nodes.list(),
    queryFn: () => nodesApi.list(),
    enabled,
    retry: false,
  });

  const sub = subQuery.data ?? (initialSubscription?.id === subscriptionId ? initialSubscription : undefined);
  const preview = linksQuery.data;

  const safeQrUri = useMemo(() => sanitizeQrSvgToDataUri(preview?.qr_svg), [preview?.qr_svg]);

  const hasXhttpNode = useMemo(
    () => detectBoundChainUsesXhttp(sub, chainsQuery.data?.items, nodesQuery.data?.items),
    [sub, chainsQuery.data?.items, nodesQuery.data?.items],
  );

  const singboxApiUnprocessable = linksQuery.error instanceof ApiError && linksQuery.error.status === 422;

  const isInactive = Boolean(sub && (sub.status !== 'active' || sub.user_status !== 'active'));
  const subUrl = preview?.sub_url ?? sub?.sub_url ?? '';
  const xrayUrl = useMemo(() => buildDerivedFormatUrl(subUrl, 'xray'), [subUrl]);
  const xrayJsonUrl = useMemo(() => buildDerivedFormatUrl(subUrl, 'xray-json'), [subUrl]);

  const markCopied = (key: string, label: string) => {
    setCopiedKey(key);
    if (copyTimerRef.current !== null) {
      clearTimeout(copyTimerRef.current);
    }
    copyTimerRef.current = setTimeout(() => {
      setCopiedKey((curr) => (curr === key ? null : curr));
    }, 2000);
    toast({ severity: 'success', title: `${label} copied` });
  };

  const handleCopy = async (key: string, text: string, label: string) => {
    if (!text) return;
    try {
      await writeClipboardText(text);
      markCopied(key, label);
    } catch {
      toast({
        severity: 'error',
        title: 'Clipboard unavailable',
        description: 'Copy manually from the monospace preview field.',
      });
    }
  };

  const invalidateSubscriptionData = async (id: number, userId?: number) => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: queryKeys.subscriptions.detail(id) }),
      queryClient.invalidateQueries({ queryKey: queryKeys.subscriptions.links(id) }),
      queryClient.invalidateQueries({ queryKey: ['subscriptions'] }),
      queryClient.invalidateQueries({ queryKey: ['users'] }),
      ...(userId ? [queryClient.invalidateQueries({ queryKey: queryKeys.users.detail(userId) })] : []),
    ]);
  };

  const rotateMutation = useMutation({
    mutationFn: (id: number) => subscriptionsApi.rotateToken(id),
    onSuccess: async (updated) => {
      setRotateConfirmOpen(false);
      queryClient.setQueryData(queryKeys.subscriptions.detail(updated.id), updated);
      await invalidateSubscriptionData(updated.id, updated.user_id);
      toast({
        severity: 'success',
        title: 'Subscription token rotated',
        description: `Issued a new subscription URL for ${updated.name}. UUIDs were preserved.`,
      });
    },
    onError: (err) => {
      const message = err instanceof ApiError ? err.error : 'Failed to rotate subscription token.';
      toast({ severity: 'error', title: 'Token rotation failed', description: message });
    },
  });

  const quickReactivateMutation = useMutation({
    mutationFn: async (payload: { id: number; patch: Parameters<typeof subscriptionsApi.patch>[1] }) =>
      subscriptionsApi.patch(payload.id, payload.patch),
    onSuccess: async (updated) => {
      queryClient.setQueryData(queryKeys.subscriptions.detail(updated.id), updated);
      await invalidateSubscriptionData(updated.id, updated.user_id);
      toast({
        severity: 'success',
        title: 'Subscription updated',
        description: `${updated.name} status is now ${updated.status}.`,
      });
    },
    onError: (err) => {
      const message = err instanceof ApiError ? err.error : 'Unable to update subscription.';
      toast({ severity: 'error', title: 'Update failed', description: message });
    },
  });

  const handleTabKeyDown = (event: KeyboardEvent<HTMLButtonElement>, currentIndex: number) => {
    let nextIndex: number | null = null;
    if (event.key === 'ArrowRight') {
      nextIndex = (currentIndex + 1) % FORMAT_TABS.length;
    } else if (event.key === 'ArrowLeft') {
      nextIndex = (currentIndex - 1 + FORMAT_TABS.length) % FORMAT_TABS.length;
    } else if (event.key === 'Home') {
      nextIndex = 0;
    } else if (event.key === 'End') {
      nextIndex = FORMAT_TABS.length - 1;
    }

    if (nextIndex !== null) {
      event.preventDefault();
      const targetTab = FORMAT_TABS[nextIndex];
      if (targetTab) {
        setActiveTab(targetTab.id);
        tabRefs.current[targetTab.id]?.focus();
      }
    }
  };

  const quickAction = (() => {
    if (!sub || sub.user_status !== 'active') return undefined;
    if (sub.status === 'disabled') {
      return {
        label: 'Enable',
        loading: quickReactivateMutation.isPending,
        onClick: () => quickReactivateMutation.mutate({ id: sub.id, patch: { status: 'active' } }),
      };
    }
    if (sub.status === 'limited') {
      return {
        label: 'Reset Traffic',
        loading: quickReactivateMutation.isPending,
        onClick: () => quickReactivateMutation.mutate({ id: sub.id, patch: { reset_traffic: true } }),
      };
    }
    if (sub.status === 'expired') {
      return {
        label: 'Clear Expiry',
        loading: quickReactivateMutation.isPending,
        onClick: () => quickReactivateMutation.mutate({ id: sub.id, patch: { expire_at: null } }),
      };
    }
    return undefined;
  })();

  const activeFormatValue = preview?.formats[activeTab] ?? '';
  const activeTabMeta = FORMAT_TABS.find((t) => t.id === activeTab) ?? FORMAT_TABS[0]!;

  return (
    <>
      <SlideOverInspector
        open={open}
        onOpenChange={onOpenChange}
        width={480}
        title={sub ? `Delivery & QR · ${sub.name}` : 'Delivery & QR'}
        subtitle={sub ? `${sub.username} · ${sub.xray_email}` : undefined}
        footer={
          sub ? (
            <>
              {onEditSubscription ? (
                <Button variant="secondary" size="sm" onClick={() => onEditSubscription(sub)}>
                  Edit Subscription
                </Button>
              ) : null}
              <Button variant="ghost" size="sm" onClick={() => onOpenChange(false)}>
                Close
              </Button>
            </>
          ) : undefined
        }
      >
        {subQuery.isLoading && !sub ? (
          <div className="flex flex-col gap-4">
            <Skeleton variant="card" height="220px" />
            <Skeleton variant="card" height="160px" />
          </div>
        ) : subQuery.isError && !sub ? (
          <InlineAlertBanner
            severity="error"
            message={
              subQuery.error instanceof ApiError
                ? subQuery.error.error
                : 'Failed to load subscription details.'
            }
            action={{ label: 'Retry', onClick: () => void subQuery.refetch() }}
          />
        ) : sub ? (
          <div className="flex flex-col gap-5">
            {isInactive ? (
              <InlineAlertBanner
                severity="warning"
                message="Subscription unavailable — Public listener returns 403 for client formats until reactivated"
                action={quickAction}
              />
            ) : null}

            {/* Gradient Hero Card */}
            <section
              aria-label="Subscription delivery summary"
              className="relative overflow-hidden rounded-[20px] border border-[#9D86FF]/35 p-5"
              style={{ background: 'var(--bg-hero-gradient)' }}
            >
              <svg
                aria-hidden="true"
                viewBox="0 0 420 120"
                preserveAspectRatio="none"
                className="pointer-events-none absolute right-0 bottom-0 left-0 h-28 w-full opacity-25"
              >
                <path d="M0 96 C 110 42, 220 116, 420 32 L 420 120 L 0 120 Z" fill="url(#waygateHeroWave)" />
                <defs>
                  <linearGradient id="waygateHeroWave" x1="0%" y1="0%" x2="100%" y2="0%">
                    <stop offset="0%" stopColor="#7B61FF" stopOpacity="0.35" />
                    <stop offset="100%" stopColor="#4FD1C5" stopOpacity="0.2" />
                  </linearGradient>
                </defs>
              </svg>

              <div className="relative flex flex-col gap-4">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex min-w-0 flex-wrap items-center gap-2">
                    <span translate="no" className="type-heading truncate text-[#F8FAFC]">
                      {sub.username} / {sub.name}
                    </span>
                    <StatusBadge variant={sub.status} size="sm" />
                  </div>
                  <BentoDrillButton
                    to={`/users/${sub.user_id}`}
                    aria-label={`Open user ${sub.username}`}
                    onClick={() => onOpenChange(false)}
                  />
                </div>

                {/* Split-Weight Quota Readout + White-Backed QR Code */}
                <div className="flex flex-col-reverse items-start justify-between gap-4 sm:flex-row sm:items-center">
                  <div className="flex min-w-0 flex-1 flex-col gap-2">
                    <div className="flex items-baseline gap-1.5">
                      <span className="type-kpi text-[#F8FAFC]">
                        {formatBytesGiBNumber(sub.traffic_used_bytes)}
                      </span>
                      <span className="type-kpi-unit text-[#8B8FA3]">
                        / {formatLimitDisplay(sub.traffic_limit_bytes)}
                      </span>
                    </div>

                    <SegmentedQuotaBar
                      usedBytes={sub.traffic_used_bytes}
                      limitBytes={sub.traffic_limit_bytes}
                      status={sub.status}
                    />

                    <p className="type-meta text-[#A0A4B8]">
                      {formatResetStrategy(sub.traffic_reset_strategy)} · Exp{' '}
                      {formatDateShortUTC(sub.expire_at)}
                    </p>
                  </div>

                  {/* Explicit #FFFFFF 8px Quiet-Zone QR Code Frame */}
                  <div className="mx-auto shrink-0 sm:mx-0">
                    {linksQuery.isLoading ? (
                      <div className="size-[160px] rounded-[12px] bg-[#FFFFFF] p-2">
                        <Skeleton className="size-full rounded-[8px] bg-[#E2E8F0]" />
                      </div>
                    ) : safeQrUri ? (
                      <div className="size-[160px] rounded-[12px] bg-[#FFFFFF] p-2 shadow-sm">
                        <img
                          src={safeQrUri}
                          width={144}
                          height={144}
                          alt={`Subscription QR code for ${sub.username} / ${sub.name}`}
                          className="block size-full object-contain"
                        />
                      </div>
                    ) : (
                      <div className="grid size-[160px] place-items-center rounded-[12px] border border-white/10 bg-[#0D0D14] p-3 text-center">
                        <span className="type-meta text-[#8B8FA3]">QR preview unavailable</span>
                      </div>
                    )}
                  </div>
                </div>

                {/* Subscription URL Well + Actions */}
                <div className="flex flex-col gap-2.5">
                  <div className="rounded-[12px] border border-white/10 bg-[#0D0D14] px-3 py-2">
                    <p translate="no" title={subUrl} className="type-mono-sm truncate text-[#F8FAFC]">
                      {subUrl || 'Subscription URL unavailable'}
                    </p>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <Button
                      variant="primary"
                      size="sm"
                      leftIcon={<Copy size={14} />}
                      disabled={!subUrl}
                      onClick={() => void handleCopy('sub_url', subUrl, 'Subscription URL')}
                    >
                      {copiedKey === 'sub_url' ? 'Copied' : 'Copy URL'}
                    </Button>
                    <Button
                      variant="secondary"
                      size="sm"
                      leftIcon={<Refresh size={14} />}
                      loading={rotateMutation.isPending}
                      onClick={() => setRotateConfirmOpen(true)}
                    >
                      Rotate Token
                    </Button>
                  </div>
                </div>

                {/* Direct Core Endpoint Note & Derived ?format=xray / xray-json Links */}
                <div className="flex flex-col gap-1.5 border-t border-white/8 pt-3">
                  <p className="type-meta text-[#4FD1C5]">
                    Direct Core Endpoint: ?format=xray (or ?format=xray-json)
                  </p>
                  <p className="type-meta text-[#8B8FA3]">
                    Rotating token invalidates old sub_url immediately (UUIDs preserved)
                  </p>
                  {subUrl ? (
                    <div className="mt-1 flex flex-col gap-1.5">
                      <div className="flex items-center justify-between gap-2 rounded-[10px] border border-white/8 bg-[#0D0D14] px-2.5 py-1.5">
                        <span translate="no" className="type-mono-sm min-w-0 flex-1 truncate text-[#A0A4B8]">
                          {xrayUrl}
                        </span>
                        <Button
                          variant="ghost"
                          size="sm"
                          aria-label="Copy Xray link"
                          onClick={() => void handleCopy('xray', xrayUrl, 'Xray link')}
                        >
                          {copiedKey === 'xray' ? 'Copied' : 'Copy'}
                        </Button>
                      </div>
                      <div className="flex items-center justify-between gap-2 rounded-[10px] border border-white/8 bg-[#0D0D14] px-2.5 py-1.5">
                        <span translate="no" className="type-mono-sm min-w-0 flex-1 truncate text-[#A0A4B8]">
                          {xrayJsonUrl}
                        </span>
                        <Button
                          variant="ghost"
                          size="sm"
                          aria-label="Copy Xray JSON link"
                          onClick={() => void handleCopy('xray-json', xrayJsonUrl, 'Xray JSON link')}
                        >
                          {copiedKey === 'xray-json' ? 'Copied' : 'Copy'}
                        </Button>
                      </div>
                    </div>
                  ) : null}
                </div>
              </div>
            </section>

            {/* Client Payload Formats (5 Tabs) */}
            <section aria-label="Client Payload Formats" className="flex flex-col gap-3">
              <div className="flex items-center justify-between gap-2">
                <h3 className="type-heading text-[#F8FAFC]">Client Payload Formats</h3>
              </div>

              <div
                role="tablist"
                aria-label="Subscription format tabs"
                className="flex flex-wrap items-center gap-1.5"
              >
                {FORMAT_TABS.map((tab, index) => {
                  const selected = activeTab === tab.id;
                  return (
                    <button
                      key={tab.id}
                      ref={(el) => {
                        tabRefs.current[tab.id] = el;
                      }}
                      type="button"
                      role="tab"
                      id={`sub-format-tab-${tab.id}`}
                      aria-selected={selected}
                      aria-controls={`sub-format-panel-${tab.id}`}
                      tabIndex={selected ? 0 : -1}
                      onClick={() => setActiveTab(tab.id)}
                      onKeyDown={(e) => handleTabKeyDown(e, index)}
                      className={cn(
                        'waygate-touch-target inline-flex h-8 items-center rounded-full border px-3 text-[0.75rem] font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out',
                        selected
                          ? 'waygate-cta-primary border-white/25 text-white'
                          : 'border-white/10 bg-[#111118] text-[#A0A4B8] hover:border-white/20 hover:text-[#F8FAFC]',
                      )}
                    >
                      {tab.label}
                    </button>
                  );
                })}
              </div>

              {activeTab === 'singbox' && (hasXhttpNode || singboxApiUnprocessable) ? (
                <InlineAlertBanner
                  severity="warning"
                  message="Sing-Box format does not natively support Xray XHTTP transport; use VLESS, Clash, or Xray JSON."
                />
              ) : null}

              {linksQuery.isError && !singboxApiUnprocessable ? (
                <InlineAlertBanner
                  severity="error"
                  message={
                    linksQuery.error instanceof ApiError
                      ? linksQuery.error.error
                      : 'Failed to load client format links.'
                  }
                  action={{ label: 'Retry', onClick: () => void linksQuery.refetch() }}
                />
              ) : (
                <div
                  role="tabpanel"
                  id={`sub-format-panel-${activeTab}`}
                  aria-labelledby={`sub-format-tab-${activeTab}`}
                  className="rounded-[12px] border border-white/8 bg-[#0D0D14] p-3.5"
                >
                  <div className="mb-2 flex items-center justify-between gap-2 border-b border-white/6 pb-2">
                    <span className="type-meta text-[#A0A4B8]">{activeTabMeta.label} endpoint</span>
                    <Button
                      variant="secondary"
                      size="sm"
                      leftIcon={<Copy size={14} />}
                      disabled={!activeFormatValue}
                      onClick={() =>
                        void handleCopy(`fmt-${activeTab}`, activeFormatValue, `${activeTabMeta.label} link`)
                      }
                    >
                      {copiedKey === `fmt-${activeTab}` ? 'Copied' : 'Copy'}
                    </Button>
                  </div>
                  {linksQuery.isLoading ? (
                    <Skeleton variant="text" className="h-12 w-full" />
                  ) : (
                    <pre
                      translate="no"
                      className="type-mono-sm m-0 max-h-48 overflow-auto whitespace-pre-wrap break-all text-[#6EE7B7]"
                    >
                      {activeFormatValue || 'No format payload returned.'}
                    </pre>
                  )}
                </div>
              )}
            </section>

            {/* Assigned Routing Chains Card */}
            <section
              aria-label="Assigned Routing Chains"
              className="rounded-[16px] border border-white/8 bg-[#111118] p-4"
            >
              <div className="mb-3 flex items-center justify-between gap-2">
                <h3 className="type-heading text-[#F8FAFC]">Assigned Routing Chains ({sub.chains.length})</h3>
              </div>

              {sub.chains.length === 0 ? (
                <p className="type-meta text-[#8B8FA3]">No routing chains assigned to this subscription.</p>
              ) : (
                <ul className="flex flex-col gap-2">
                  {sub.chains.map((chain) => (
                    <li
                      key={chain.chain_id}
                      className="flex items-center justify-between gap-3 rounded-[12px] border border-white/6 bg-[#0D0D14] px-3 py-2.5"
                    >
                      <div className="flex min-w-0 flex-col gap-0.5">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span translate="no" className="type-table text-[#F8FAFC]">
                            {chain.chain_name}
                          </span>
                          {chain.chain_label ? (
                            <span className="type-meta text-[#8B8FA3]">· {chain.chain_label}</span>
                          ) : null}
                        </div>
                        <span translate="no" className="type-mono-sm truncate text-[#A0A4B8]">
                          client_uuid: {chain.client_uuid}
                        </span>
                      </div>
                      <Link
                        to={`/chains?chain=${chain.chain_id}`}
                        aria-label={`Inspect chain ${chain.chain_name}`}
                        onClick={() => onOpenChange(false)}
                        className="waygate-touch-target inline-grid size-8 shrink-0 place-items-center rounded-full border border-white/12 bg-[#171721] text-[#F8FAFC] hover:border-[#9D86FF] hover:bg-[#222232]"
                      >
                        <ArrowUpRight size={14} />
                      </Link>
                    </li>
                  ))}
                </ul>
              )}

              <p className="type-meta mt-3 text-[#8B8FA3]">
                Chains sharing the same (entry_node, entry_port) reuse the same client_uuid automatically.
              </p>
            </section>
          </div>
        ) : null}
      </SlideOverInspector>

      <ConfirmDialog
        open={rotateConfirmOpen}
        onOpenChange={setRotateConfirmOpen}
        variant="destructive"
        title="Rotate subscription token?"
        description="Rotating the token invalidates the old sub_url immediately. Existing vless_uuid and per-chain client_uuid credentials remain preserved so active tunnels stay connected until clients refresh."
        confirmLabel="Rotate Token"
        cancelLabel="Cancel"
        loading={rotateMutation.isPending}
        onConfirm={async () => {
          if (sub) {
            await rotateMutation.mutateAsync(sub.id);
          }
        }}
      />
    </>
  );
}
