import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { queryKeys, subscriptionsApi } from '../../api/queries';
import type { SubscriptionDTO, UserDTO } from '../../api/types';
import { Plus } from '../../components/icons';
import {
  Button,
  ConfirmDialog,
  InlineAlertBanner,
  SegmentedQuotaBar,
  Skeleton,
  StatusBadge,
  useToast,
} from '../../components/ui';
import { formatDateShortUTC, formatResetStrategy } from '../subscriptions';

export interface UserSubscriptionsAccordionProps {
  user: UserDTO;
  isExpanded?: boolean;
  activeDeliverySubId?: number | null;
  onOpenDelivery: (sub: SubscriptionDTO) => void;
  onAddSubscription: (user: UserDTO) => void;
  onEditSubscription: (sub: SubscriptionDTO) => void;
}

export function UserSubscriptionsAccordion({
  user,
  isExpanded = true,
  activeDeliverySubId = null,
  onOpenDelivery,
  onAddSubscription,
  onEditSubscription,
}: UserSubscriptionsAccordionProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const [rotateTarget, setRotateTarget] = useState<SubscriptionDTO | null>(null);

  const subsQuery = useQuery({
    queryKey: queryKeys.subscriptions.list({ user_id: user.id }),
    queryFn: () => subscriptionsApi.list({ user_id: user.id }),
    enabled: isExpanded,
  });

  const rotateMutation = useMutation({
    mutationFn: (subId: number) => subscriptionsApi.rotateToken(subId),
    onSuccess: async (updated) => {
      setRotateTarget(null);
      queryClient.setQueryData(queryKeys.subscriptions.detail(updated.id), updated);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: queryKeys.subscriptions.links(updated.id) }),
        queryClient.invalidateQueries({ queryKey: ['subscriptions'] }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
      ]);
      toast({
        severity: 'success',
        title: 'Subscription token rotated',
        description: `Issued a new URL for ${updated.name}. UUIDs preserved.`,
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : 'Unable to rotate token.';
      toast({ severity: 'error', title: 'Rotation failed', description: msg });
    },
  });

  const items = subsQuery.data?.items ?? [];

  return (
    <div className="flex flex-col gap-3 rounded-[12px] bg-[#0D0D14]">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/6 pb-2">
        <div className="flex flex-wrap items-center gap-2">
          <span className="type-table text-[#F8FAFC]">
            Subscriptions for <span translate="no">{user.username}</span>
          </span>
          <span className="type-mono-sm text-[#8B8FA3]">GET /api/v1/subscriptions?user_id={user.id}</span>
        </div>
        {!subsQuery.isLoading && !subsQuery.isError ? (
          <span className="type-meta text-[#8B8FA3]">
            {items.length} {items.length === 1 ? 'subscription' : 'subscriptions'}
          </span>
        ) : null}
      </div>

      {subsQuery.isLoading ? (
        <div className="flex flex-col gap-2" aria-label="Loading subscriptions">
          <Skeleton variant="row" />
          <Skeleton variant="row" />
        </div>
      ) : subsQuery.isError ? (
        <InlineAlertBanner
          severity="error"
          message={
            subsQuery.error instanceof ApiError
              ? subsQuery.error.error
              : `Failed to load subscriptions for ${user.username}.`
          }
          action={{ label: 'Retry', onClick: () => void subsQuery.refetch() }}
        />
      ) : items.length === 0 ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-[12px] border border-white/6 bg-[#171721] px-4 py-3">
          <span className="type-table text-[#A0A4B8]">
            No subscriptions created for <span translate="no">{user.username}</span> yet.
          </span>
          <Button
            variant="primary"
            size="sm"
            leftIcon={<Plus size={14} />}
            onClick={() => onAddSubscription(user)}
          >
            Add Subscription for {user.username}
          </Button>
        </div>
      ) : (
        <div className="flex flex-col gap-2">
          {items.map((sub) => {
            const isDrawerOpen = activeDeliverySubId === sub.id;
            return (
              <div
                key={sub.id}
                className="flex flex-col justify-between gap-3 rounded-[12px] border border-white/8 bg-[#171721] p-3.5 lg:flex-row lg:items-center"
              >
                <div className="flex min-w-0 flex-1 flex-col gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span translate="no" className="type-table text-[#F8FAFC]">
                      {sub.name}
                    </span>
                    <StatusBadge variant={sub.status} size="sm" />
                    <span className="type-mono-sm text-[#A0A4B8]">
                      Exp {formatDateShortUTC(sub.expire_at)}
                    </span>
                    <span className="waygate-pill inline-flex h-5 items-center rounded-full border border-white/10 bg-[#111118] px-2 text-[0.75rem] text-[#A0A4B8]">
                      {sub.chains.length === 0
                        ? '0 chains'
                        : `${sub.chains.length} ${sub.chains.length === 1 ? 'chain' : 'chains'}`}
                    </span>
                  </div>

                  <div className="max-w-sm">
                    <SegmentedQuotaBar
                      usedBytes={sub.traffic_used_bytes}
                      limitBytes={sub.traffic_limit_bytes}
                      status={sub.status}
                      resetPeriod={formatResetStrategy(sub.traffic_reset_strategy)}
                    />
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  <Button
                    variant={isDrawerOpen ? 'primary' : 'secondary'}
                    size="sm"
                    onClick={() => onOpenDelivery(sub)}
                  >
                    Delivery / QR
                  </Button>
                  <Button variant="secondary" size="sm" onClick={() => setRotateTarget(sub)}>
                    Rotate Token
                  </Button>
                  <Button variant="secondary" size="sm" onClick={() => onEditSubscription(sub)}>
                    Edit
                  </Button>
                </div>
              </div>
            );
          })}
        </div>
      )}

      {!subsQuery.isLoading && !subsQuery.isError && items.length > 0 ? (
        <div className="flex items-center justify-between gap-2 pt-1">
          <Button
            variant="secondary"
            size="sm"
            leftIcon={<Plus size={14} />}
            onClick={() => onAddSubscription(user)}
          >
            Add Subscription for {user.username}
          </Button>
        </div>
      ) : null}

      <ConfirmDialog
        open={rotateTarget !== null}
        onOpenChange={(next) => {
          if (!next) setRotateTarget(null);
        }}
        variant="destructive"
        title={rotateTarget ? `Rotate token for ${rotateTarget.name}?` : 'Rotate subscription token?'}
        description="The current subscription URL will be invalidated immediately. Existing vless_uuid and chain client_uuid values stay preserved."
        confirmLabel="Rotate Token"
        cancelLabel="Cancel"
        loading={rotateMutation.isPending}
        onConfirm={async () => {
          if (rotateTarget) {
            await rotateMutation.mutateAsync(rotateTarget.id);
          }
        }}
      />
    </div>
  );
}
