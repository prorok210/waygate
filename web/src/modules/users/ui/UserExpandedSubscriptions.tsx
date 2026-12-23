import type { Schemas } from '@/api/types';
import { Button, InlineAlertBanner, Plus, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { QuotaDisplay, SubscriptionChainsBadge, formatDateShortUTC } from '@/modules/subscriptions';

export interface UserExpandedSubscriptionsProps {
  user: Schemas['UserDTO'];
  subscriptions: readonly Schemas['SubscriptionDTO'][];
  loading?: boolean;
  error?: string | null;
  onRetry?: () => void;
  onAddSubscription: (user: Schemas['UserDTO']) => void;
  onOpenDelivery: (sub: Schemas['SubscriptionDTO']) => void;
  onEditSubscription: (sub: Schemas['SubscriptionDTO']) => void;
  canMutate?: boolean;
}

export function UserExpandedSubscriptions({
  user,
  subscriptions,
  loading = false,
  error = null,
  onRetry,
  onAddSubscription,
  onOpenDelivery,
  onEditSubscription,
  canMutate = true,
}: UserExpandedSubscriptionsProps) {
  const { t } = useI18n();

  if (loading) {
    return (
      <div data-testid="user-expanded-subs-loading" className="flex flex-col gap-2">
        <Skeleton variant="row" />
        <Skeleton variant="row" />
      </div>
    );
  }

  if (error) {
    return (
      <InlineAlertBanner
        severity="error"
        message={error}
        action={onRetry ? { label: t('common.retry'), onClick: onRetry } : undefined}
      />
    );
  }

  if (subscriptions.length === 0) {
    return (
      <div
        data-testid="user-expanded-subs-empty"
        className="flex flex-wrap items-center justify-between gap-2.5 rounded-md bg-capsule/70 px-3.5 py-2.5"
      >
        <span className="type-meta text-fg-secondary">
          {t('users.expanded.emptyDesc', { username: user.username })}
        </span>
        {canMutate ? (
          <Button
            variant="secondary"
            size="sm"
            leftIcon={<Plus size={12} />}
            onClick={() => onAddSubscription(user)}
          >
            {t('users.addSubscriptionRow')}
          </Button>
        ) : null}
      </div>
    );
  }

  return (
    <div data-testid="user-expanded-subscriptions" className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span className="type-header text-fg-muted">
          {t('users.expanded.heading', { count: subscriptions.length })}
        </span>
      </div>

      <ul className="grid grid-cols-1 gap-1.5 lg:grid-cols-[minmax(0,0.72fr)_auto_minmax(0,1.56fr)_minmax(0,2.07fr)_auto] lg:gap-x-4 lg:gap-y-1.5">
        {subscriptions.map((sub) => (
          <li
            key={sub.id}
            data-testid={`user-expanded-sub-${sub.id}`}
            className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2.5 gap-y-2 rounded-md bg-capsule/70 px-3.5 py-2.5 transition-colors duration-150 hover:bg-elevated/60 lg:col-span-full lg:grid-cols-subgrid lg:gap-x-4 lg:gap-y-0"
          >
            <div data-testid="user-expanded-sub-identity" className="flex min-w-0 flex-col gap-0.5">
              <span translate="no" className="type-table truncate font-semibold text-fg">
                {sub.name}
              </span>
              <span translate="no" className="type-mono-sm truncate text-fg-muted">
                {sub.xray_email}
              </span>
            </div>

            <div data-testid="user-expanded-sub-status" className="justify-self-end lg:justify-self-start">
              <StatusBadge variant={sub.status} label={t(`subscriptions.statuses.${sub.status}`)} size="sm" />
            </div>

            <div data-testid="user-expanded-sub-quota" className="col-span-2 min-w-0 lg:col-span-1">
              <QuotaDisplay
                usedBytes={sub.traffic_used_bytes}
                limitBytes={sub.traffic_limit_bytes}
                status={sub.status}
                resetPeriod={t(`subscriptions.resetStrategies.${sub.traffic_reset_strategy}`)}
              />
            </div>

            <div
              data-testid="user-expanded-sub-chains"
              className="col-span-2 flex min-w-0 flex-wrap items-center gap-2 lg:col-span-1"
            >
              <SubscriptionChainsBadge chains={sub.chains} className="flex-row flex-wrap items-center" />
              {sub.expire_at ? (
                <span className="type-mono-sm whitespace-nowrap text-fg-secondary">
                  {t('subscriptions.deliveryDrawer.expLabel', {
                    date: formatDateShortUTC(sub.expire_at),
                  })}
                </span>
              ) : null}
            </div>

            <div
              data-testid="user-expanded-sub-actions"
              className="col-span-2 flex flex-wrap items-center gap-1 lg:col-span-1 lg:flex-nowrap lg:justify-end"
            >
              <Button
                variant="primary"
                size="sm"
                className="whitespace-nowrap"
                onClick={() => onOpenDelivery(sub)}
              >
                {t('subscriptions.delivery')}
              </Button>
              {canMutate ? (
                <Button
                  variant="ghost"
                  size="sm"
                  className="whitespace-nowrap"
                  onClick={() => onEditSubscription(sub)}
                >
                  {t('common.edit')}
                </Button>
              ) : null}
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
}
