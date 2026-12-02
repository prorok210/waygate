import { Fragment, useCallback, useRef } from 'react';
import { Link, useLocation } from 'react-router-dom';
import type { SSEConnectionState } from '@/api/sseClient';
import { cn } from '@/common/cn';
import { BrandMark, Chevron, Drawer, MoreVertical, PanelLeft } from '@/common/ui';
import { LangSwitcher, useI18n } from '@/i18n';
import { LiveStatusPill } from '@/modules/live';
import { useDrawerFocusRestore } from '../hooks/useDrawerFocusRestore';
import { useRouteCloseDrawer } from '../hooks/useRouteCloseDrawer';
import { MAIN_NAV_GROUPS, MOBILE_QUICK_IDS, NAV_ITEMS, isNavItemActive } from '../model/navConfig';
import { NavIcon } from './navIcons';

export interface FloatingIconRailProps {
  flyoutExpanded: boolean;
  onFlyoutExpandedChange: (expanded: boolean) => void;
  mobileDrawerOpen: boolean;
  onMobileDrawerOpenChange: (open: boolean) => void;
  mobileMenuButtonRef?: React.RefObject<HTMLButtonElement | null>;
  activeAlertsCount: number;
  sseState?: SSEConnectionState;
  ssePaused?: boolean;
  onTogglePauseSSE?: () => void;
  onReconnectSSE?: () => void;
}

export function FloatingIconRail({
  flyoutExpanded,
  onFlyoutExpandedChange,
  mobileDrawerOpen,
  onMobileDrawerOpenChange,
  mobileMenuButtonRef,
  activeAlertsCount,
  sseState = 'live',
  ssePaused,
  onTogglePauseSSE,
  onReconnectSSE,
}: FloatingIconRailProps) {
  const { pathname } = useLocation();
  const { t } = useI18n();
  const moreButtonRef = useRef<HTMLButtonElement | null>(null);
  const mobileDrawerAnchorRef = useRef<HTMLButtonElement | null>(null);
  const systemItems = NAV_ITEMS.filter((item) => item.group === 'system');
  const mobileQuickItems = NAV_ITEMS.filter((item) => MOBILE_QUICK_IDS.has(item.id));

  const closeMobileDrawer = useCallback(() => {
    onMobileDrawerOpenChange(false);
  }, [onMobileDrawerOpenChange]);

  useRouteCloseDrawer(pathname, closeMobileDrawer);
  useDrawerFocusRestore(mobileDrawerOpen, mobileDrawerAnchorRef, pathname, {
    fallbackRef: mobileMenuButtonRef,
    clearPrimaryOnClose: true,
  });

  return (
    <>
      {/* Desktop & Tablet floating left capsule rail */}
      <aside
        aria-label={t('nav.sidebarRail')}
        className={cn(
          'fixed top-3 bottom-3 left-3 z-30 hidden flex-col justify-between md:flex',
          'rounded-xl border border-line-hairline bg-rail py-3',
          'transition-[width] duration-200 ease-out',
          flyoutExpanded ? 'w-[220px] px-3 shadow-overlay' : 'w-16 items-center px-2',
        )}
      >
        <div
          className={cn(
            'flex min-h-0 flex-1 flex-col overflow-y-auto',
            flyoutExpanded ? 'w-full gap-2' : 'items-center gap-2.5',
          )}
        >
          {/* BrandMark home link */}
          <Link
            to="/"
            title={!flyoutExpanded ? t('common.brandName') : undefined}
            aria-label={t('common.brandName')}
            className={cn(
              'flex shrink-0 items-center rounded-md border border-line-hairline bg-elevated text-fg hover:border-accent-signal',
              'transition-[border-color,background-color] duration-150 ease-out',
              flyoutExpanded ? 'h-9 w-full justify-start gap-2.5 px-2.5' : 'h-10 w-10 justify-center p-0',
            )}
          >
            <BrandMark size={20} variant="gradient" />
            {flyoutExpanded ? (
              <span
                translate="no"
                className="font-display text-[1.125rem] leading-none font-bold tracking-[-0.03em] text-fg"
              >
                {t('common.brandName')}
              </span>
            ) : null}
          </Link>

          <nav
            aria-label={t('nav.primaryRailNavigation')}
            className={cn('flex flex-col', flyoutExpanded ? 'gap-1' : 'gap-2')}
          >
            {MAIN_NAV_GROUPS.map((group, groupIdx) => {
              const items = NAV_ITEMS.filter((i) => i.group === group.id);
              return (
                <Fragment key={group.id}>
                  {groupIdx > 0 ? (
                    <div className="my-0.5 h-px w-full bg-line-hairline" aria-hidden="true" />
                  ) : null}
                  {flyoutExpanded ? (
                    <span className="type-header px-2 pt-0.5 text-fg-muted">{t(group.labelKey)}</span>
                  ) : null}
                  <div className={cn('flex flex-col', flyoutExpanded ? 'gap-0.5' : 'items-center gap-1.5')}>
                    {items.map((item) => {
                      const active = isNavItemActive(item, pathname);
                      const label = t(item.labelKey);
                      const showAlertDot = item.id === 'alerts' && activeAlertsCount > 0;

                      return (
                        <Link
                          key={item.id}
                          to={item.to}
                          title={!flyoutExpanded ? label : undefined}
                          aria-label={label}
                          aria-current={active ? 'page' : undefined}
                          className={cn(
                            'relative flex items-center rounded-full transition-[background-color,color,border-color,box-shadow] duration-150 ease-out',
                            flyoutExpanded ? 'h-9 w-full gap-2.5 px-3' : 'h-10 w-10 justify-center',
                            active
                              ? 'waygate-cta-primary text-btn-primary-text'
                              : 'text-fg-secondary hover:bg-elevated hover:text-fg',
                          )}
                        >
                          <NavIcon id={item.iconId} size={18} className="shrink-0" />
                          {flyoutExpanded ? <span className="type-table truncate">{label}</span> : null}
                          {showAlertDot ? (
                            <span
                              data-testid="rail-alerts-dot"
                              aria-hidden="true"
                              className="absolute top-1.5 right-1.5 size-2 rounded-full bg-crit ring-2 ring-rail"
                            />
                          ) : null}
                        </Link>
                      );
                    })}
                  </div>
                </Fragment>
              );
            })}
          </nav>
        </div>

        {/* Bottom System capsule tray */}
        <nav
          aria-label={t('nav.systemNavigation')}
          className={cn(
            'mt-2 flex shrink-0 flex-col rounded-lg border border-line-divider bg-capsule p-1.5',
            flyoutExpanded ? 'w-full gap-0.5' : 'items-center gap-1.5',
          )}
        >
          {flyoutExpanded ? (
            <span className="type-header px-2 pt-0.5 text-fg-muted">{t('nav.system')}</span>
          ) : null}
          {systemItems.map((item) => {
            const active = isNavItemActive(item, pathname);
            const label = t(item.labelKey);
            return (
              <Link
                key={item.id}
                to={item.to}
                title={!flyoutExpanded ? label : undefined}
                aria-label={label}
                aria-current={active ? 'page' : undefined}
                className={cn(
                  'flex items-center rounded-full transition-[background-color,color,box-shadow] duration-150 ease-out',
                  flyoutExpanded ? 'h-9 w-full gap-2.5 px-3' : 'h-10 w-10 justify-center',
                  active
                    ? 'waygate-cta-primary text-btn-primary-text'
                    : 'text-fg-secondary hover:bg-elevated-hover hover:text-fg',
                )}
              >
                <NavIcon id={item.iconId} size={18} className="shrink-0" />
                {flyoutExpanded ? <span className="type-table truncate">{label}</span> : null}
              </Link>
            );
          })}
        </nav>

        {/* Explicit Expand / Collapse Sidebar toggle button */}
        <button
          type="button"
          aria-expanded={flyoutExpanded}
          aria-label={flyoutExpanded ? t('nav.collapseSidebar') : t('nav.expandSidebar')}
          title={flyoutExpanded ? t('nav.collapseSidebar') : t('nav.expandSidebar')}
          onClick={() => onFlyoutExpandedChange(!flyoutExpanded)}
          className={cn(
            'mt-2 flex h-9 shrink-0 items-center rounded-md border border-line-rim bg-elevated text-fg-secondary',
            'transition-[border-color,background-color,color] duration-150 ease-out',
            'hover:border-accent-signal hover:bg-elevated-hover hover:text-fg',
            'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring',
            flyoutExpanded ? 'w-full justify-between gap-2 px-3' : 'w-10 justify-center p-0',
          )}
        >
          <span className="inline-flex min-w-0 items-center gap-2">
            <PanelLeft size={16} className="shrink-0" />
            {flyoutExpanded ? <span className="type-meta truncate">{t('nav.collapseSidebar')}</span> : null}
          </span>
          {flyoutExpanded ? (
            <Chevron direction="left" size={14} className="shrink-0" />
          ) : (
            <Chevron direction="right" size={12} className="-ml-0.5 shrink-0" />
          )}
        </button>
      </aside>

      {/* Mobile slide-over nav drawer using common/ui Drawer (aria-modal="true", focus trap & restore) */}
      <Drawer
        open={mobileDrawerOpen}
        onOpenChange={onMobileDrawerOpenChange}
        side="left"
        width={320}
        title={t('nav.mobileNavigation')}
        subtitle={t('nav.mobileNavigationDesc')}
        ariaLabel={t('nav.mobileNavigation')}
        closeLabel={t('nav.closeMenu')}
        className="bg-rail md:hidden"
        footer={
          <div className="flex w-full flex-wrap items-center justify-between gap-2">
            <LiveStatusPill
              state={sseState}
              paused={ssePaused}
              onTogglePaused={onTogglePauseSSE}
              onReconnect={onReconnectSSE}
            />
            <LangSwitcher size="sm" />
          </div>
        }
      >
        <nav aria-label={t('nav.mobilePrimaryNavigation')} className="flex flex-col gap-4">
          {[
            ...MAIN_NAV_GROUPS,
            { id: 'system' as const, label: 'System', labelKey: 'nav.system' as const },
          ].map((group) => {
            const items = NAV_ITEMS.filter((i) => i.group === group.id);
            return (
              <div key={group.id} className="flex flex-col gap-1">
                <span className="type-header px-2 text-fg-muted">{t(group.labelKey)}</span>
                {items.map((item) => {
                  const active = isNavItemActive(item, pathname);
                  const label = t(item.labelKey);
                  const showAlertDot = item.id === 'alerts' && activeAlertsCount > 0;
                  return (
                    <Link
                      key={item.id}
                      to={item.to}
                      aria-current={active ? 'page' : undefined}
                      onClick={closeMobileDrawer}
                      className={cn(
                        'relative flex min-h-11 items-center gap-3 rounded-full px-3 text-[0.875rem] font-medium transition-[background-color,color] duration-150 ease-out',
                        active
                          ? 'waygate-cta-primary text-btn-primary-text'
                          : 'text-fg-secondary hover:bg-elevated hover:text-fg',
                      )}
                    >
                      <NavIcon id={item.iconId} size={20} />
                      <span>{label}</span>
                      {showAlertDot ? (
                        <span
                          data-testid="mobile-drawer-alerts-dot"
                          aria-hidden="true"
                          className="ml-auto size-2 rounded-full bg-crit ring-2 ring-rail"
                        />
                      ) : null}
                    </Link>
                  );
                })}
              </div>
            );
          })}
        </nav>
      </Drawer>

      {/* Mobile 5-slot bottom quick-triage pill bar (Overview / Nodes / Chains / Alerts / More) */}
      <nav
        aria-label={t('nav.mobileQuickNavigation')}
        className="fixed inset-x-3 bottom-2 z-30 grid grid-cols-5 items-center gap-1 rounded-full border border-line-rim bg-rail/95 px-2 py-1.5 pb-[max(6px,env(safe-area-inset-bottom))] backdrop-blur-md md:hidden"
      >
        {mobileQuickItems.map((item) => {
          const active = isNavItemActive(item, pathname);
          const label = item.shortLabelKey ? t(item.shortLabelKey) : t(item.labelKey);
          const showAlertDot = item.id === 'alerts' && activeAlertsCount > 0;
          return (
            <Link
              key={item.id}
              to={item.to}
              aria-current={active ? 'page' : undefined}
              className={cn(
                'relative flex min-h-11 min-w-11 flex-col items-center justify-center gap-0.5 rounded-full px-2 text-[0.6875rem] font-medium',
                active ? 'waygate-cta-primary text-btn-primary-text' : 'text-fg-secondary hover:text-fg',
              )}
            >
              <NavIcon id={item.iconId} size={18} />
              <span className="truncate">{label}</span>
              {showAlertDot ? (
                <span
                  data-testid="mobile-quick-alerts-dot"
                  aria-hidden="true"
                  className="absolute top-1.5 right-2 size-2 rounded-full bg-crit"
                />
              ) : null}
            </Link>
          );
        })}

        <button
          ref={moreButtonRef}
          type="button"
          aria-expanded={mobileDrawerOpen}
          aria-label={t('nav.more')}
          onClick={() => {
            mobileDrawerAnchorRef.current = moreButtonRef.current;
            onMobileDrawerOpenChange(true);
          }}
          className={cn(
            'relative flex min-h-11 min-w-11 flex-col items-center justify-center gap-0.5 rounded-full px-2 text-[0.6875rem] font-medium',
            mobileDrawerOpen
              ? 'waygate-pill-active border border-accent-signal/35 text-fg'
              : 'text-fg-secondary hover:text-fg',
          )}
        >
          <MoreVertical size={18} className="rotate-90" />
          <span className="truncate">{t('nav.more')}</span>
        </button>
      </nav>
    </>
  );
}
