import { Link, useLocation } from '@tanstack/react-router';
import { StatusBadge, SubHeaderStrip } from '@/common/ui';
import { useI18n } from '@/i18n';

export function NotFoundPage() {
  const { pathname } = useLocation();
  const { t } = useI18n();

  return (
    <div className="flex flex-col gap-6">
      <SubHeaderStrip
        breadcrumbs={[{ label: t('nav.overview'), to: '/' }, { label: t('nav.notFoundBreadcrumb') }]}
        title={t('nav.notFoundTitle')}
        freshness="HTTP 404"
      />
      <section
        aria-labelledby="not-found-title"
        className="waygate-card flex max-w-[560px] flex-col gap-4 rounded-xl border border-line-hairline bg-surface p-6 sm:p-8"
      >
        <div className="flex items-center gap-2.5">
          <StatusBadge variant="unknown" label={t('nav.notFoundBadge')} />
        </div>
        <h2 id="not-found-title" className="type-display text-fg">
          {t('nav.notFoundHeading')}
        </h2>
        <p className="type-body text-fg-secondary">
          {t('nav.notFoundBodyPrefix')}{' '}
          <code translate="no" className="mono text-fg">
            {pathname}
          </code>
          {t('nav.notFoundBodySuffix')} <kbd className="type-mono-sm">⌘K</kbd> {t('nav.notFoundBodyTail')}
        </p>
        <div>
          <Link
            to="/"
            className="waygate-cta-primary waygate-touch-target inline-flex h-10 items-center rounded-full px-4 text-[0.8125rem] font-semibold"
          >
            {t('nav.notFoundBackToOverview')}
          </Link>
        </div>
      </section>
    </div>
  );
}
