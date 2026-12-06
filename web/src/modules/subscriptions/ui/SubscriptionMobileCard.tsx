import { Link } from '@tanstack/react-router';
import type { SubscriptionDTO } from '@/api/types';
import { Button, StatusBadge } from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import { extractSubscriptionOnlineIps, formatDateShortUTC } from '../model/formatters';
import { OnlineIpsList } from './OnlineIpsList';
import { QuotaDisplay } from './QuotaDisplay';
import { SubscriptionChainsBadge } from './SubscriptionChainsBadge';

export interface SubscriptionMobileCardProps {
  sub: SubscriptionDTO;
  isSelected: boolean;
  resetting: boolean;
  onOpenDelivery: (subId: number) => void;
  onResetTraffic: (sub: SubscriptionDTO) => void;
  onEdit: (sub: SubscriptionDTO) => void;
  onDelete: (sub: SubscriptionDTO) => void;
}

export function SubscriptionMobileCard({
  sub,
  isSelected,
  resetting,
  onOpenDelivery,
  onResetTraffic,
  onEdit,
  onDelete,
}: SubscriptionMobileCardProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();

  return (
    <div className="flex flex-col gap-2.5">
      <div className="flex items-start justify-between gap-2">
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
        </div>
        <StatusBadge variant={sub.status} label={statusLabel(sub.status)} size="sm" />
      </div>

      <QuotaDisplay
        usedBytes={sub.traffic_used_bytes}
        limitBytes={sub.traffic_limit_bytes}
        status={sub.status}
        resetPeriod={t(`subscriptions.resetStrategies.${sub.traffic_reset_strategy}`)}
      />

      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="type-meta text-fg-muted">{t('subscriptions.columns.chains')}</span>
        <SubscriptionChainsBadge chains={sub.chains} />
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="type-meta text-fg-muted">{t('subscriptions.columns.onlineIps')}</span>
        <OnlineIpsList ips={extractSubscriptionOnlineIps(sub)} />
      </div>

      <div className="flex flex-wrap items-center gap-2 pt-1">
        <Button
          variant={isSelected ? 'primary' : 'secondary'}
          size="sm"
          className="min-h-11 flex-1"
          onClick={() => onOpenDelivery(sub.id)}
        >
          {t('subscriptions.delivery')}
        </Button>
        <Button
          variant="secondary"
          size="sm"
          className="min-h-11"
          loading={resetting}
          onClick={() => onResetTraffic(sub)}
        >
          {t('subscriptions.resetTraffic')}
        </Button>
        <Button variant="secondary" size="sm" className="min-h-11" onClick={() => onEdit(sub)}>
          {t('common.edit')}
        </Button>
        <Button variant="danger-outline" size="sm" className="min-h-11" onClick={() => onDelete(sub)}>
          {t('common.delete')}
        </Button>
      </div>
    </div>
  );
}
