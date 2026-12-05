import { Link } from '@tanstack/react-router';
import type { SubscriptionDTO, UserDTO } from '@/api/types';
import { Button, InlineAlertBanner, Plus, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import { QuotaDisplay, SubscriptionChainsBadge, formatDateShortUTC } from '@/modules/subscriptions';

export interface UserExpandedSubscriptionsProps {
  user: UserDTO;
  subscriptions: readonly SubscriptionDTO[];
  loading?: boolean;
  error?: string | null;
  onRetry?: () => void;
  onAddSubscription: (user: UserDTO) => void;
  onOpenDelivery: (sub: SubscriptionDTO) => void;
  onEditSubscription: (sub: SubscriptionDTO) => void;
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
}: UserExpandedSubscriptionsProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();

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
        className="flex flex-wrap items-center justify-between gap-2.5 rounded-md border border-line-divider bg-surface px-3.5 py-2.5"
      >
        <span className="type-meta text-fg-secondary">
          {t('users.expanded.emptyDesc', { username: user.username })}
        </span>
        <Button
          variant="secondary"
          size="sm"
          leftIcon={<Plus size={12} />}
          onClick={() => onAddSubscription(user)}
        >
          {t('users.addSubscriptionRow')}
        </Button>
      </div>
    );
  }

  return (
    <div data-testid="user-expanded-subscriptions" className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="type-header text-fg-secondary">
          {t('users.expanded.heading', { count: subscriptions.length })}
        </span>
        <Link
          to="/users/$id"
          params={{ id: String(user.id) }}
          className="type-meta text-accent-signal hover:underline"
        >
          {t('users.expanded.openProfile')}
        </Link>
      </div>

      <ul className="flex flex-col gap-2">
        {subscriptions.map((sub) => (
          <li
            key={sub.id}
            data-testid={`user-expanded-sub-${sub.id}`}
            className="flex flex-col gap-2.5 rounded-md border border-line-hairline bg-surface px-3.5 py-2.5 lg:flex-row lg:items-center lg:justify-between lg:gap-4"
          >
            <div className="flex min-w-0 items-center justify-between gap-2.5 lg:max-w-[260px] lg:min-w-[200px]">
              <div className="flex min-w-0 flex-col gap-0.5">
                <span translate="no" className="type-table truncate font-semibold text-fg">
                  {sub.name}
                </span>
                <span translate="no" className="type-mono-sm truncate text-fg-muted">
                  {sub.xray_email}
                </span>
              </div>
              <StatusBadge variant={sub.status} label={statusLabel(sub.status)} size="sm" />
            </div>

            <div className="min-w-[160px] flex-1 lg:max-w-[300px]">
              <QuotaDisplay
                usedBytes={sub.traffic_used_bytes}
                limitBytes={sub.traffic_limit_bytes}
                status={sub.status}
                resetPeriod={t(`subscriptions.resetStrategies.${sub.traffic_reset_strategy}`)}
              />
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <SubscriptionChainsBadge chains={sub.chains} />
              {sub.expire_at ? (
                <span className="type-mono-sm whitespace-nowrap text-fg-secondary">
                  {t('subscriptions.deliveryDrawer.expLabel', {
                    date: formatDateShortUTC(sub.expire_at),
                  })}
                </span>
              ) : null}
            </div>

            <div className="flex shrink-0 flex-wrap items-center gap-1.5">
              <Button variant="primary" size="sm" onClick={() => onOpenDelivery(sub)}>
                {t('subscriptions.delivery')}
              </Button>
              <Button variant="secondary" size="sm" onClick={() => onEditSubscription(sub)}>
                {t('common.edit')}
              </Button>
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
}
