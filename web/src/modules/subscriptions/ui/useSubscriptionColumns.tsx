import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import {
  Button,
  DropdownMenu,
  EditIcon,
  MoreHorizontal,
  QrCodeIcon,
  Rollback,
  StatusBadge,
  Trash,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useI18n } from '@/i18n';
import { extractSubscriptionOnlineIps, formatDateShortUTC } from '../model/formatters';
import { OnlineIpsList } from './OnlineIpsList';
import { QuotaDisplay } from './QuotaDisplay';
import { SubscriptionChainsBadge } from './SubscriptionChainsBadge';

export interface BuildSubscriptionColumnsOptions {
  rows: readonly Schemas['SubscriptionDTO'][];
  selectedIds: readonly number[];
  activeDeliveryId: number | null;
  canMutate: boolean;
  resettingId: number | null;
  resettingTraffic: boolean;
  onToggleId: (id: number) => void;
  onToggleAllVisible: (visibleIds: readonly number[]) => void;
  onOpenDelivery: (id: number) => void;
  onEdit: (sub: Schemas['SubscriptionDTO']) => void;
  onResetTraffic: (sub: Schemas['SubscriptionDTO']) => void;
  onDelete: (sub: Schemas['SubscriptionDTO']) => void;
}

export function useSubscriptionColumns(
  opts: BuildSubscriptionColumnsOptions,
): DataTableColumn<Schemas['SubscriptionDTO']>[] {
  const { t } = useI18n();
  const visibleIds = opts.rows.map((s) => s.id);
  const allVisibleSelected = visibleIds.length > 0 && visibleIds.every((id) => opts.selectedIds.includes(id));

  const cols: DataTableColumn<Schemas['SubscriptionDTO']>[] = [];
  if (opts.canMutate) {
    cols.push({
      key: 'select',
      className: 'w-9 px-1 first:pl-3 xl:px-2 xl:first:pl-5',
      header: (
        <label
          onClick={(e) => e.stopPropagation()}
          className="waygate-touch-target flex min-h-10 min-w-10 cursor-pointer items-center justify-center md:min-h-7 md:min-w-7"
        >
          <input
            type="checkbox"
            checked={allVisibleSelected}
            aria-label={t('subscriptions.bulk.selectAllVisible')}
            onChange={() => opts.onToggleAllVisible(visibleIds)}
            className="size-4 accent-accent"
          />
        </label>
      ),
      renderCell: (sub) => (
        <label
          onClick={(e) => e.stopPropagation()}
          className="waygate-touch-target flex min-h-10 min-w-10 cursor-pointer items-center justify-center md:min-h-7 md:min-w-7"
        >
          <input
            type="checkbox"
            checked={opts.selectedIds.includes(sub.id)}
            aria-label={t('subscriptions.bulk.selectRowAria', { name: sub.name })}
            onChange={() => opts.onToggleId(sub.id)}
            className="size-4 accent-accent"
          />
        </label>
      ),
    });
  }

  cols.push(
    {
      key: 'name',
      header: t('subscriptions.columns.nameUser'),
      className: 'px-1 xl:px-2',
      renderCell: (sub) => (
        <div className="flex max-w-[122px] min-w-0 flex-col gap-0.5 xl:max-w-[168px]">
          <span
            translate="no"
            className="type-table truncate text-fg transition-colors duration-150 group-hover:text-accent-signal"
          >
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
            · {sub.xray_email}
          </span>
          {sub.access_group_name ? (
            <span className="type-meta truncate text-accent-signal">{sub.access_group_name}</span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'status',
      header: t('subscriptions.columns.status'),
      className: 'px-1 xl:px-2',
      renderCell: (sub) => (
        <StatusBadge variant={sub.status} label={t(`subscriptions.statuses.${sub.status}`)} />
      ),
    },
    {
      key: 'usage',
      header: t('subscriptions.columns.usage'),
      className: 'px-1 xl:px-2',
      renderCell: (sub) => (
        <div className="min-w-[84px] xl:min-w-[116px]">
          <QuotaDisplay
            usedBytes={sub.traffic_used_bytes}
            limitBytes={sub.traffic_limit_bytes}
            status={sub.status}
            resetPeriod={t(`subscriptions.resetStrategies.${sub.traffic_reset_strategy}`)}
          />
        </div>
      ),
    },
    {
      key: 'expiry',
      header: t('subscriptions.columns.expiry'),
      className: 'px-1 xl:px-2',
      renderCell: (sub) => (
        <span className="type-mono-sm whitespace-nowrap text-fg-secondary">
          {formatDateShortUTC(sub.expire_at, t('common.never'))}
        </span>
      ),
    },
    {
      key: 'chains',
      header: t('subscriptions.columns.chains'),
      className: 'px-1 xl:px-2',
      renderCell: (sub) => {
        const inherited = Math.max(0, (sub.effective_chain_ids?.length ?? 0) - sub.chain_ids.length);
        return (
          <div className="flex flex-col items-start gap-0.5">
            <SubscriptionChainsBadge chains={sub.chains} />
            {inherited > 0 ? (
              <span className="type-meta text-accent-signal">
                {t('subscriptions.accessGroups.inheritedCount', { count: inherited })}
              </span>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'online_ips',
      header: t('subscriptions.columns.onlineIps'),
      className: 'px-1 xl:px-2',
      renderCell: (sub) => <OnlineIpsList ips={extractSubscriptionOnlineIps(sub)} />,
    },
    {
      key: 'actions',
      header: t('subscriptions.columns.actions'),
      align: 'right',
      stickyLast: true,
      className: 'w-[1%] whitespace-nowrap pl-1 xl:pl-2 last:pr-2 xl:last:pr-3',
      renderCell: (sub) => (
        <div className="flex flex-nowrap items-center justify-end gap-1" onClick={(e) => e.stopPropagation()}>
          <Button
            variant={opts.activeDeliveryId === sub.id ? 'primary' : 'icon-only'}
            size="sm"
            className="size-9 p-0 md:size-7"
            aria-label={t('subscriptions.delivery')}
            title={t('subscriptions.delivery')}
            onClick={() => opts.onOpenDelivery(sub.id)}
          >
            <QrCodeIcon size={14} />
          </Button>
          {opts.canMutate ? (
            <DropdownMenu
              trigger={
                <Button
                  variant="icon-only"
                  size="sm"
                  className="size-9 p-0 md:size-7"
                  aria-label={t('subscriptions.rowMoreActionsAria', { name: sub.name })}
                  title={t('common.moreActions')}
                >
                  <MoreHorizontal size={14} />
                </Button>
              }
              items={[
                {
                  id: `sub-edit-${sub.id}`,
                  label: t('common.edit'),
                  icon: <EditIcon size={14} />,
                  onSelect: () => opts.onEdit(sub),
                },
                {
                  id: `sub-reset-${sub.id}`,
                  label: t('subscriptions.resetTraffic'),
                  icon: <Rollback size={14} />,
                  disabled: opts.resettingId === sub.id && opts.resettingTraffic,
                  onSelect: () => opts.onResetTraffic(sub),
                },
                {
                  id: `sub-delete-${sub.id}`,
                  label: t('common.delete'),
                  icon: <Trash size={14} />,
                  tone: 'danger',
                  separatorBefore: true,
                  onSelect: () => opts.onDelete(sub),
                },
              ]}
            />
          ) : null}
        </div>
      ),
    },
  );
  return cols;
}
