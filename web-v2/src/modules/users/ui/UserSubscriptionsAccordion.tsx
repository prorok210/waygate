import type { SubscriptionDTO, UserDTO } from '@/api/types';
import { Button, ConfirmDialog, InlineAlertBanner, Plus, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import {
  OnlineIpsList,
  QuotaDisplay,
  extractSubscriptionOnlineIps,
  formatDateShortUTC,
} from '@/modules/subscriptions';
import { useUserSubscriptions } from '../hooks/useUserSubscriptions';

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
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const subs = useUserSubscriptions(user.id, user.username, isExpanded);

  const countText =
    subs.items.length === 1
      ? t('users.accordion.countOne')
      : t('users.accordion.countMany', { count: subs.items.length });

  return (
    <div className="flex flex-col gap-3 rounded-md bg-input">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-line-divider pb-2">
        <div className="flex flex-wrap items-center gap-2">
          <span className="type-table text-fg">
            {t('users.accordion.heading')} <span translate="no">{user.username}</span>
          </span>
          {!subs.isLoading && !subs.errorMessage ? (
            <span className="type-meta text-fg-muted">
              ({t('users.accordion.activeSummary', { active: subs.activeCount })})
            </span>
          ) : null}
        </div>
        {!subs.isLoading && !subs.errorMessage ? (
          <span className="type-meta text-fg-muted">{countText}</span>
        ) : null}
      </div>

      {subs.isLoading ? (
        <div className="flex flex-col gap-2" aria-label={t('users.accordion.loadingAria')}>
          <Skeleton variant="row" />
          <Skeleton variant="row" />
        </div>
      ) : subs.errorMessage ? (
        <InlineAlertBanner
          severity="error"
          message={subs.errorMessage}
          action={{ label: t('common.retry'), onClick: subs.retry }}
        />
      ) : subs.items.length === 0 ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-line-divider bg-elevated px-4 py-3">
          <span className="type-table text-fg-secondary">
            {t('users.accordion.emptyPrefix')} <span translate="no">{user.username}</span>{' '}
            {t('users.accordion.emptySuffix')}
          </span>
          <Button
            variant="primary"
            size="sm"
            leftIcon={<Plus size={14} />}
            onClick={() => onAddSubscription(user)}
          >
            {t('users.addSubscriptionForUser', { username: user.username })}
          </Button>
        </div>
      ) : (
        <div className="flex flex-col gap-2">
          {subs.items.map((sub) => {
            const isDrawerOpen = activeDeliverySubId === sub.id;
            const chainLabel =
              sub.chains.length === 0
                ? t('subscriptions.chainCountZero')
                : sub.chains.length === 1
                  ? t('subscriptions.chainCountOne')
                  : t('subscriptions.chainCountMany', { count: sub.chains.length });

            return (
              <div
                key={sub.id}
                className="flex flex-col justify-between gap-3 rounded-md border border-line-hairline bg-elevated p-3.5 lg:flex-row lg:items-center"
              >
                <div className="flex min-w-0 flex-1 flex-col gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span translate="no" className="type-table text-fg">
                      {sub.name}
                    </span>
                    <StatusBadge variant={sub.status} label={statusLabel(sub.status)} size="sm" />
                    <span className="type-mono-sm text-fg-secondary">
                      {t('subscriptions.deliveryDrawer.expLabel', {
                        date: formatDateShortUTC(sub.expire_at, t('common.never')),
                      })}
                    </span>
                    <span className="waygate-pill inline-flex h-5 items-center rounded-full border border-line-hairline bg-surface px-2 text-[0.75rem] text-fg-secondary">
                      {chainLabel}
                    </span>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <span className="type-meta text-fg-muted">{t('subscriptions.columns.onlineIps')}:</span>
                    <OnlineIpsList ips={extractSubscriptionOnlineIps(sub)} />
                  </div>

                  <div className="max-w-sm">
                    <QuotaDisplay
                      usedBytes={sub.traffic_used_bytes}
                      limitBytes={sub.traffic_limit_bytes}
                      status={sub.status}
                      resetPeriod={t(`subscriptions.resetStrategies.${sub.traffic_reset_strategy}`)}
                    />
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  <Button
                    variant={isDrawerOpen ? 'primary' : 'secondary'}
                    size="sm"
                    onClick={() => onOpenDelivery(sub)}
                  >
                    {t('subscriptions.delivery')}
                  </Button>
                  <Button variant="secondary" size="sm" onClick={() => subs.setRotateTarget(sub)}>
                    {t('subscriptions.rotateToken')}
                  </Button>
                  <Button variant="secondary" size="sm" onClick={() => onEditSubscription(sub)}>
                    {t('common.edit')}
                  </Button>
                </div>
              </div>
            );
          })}
        </div>
      )}

      {!subs.isLoading && !subs.errorMessage && subs.items.length > 0 ? (
        <div className="flex items-center justify-between gap-2 pt-1">
          <Button
            variant="secondary"
            size="sm"
            leftIcon={<Plus size={14} />}
            onClick={() => onAddSubscription(user)}
          >
            {t('users.addSubscriptionForUser', { username: user.username })}
          </Button>
        </div>
      ) : null}

      <ConfirmDialog
        open={subs.rotateTarget !== null}
        onOpenChange={(next) => {
          if (!next) subs.setRotateTarget(null);
        }}
        variant="destructive"
        title={
          subs.rotateTarget
            ? t('users.accordion.rotateTitle', { name: subs.rotateTarget.name })
            : t('users.accordion.rotateTitleFallback')
        }
        description={t('users.accordion.rotateDesc')}
        confirmLabel={t('subscriptions.rotateToken')}
        cancelLabel={t('common.cancel')}
        loading={subs.rotating}
        onConfirm={subs.confirmRotate}
      />
    </div>
  );
}
