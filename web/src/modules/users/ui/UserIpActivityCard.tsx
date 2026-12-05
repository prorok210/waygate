import type { UserDetailDTO } from '@/api/types';
import { StatusBadge, getPillLabelClass } from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import { buildUserIpActivity } from '../model/ipActivity';

export interface UserIpActivityCardProps {
  user: UserDetailDTO;
}

export function UserIpActivityCard({ user }: UserIpActivityCardProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const entries = buildUserIpActivity(user, user.subscriptions);

  return (
    <section
      aria-label={t('users.detail.ipActivityAria')}
      data-testid="user-ip-activity-log"
      className="waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-col gap-0.5">
          <h2 className="type-heading text-fg">{t('users.detail.ipActivityTitle')}</h2>
          <p className="type-meta text-fg-muted">{t('users.detail.ipActivitySubtitle')}</p>
        </div>
        <StatusBadge
          tone={entries.length > 0 ? 'teal' : 'muted'}
          label={
            entries.length > 0
              ? t('users.detail.ipActivityCount', { count: entries.length })
              : t('users.offline')
          }
          size="sm"
        />
      </div>

      {entries.length === 0 ? (
        <div className="rounded-md border border-line-divider bg-input px-4 py-3">
          <p className="type-meta text-fg-muted">{t('users.detail.ipActivityEmpty')}</p>
        </div>
      ) : (
        <ul className="flex flex-col gap-2">
          {entries.map((entry) => (
            <li
              key={`${entry.ip}-${entry.subscriptionId ?? 'user'}`}
              data-testid="user-ip-activity-entry"
              className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line-divider bg-input px-3.5 py-2.5"
            >
              <div className="flex min-w-0 flex-wrap items-center gap-2">
                <span className="inline-flex items-center gap-1.5">
                  <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-series-teal" />
                  <span translate="no" className="type-mono-sm text-series-teal">
                    {entry.ip}
                  </span>
                </span>
                <span aria-hidden="true" className="type-meta text-fg-muted">
                  —
                </span>
                <span
                  translate="no"
                  className="waygate-pill mono inline-flex h-6 items-center rounded-full border border-accent-signal/30 bg-violet-tint px-2.5 text-[0.75rem] leading-none font-medium text-accent-signal"
                >
                  <span
                    className={getPillLabelClass(
                      entry.subscriptionName ?? t('users.detail.ipActivityUnattributed'),
                    )}
                  >
                    {entry.subscriptionName ?? t('users.detail.ipActivityUnattributed')}
                  </span>
                </span>
              </div>

              {entry.subscriptionStatus ? (
                <StatusBadge
                  variant={entry.subscriptionStatus}
                  label={statusLabel(entry.subscriptionStatus)}
                  size="sm"
                />
              ) : null}
            </li>
          ))}
        </ul>
      )}

      <p className="type-meta border-t border-line-divider pt-2.5 text-fg-muted">
        {t('users.detail.ipActivityHistoryNote')}
      </p>
    </section>
  );
}
