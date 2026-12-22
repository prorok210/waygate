import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Pill, StatusBadge } from '@/common/ui';
import { useI18n, usePlural } from '@/i18n';
import { QuotaDisplay, formatDateTimeUTC } from '@/modules/subscriptions';
import { buildUserIpActivity } from '../model/ipActivity';
import { UserIpActivityEntryItem } from './UserIpActivityEntryItem';

export interface UserOverviewCardProps {
  user: Schemas['UserDetailDTO'];
}

export function UserOverviewCard({ user }: UserOverviewCardProps) {
  const { t } = useI18n();
  const plural = usePlural();
  const usedBytes = user.total_traffic_used_bytes ?? 0;
  const limitBytes = user.total_traffic_limit_bytes ?? 0;
  const displayName = (user.display_name ?? '').trim();
  const telegramId = (user.telegram_id ?? '').trim();
  const note = (user.note ?? '').trim();
  const ipEntries = buildUserIpActivity(user, user.subscriptions ?? []);

  return (
    <section
      aria-label={t('users.detail.summaryAria')}
      data-testid="user-detail-summary"
      className="waygate-card overflow-hidden rounded-lg border border-line-hairline bg-surface"
    >
      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3">
        {/* 1. Profile & Metadata */}
        <div className="flex min-w-0 flex-col gap-2.5 border-b border-line-divider px-5 py-4 md:border-r lg:border-b-0">
          <span className="type-header text-fg-muted">{t('users.detail.profileSummary')}</span>

          <dl className="m-0 grid grid-cols-[auto_minmax(0,1fr)] items-baseline gap-x-3 gap-y-1.5">
            {displayName ? (
              <>
                <dt className="type-meta text-fg-muted">{t('users.detail.displayName')}</dt>
                <dd className="type-table m-0 min-w-0 truncate text-fg" title={displayName}>
                  {displayName}
                </dd>
              </>
            ) : null}

            {telegramId ? (
              <>
                <dt className="type-meta text-fg-muted">{t('users.detail.telegramId')}</dt>
                <dd translate="no" className="type-mono-sm m-0 min-w-0 truncate text-fg" title={telegramId}>
                  {telegramId}
                </dd>
              </>
            ) : null}

            <dt className="type-meta text-fg-muted">{t('users.detail.created')}</dt>
            <dd className="type-mono-sm m-0 min-w-0 truncate text-fg-secondary">
              {formatDateTimeUTC(user.created_at)}
            </dd>

            <dt className="type-meta text-fg-muted">{t('users.detail.updated')}</dt>
            <dd className="type-mono-sm m-0 min-w-0 truncate text-fg-secondary">
              {formatDateTimeUTC(user.updated_at)}
            </dd>

            {note ? (
              <>
                <dt className="type-meta text-fg-muted">{t('users.detail.operatorNote')}</dt>
                <dd className="type-meta m-0 min-w-0 break-words text-fg-secondary">{note}</dd>
              </>
            ) : null}
          </dl>
        </div>

        {/* 2. Aggregate Traffic & Subscriptions */}
        <div className="flex min-w-0 flex-col gap-3 border-b border-line-divider px-5 py-4 lg:border-r lg:border-b-0">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="type-header text-fg-muted">{t('users.detail.aggregateHeading')}</span>
            <Pill size="sm" className="mono bg-capsule px-2 text-fg-secondary">
              {plural(
                user.active_subscriptions_count,
                {
                  one: t('users.activeSubsRatioOne'),
                  few: t('users.activeSubsRatioFew'),
                  many: t('users.activeSubsRatio'),
                  other: t('users.activeSubsRatio'),
                },
                { active: user.active_subscriptions_count, total: user.subscriptions_count },
              )}
            </Pill>
          </div>

          <div className="flex flex-col gap-1.5">
            <span className="type-meta text-fg-muted">{t('users.detail.totalTrafficUsed')}</span>
            <QuotaDisplay usedBytes={usedBytes} limitBytes={limitBytes} />
          </div>
        </div>

        {/* 3. Active IP Activity */}
        <div
          aria-label={t('users.detail.ipActivityAria')}
          data-testid="user-ip-activity-log"
          className="flex min-w-0 flex-col gap-2.5 px-5 py-4 md:col-span-2 lg:col-span-1"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="type-header text-fg-muted">{t('users.columns.ipActivity')}</span>
            <StatusBadge
              tone={ipEntries.length > 0 ? 'teal' : 'muted'}
              label={
                ipEntries.length > 0
                  ? plural(ipEntries.length, {
                      one: t('users.detail.ipActivityCountOne'),
                      few: t('users.detail.ipActivityCountFew'),
                      many: t('users.detail.ipActivityCount'),
                      other: t('users.detail.ipActivityCount'),
                    })
                  : t('users.offline')
              }
              size="sm"
            />
          </div>

          {ipEntries.length === 0 ? (
            <p className="type-meta text-fg-muted">{t('users.detail.ipActivityEmpty')}</p>
          ) : (
            <ul
              tabIndex={ipEntries.length > 3 ? 0 : undefined}
              aria-label={ipEntries.length > 3 ? t('users.detail.ipActivityAria') : undefined}
              className={cn(
                'flex flex-col gap-1.5',
                ipEntries.length > 3 &&
                  'max-h-[140px] overflow-y-auto rounded-sm pr-0.5 focus-visible:outline-2 focus-visible:outline-focus-ring',
              )}
            >
              {ipEntries.map((entry) => (
                <UserIpActivityEntryItem
                  key={`${entry.ip}-${entry.subscriptionId ?? 'user'}`}
                  entry={entry}
                  layout="inline"
                  testId="user-ip-activity-entry"
                />
              ))}
            </ul>
          )}
        </div>
      </div>
    </section>
  );
}
