import type { UserDetailDTO } from '@/api/types';
import { useI18n } from '@/i18n';
import {
  QuotaDisplay,
  formatBytesGiBNumber,
  formatDateTimeUTC,
  formatLimitDisplay,
} from '@/modules/subscriptions';
import { buildUserIpActivity } from '../model/ipActivity';
import { UserIpActivityCell } from './UserIpActivityCell';

export interface UserOverviewCardProps {
  user: UserDetailDTO;
}

export function UserOverviewCard({ user }: UserOverviewCardProps) {
  const { t } = useI18n();
  const isUnlimited = user.total_traffic_limit_bytes <= 0;
  const ipEntries = buildUserIpActivity(user, user.subscriptions);

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <section
        aria-label={t('users.detail.identityAria')}
        className="waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-5"
      >
        <h2 className="type-heading text-fg">{t('users.detail.profileSummary')}</h2>
        <dl className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {user.display_name.trim() ? (
            <div className="rounded-md border border-line-divider bg-input p-3 sm:col-span-2">
              <dt className="type-meta text-fg-muted">{t('users.detail.displayName')}</dt>
              <dd className="type-body mt-1 text-fg">{user.display_name}</dd>
            </div>
          ) : null}
          <div className="rounded-md border border-line-divider bg-input p-3">
            <dt className="type-meta text-fg-muted">{t('users.detail.telegramId')}</dt>
            <dd translate="no" className="type-mono-sm mt-1 text-fg">
              {user.telegram_id || '—'}
            </dd>
          </div>
          <div className="rounded-md border border-line-divider bg-input p-3">
            <dt className="type-meta text-fg-muted">{t('users.columns.ipActivity')}</dt>
            <dd className="mt-1">
              <UserIpActivityCell entries={ipEntries} />
            </dd>
          </div>
          <div className="rounded-md border border-line-divider bg-input p-3 sm:col-span-2">
            <dt className="type-meta text-fg-muted">{t('users.detail.operatorNote')}</dt>
            <dd className="type-body mt-1 break-words text-fg">{user.note || '—'}</dd>
          </div>
          <div className="rounded-md border border-line-divider bg-input p-3">
            <dt className="type-meta text-fg-muted">{t('users.detail.created')}</dt>
            <dd className="type-mono-sm mt-1 text-fg-secondary">{formatDateTimeUTC(user.created_at)}</dd>
          </div>
          <div className="rounded-md border border-line-divider bg-input p-3">
            <dt className="type-meta text-fg-muted">{t('users.detail.updated')}</dt>
            <dd className="type-mono-sm mt-1 text-fg-secondary">{formatDateTimeUTC(user.updated_at)}</dd>
          </div>
        </dl>
      </section>

      <section
        aria-label={t('users.detail.quotaAria')}
        className="waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-5"
      >
        <div className="flex items-start justify-between gap-3">
          <div>
            <h2 className="type-heading text-fg">{t('users.detail.aggregateHeading')}</h2>
            <p className="type-meta mt-0.5 text-fg-muted">{t('users.detail.aggregateDesc')}</p>
          </div>
          <div className="rounded-md border border-line-hairline bg-input px-3 py-2 text-right">
            <span className="type-meta block text-fg-muted">{t('users.detail.activeSubscriptions')}</span>
            <span className="type-mono text-fg">
              {user.active_subscriptions_count} / {user.subscriptions_count}
            </span>
          </div>
        </div>

        <div className="flex flex-1 flex-col justify-center gap-3 rounded-md border border-line-divider bg-input p-4">
          <span className="type-meta text-fg-muted">{t('users.detail.totalTrafficUsed')}</span>
          {!isUnlimited ? (
            <div className="flex items-baseline gap-1.5">
              <span className="type-kpi text-fg">{formatBytesGiBNumber(user.total_traffic_used_bytes)}</span>
              <span className="type-kpi-unit text-fg-muted">
                / {formatLimitDisplay(user.total_traffic_limit_bytes, t('subscriptions.unlimited'))}
              </span>
            </div>
          ) : null}
          <QuotaDisplay
            usedBytes={user.total_traffic_used_bytes}
            limitBytes={user.total_traffic_limit_bytes}
          />
        </div>
      </section>
    </div>
  );
}
