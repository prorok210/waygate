import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { Button, EditIcon, QrCodeIcon, Refresh, Rollback, StatusBadge, Trash } from '@/common/ui';
import { useI18n } from '@/i18n';
import { extractSubscriptionOnlineIps, formatDateShortUTC } from '../model/formatters';
import { OnlineIpsList } from './OnlineIpsList';
import { QuotaDisplay } from './QuotaDisplay';
import { SubscriptionChainsBadge } from './SubscriptionChainsBadge';

export interface SubscriptionMobileCardProps {
  sub: Schemas['SubscriptionDTO'];
  isSelected: boolean;
  resetting: boolean;
  onOpenDelivery: (subId: number) => void;
  onResetTraffic: (sub: Schemas['SubscriptionDTO']) => void;
  onEdit: (sub: Schemas['SubscriptionDTO']) => void;
  onDelete: (sub: Schemas['SubscriptionDTO']) => void;
  onRotateToken?: (sub: Schemas['SubscriptionDTO']) => void;
  canMutate?: boolean;
  checked?: boolean;
  onToggleSelect?: (subId: number) => void;
}

export function SubscriptionMobileCard({
  sub,
  isSelected,
  resetting,
  onOpenDelivery,
  onResetTraffic,
  onEdit,
  onDelete,
  onRotateToken,
  canMutate = true,
  checked = false,
  onToggleSelect,
}: SubscriptionMobileCardProps) {
  const { t } = useI18n();

  return (
    <div className="flex flex-col gap-2.5">
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-start gap-1.5">
          {canMutate && onToggleSelect ? (
            <label
              onClick={(e) => e.stopPropagation()}
              className="waygate-touch-target flex min-h-10 min-w-10 shrink-0 cursor-pointer items-center justify-center"
            >
              <input
                type="checkbox"
                checked={checked}
                aria-label={t('subscriptions.bulk.selectRowAria', { name: sub.name })}
                onChange={() => onToggleSelect(sub.id)}
                className="size-5 accent-accent"
              />
            </label>
          ) : null}
          <div className="flex min-w-0 flex-col gap-0.5">
            <span translate="no" className="type-table truncate text-fg">
              {sub.name}
            </span>
            <span translate="no" className="type-mono-sm truncate text-fg-secondary">
              <Link
                to="/users/$id"
                params={{ id: String(sub.user_id) }}
                onClick={(event) => event.stopPropagation()}
                className="hover:text-accent-signal hover:underline"
              >
                {sub.username}
              </Link>{' '}
              · {formatDateShortUTC(sub.expire_at, t('common.never'))}
            </span>
            {sub.access_group_name ? (
              <span className="type-meta truncate text-accent-signal">{sub.access_group_name}</span>
            ) : null}
          </div>
        </div>
        <StatusBadge variant={sub.status} label={t(`subscriptions.statuses.${sub.status}`)} size="sm" />
      </div>

      <QuotaDisplay
        usedBytes={sub.traffic_used_bytes}
        limitBytes={sub.traffic_limit_bytes}
        status={sub.status}
        resetPeriod={t(`subscriptions.resetStrategies.${sub.traffic_reset_strategy}`)}
      />

      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="type-meta text-fg-muted">{t('subscriptions.columns.chains')}</span>
        <div className="flex flex-wrap items-center justify-end gap-1.5">
          <SubscriptionChainsBadge chains={sub.chains} />
          {(sub.effective_chain_ids?.length ?? 0) > sub.chain_ids.length ? (
            <span className="type-meta text-accent-signal">
              {t('subscriptions.accessGroups.inheritedCount', {
                count: (sub.effective_chain_ids?.length ?? 0) - sub.chain_ids.length,
              })}
            </span>
          ) : null}
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="type-meta text-fg-muted">{t('subscriptions.columns.onlineIps')}</span>
        <OnlineIpsList ips={extractSubscriptionOnlineIps(sub)} />
      </div>

      <div className="flex flex-wrap items-center gap-2 pt-1" onClick={(e) => e.stopPropagation()}>
        <Button
          variant={isSelected ? 'primary' : 'secondary'}
          size="sm"
          className="min-h-11 flex-1"
          leftIcon={<QrCodeIcon size={13} />}
          onClick={() => onOpenDelivery(sub.id)}
        >
          {t('subscriptions.delivery')}
        </Button>
        {canMutate ? (
          <>
            <Button
              variant="ghost"
              size="sm"
              className="min-h-11"
              leftIcon={<Rollback size={13} />}
              loading={resetting}
              onClick={() => onResetTraffic(sub)}
            >
              {t('subscriptions.resetTraffic')}
            </Button>
            <Button
              variant="ghost"
              size="sm"
              className="min-h-11"
              leftIcon={<EditIcon size={13} />}
              onClick={() => onEdit(sub)}
            >
              {t('common.edit')}
            </Button>
            {onRotateToken ? (
              <Button
                variant="ghost"
                size="sm"
                className="min-h-11"
                leftIcon={<Refresh size={13} />}
                onClick={() => onRotateToken(sub)}
              >
                {t('subscriptions.rotateToken')}
              </Button>
            ) : null}
            <Button
              variant="danger-ghost"
              size="sm"
              className="min-h-11"
              leftIcon={<Trash size={13} />}
              onClick={() => onDelete(sub)}
            >
              {t('common.delete')}
            </Button>
          </>
        ) : null}
      </div>
    </div>
  );
}
