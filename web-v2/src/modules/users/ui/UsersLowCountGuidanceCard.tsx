import { Link } from 'react-router-dom';
import { Button, Plus } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface UsersLowCountGuidanceCardProps {
  totalUsers: number;
  activeUsers: number;
  totalSubscriptions: number;
  activeSubscriptions: number;
  onAddUser: () => void;
}

export function UsersLowCountGuidanceCard({
  totalUsers,
  activeUsers,
  totalSubscriptions,
  activeSubscriptions,
  onAddUser,
}: UsersLowCountGuidanceCardProps) {
  const { t } = useI18n();

  return (
    <section
      data-testid="users-low-count-guidance"
      aria-labelledby="users-guidance-heading"
      className="waygate-card flex flex-col justify-between gap-4 rounded-lg border border-line-hairline bg-surface p-5 md:flex-row md:items-center"
    >
      <div className="flex min-w-0 flex-col gap-1.5">
        <div className="flex flex-wrap items-center gap-2">
          <h2 id="users-guidance-heading" className="type-heading text-fg">
            {t('users.guidance.title')}
          </h2>
          <span className="type-mono-sm rounded-full border border-line-hairline bg-input px-2.5 py-0.5 text-fg-secondary">
            {t('users.guidance.summaryUsers', { total: totalUsers, active: activeUsers })} ·{' '}
            {t('users.guidance.summarySubs', { active: activeSubscriptions, total: totalSubscriptions })}
          </span>
        </div>
        <p className="type-body max-w-2xl text-fg-secondary">{t('users.guidance.description')}</p>
      </div>

      <div className="flex flex-wrap items-center gap-2 shrink-0">
        <Link
          to="/settings?tab=sub-page"
          className="waygate-touch-target inline-flex h-8 items-center rounded-full border border-line-hairline bg-input px-3 text-[0.75rem] font-medium text-fg-secondary hover:border-line-control hover:text-fg"
        >
          {t('users.guidance.configurePage')}
        </Link>
        <Link
          to="/subscriptions"
          className="waygate-touch-target inline-flex h-8 items-center rounded-full border border-line-hairline bg-input px-3 text-[0.75rem] font-medium text-fg-secondary hover:border-line-control hover:text-fg"
        >
          {t('users.guidance.viewAllSubs')}
        </Link>
        <Button variant="secondary" size="sm" leftIcon={<Plus size={14} />} onClick={onAddUser}>
          {t('users.addUser')}
        </Button>
      </div>
    </section>
  );
}
