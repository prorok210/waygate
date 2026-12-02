import { Fragment, useCallback, useRef, useState } from 'react';
import { Link, useLocation } from '@tanstack/react-router';
import type { SSEConnectionState } from '@/api/sseClient';
import { cn } from '@/common/cn';
import { parseRouterTarget } from '@/common/router';
import { BrandMark, Drawer, MoreVertical } from '@/common/ui';
import { LangSwitcher, useI18n } from '@/i18n';
import { LiveStatusPill } from '@/modules/live';
import { useDrawerFocusRestore } from '../hooks/useDrawerFocusRestore';
import { useRouteCloseDrawer } from '../hooks/useRouteCloseDrawer';
import { MAIN_NAV_GROUPS, MOBILE_QUICK_IDS, NAV_ITEMS, isNavItemActive } from '../model/navConfig';
import { NavIcon } from './navIcons';

export interface FloatingIconRailProps {
  defaultExpanded?: boolean;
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
  defaultExpanded = false,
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
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const expanded = defaultExpanded || hovered || focused;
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

  const collapseFocusOnPointerClick = (event: React.MouseEvent<HTMLAnchorElement>) => {
    if (event.detail > 0) {
      setFocused(false);
    }
  };

  return (
    <>
      {/* Desktop & Tablet floating left capsule rail (auto-expands horizontally on hover/focus as overlay without vertical shift) */}
      <aside
        aria-label={t('nav.sidebarRail')}
        data-testid="sidebar-rail"
        data-expanded={expanded ? 'true' : 'false'}
        onMouseEnter={() => setHovered(true)}
        onMouseLeave={() => setHovered(false)}
        onFocus={() => setFocused(true)}
        onBlur={(event) => {
          if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
            setFocused(false);
          }
        }}
        onKeyDown={(event) => {
          if (event.key === 'Escape') {
            setHovered(false);
            setFocused(false);
          }
        }}
        className={cn(
          'fixed top-3 bottom-3 left-3 z-40 hidden flex-col justify-between overflow-hidden md:flex',
          'rounded-xl border bg-rail py-3',
          'transition-[width,box-shadow,border-color] duration-200 ease-out',
          expanded
            ? 'w-[220px] border-line-rim px-3 shadow-overlay'
            : 'w-16 items-center border-line-hairline px-2',
        )}
      >
        <div className="flex min-h-0 w-full flex-1 flex-col gap-2 overflow-x-hidden overflow-y-auto">
          {/* BrandMark home link */}
          <Link
            to="/"
            title={!expanded ? t('common.brandName') : undefined}
            aria-label={t('common.brandName')}
            onClick={collapseFocusOnPointerClick}
            className={cn(
              'flex h-10 shrink-0 items-center overflow-hidden rounded-md border border-line-hairline bg-elevated text-fg hover:border-accent-signal',
              'transition-[border-color,background-color] duration-150 ease-out',
              expanded ? 'w-full justify-start gap-2.5 px-2.5' : 'mx-auto w-10 justify-center p-0',
            )}
          >
            <BrandMark size={20} variant="gradient" className="shrink-0" />
            {expanded ? (
              <span
                translate="no"
                className="font-display text-[1.125rem] leading-none font-bold tracking-[-0.03em] whitespace-nowrap text-fg"
              >
                {t('common.brandName')}
              </span>
            ) : null}
          </Link>

          <nav aria-label={t('nav.primaryRailNavigation')} className="flex w-full flex-col gap-1">
            {MAIN_NAV_GROUPS.map((group, groupIdx) => {
              const items = NAV_ITEMS.filter((i) => i.group === group.id);
              return (
                <Fragment key={group.id}>
                  {groupIdx > 0 ? (
                    <div className="my-0.5 h-px w-full bg-line-hairline" aria-hidden="true" />
                  ) : null}
                  {expanded ? (
                    <span className="type-header flex h-4 shrink-0 items-center px-2 whitespace-nowrap text-fg-muted">
                      {t(group.labelKey)}
                    </span>
                  ) : (
                    <span aria-hidden="true" className="block h-4 shrink-0" />
                  )}
                  <div className={cn('flex flex-col gap-1', !expanded && 'items-center')}>
                    {items.map((item) => {
                      const active = isNavItemActive(item, pathname);
                      const label = t(item.labelKey);
                      const showAlertDot = item.id === 'alerts' && activeAlertsCount > 0;

                      return (
                        <Link
                          key={item.id}
                          {...parseRouterTarget(item.to)}
                          title={!expanded ? label : undefined}
                          aria-label={label}
                          aria-current={active ? 'page' : undefined}
                          onClick={collapseFocusOnPointerClick}
                          className={cn(
                            'relative flex h-9 items-center rounded-full transition-[background-color,color,border-color,box-shadow] duration-150 ease-out',
                            expanded ? 'w-full gap-2.5 px-3' : 'w-10 justify-center',
                            active
                              ? 'waygate-cta-primary text-btn-primary-text'
                              : 'text-fg-secondary hover:bg-elevated hover:text-fg',
                          )}
                        >
                          <NavIcon id={item.iconId} size={18} className="shrink-0" />
                          {expanded ? (
                            <span className="type-table truncate whitespace-nowrap">{label}</span>
                          ) : null}
                          {showAlertDot ? (
                            expanded ? (
                              <span
                                data-testid="rail-alerts-dot"
                                aria-hidden="true"
                                className={cn(
                                  'type-mono-sm ml-auto inline-flex h-5 min-w-5 shrink-0 items-center justify-center rounded-full px-1.5 text-[0.6875rem] leading-none font-semibold',
                                  active
                                    ? 'bg-btn-primary-text text-accent-action'
                                    : 'bg-danger text-btn-primary-text',
                                )}
                              >
                                {activeAlertsCount > 99 ? '99+' : activeAlertsCount}
                              </span>
                            ) : (
                              <span
                                data-testid="rail-alerts-dot"
                                aria-hidden="true"
                                className={cn(
                                  'absolute top-2 right-2 size-1.5 rounded-full ring-2',
                                  active ? 'bg-btn-primary-text ring-accent-action' : 'bg-danger ring-rail',
                                )}
                              />
                            )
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
            'mt-2 flex w-full shrink-0 flex-col gap-1 rounded-lg border border-line-divider bg-capsule p-1.5',
            !expanded && 'items-center',
          )}
        >
          {expanded ? (
            <span className="type-header flex h-4 shrink-0 items-center px-2 whitespace-nowrap text-fg-muted">
              {t('nav.system')}
            </span>
          ) : (
            <span aria-hidden="true" className="block h-4 shrink-0" />
          )}
          {systemItems.map((item) => {
            const active = isNavItemActive(item, pathname);
            const label = t(item.labelKey);
            return (
              <Link
                key={item.id}
                {...parseRouterTarget(item.to)}
                title={!expanded ? label : undefined}
                aria-label={label}
                aria-current={active ? 'page' : undefined}
                onClick={collapseFocusOnPointerClick}
                className={cn(
                  'flex h-9 items-center rounded-full transition-[background-color,color,box-shadow] duration-150 ease-out',
                  expanded ? 'w-full gap-2.5 px-3' : 'w-10 justify-center',
                  active
                    ? 'waygate-cta-primary text-btn-primary-text'
                    : 'text-fg-secondary hover:bg-elevated-hover hover:text-fg',
                )}
              >
                <NavIcon id={item.iconId} size={18} className="shrink-0" />
                {expanded ? <span className="type-table truncate whitespace-nowrap">{label}</span> : null}
              </Link>
            );
          })}
        </nav>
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
                      {...parseRouterTarget(item.to)}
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
                          className={cn(
                            'type-mono-sm ml-auto inline-flex h-5 min-w-5 items-center justify-center rounded-full px-1.5 text-[0.6875rem] leading-none font-semibold',
                            active
                              ? 'bg-btn-primary-text text-accent-action'
                              : 'bg-danger text-btn-primary-text',
                          )}
                        >
                          {activeAlertsCount > 99 ? '99+' : activeAlertsCount}
                        </span>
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
              {...parseRouterTarget(item.to)}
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
                  className={cn(
                    'absolute top-1.5 right-2 size-1.5 rounded-full ring-2',
                    active ? 'bg-btn-primary-text ring-accent-action' : 'bg-danger ring-rail',
                  )}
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
