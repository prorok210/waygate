import { Fragment, useCallback, useRef, useState } from 'react';
import { Link, useLocation } from '@tanstack/react-router';
import type { SSEConnectionState } from '@/api/sseClient';
import { cn } from '@/common/cn';
import { parseRouterTarget } from '@/common/router';
import { Drawer, MoreVertical, Pill } from '@/common/ui';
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
      setHovered(false);
      setFocused(false);
    }
  };

  return (
    <>
      {/* Desktop & Tablet floating left capsule rail below TopPillNavBar (expands on hover/focus as GPU-composited overlay without shifting header, main, or icon axis) */}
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
          'fixed top-[84px] bottom-3 left-3 z-40 hidden md:top-[5.25rem] md:flex',
          expanded ? 'w-[220px]' : 'w-16',
        )}
      >
        <div className="pointer-events-none relative flex h-full w-[220px] shrink-0">
          {/* Soft elevation shadow (unclipped, fades in smoothly on expand) */}
          <div
            aria-hidden="true"
            className={cn(
              'pointer-events-none absolute inset-0 rounded-xl shadow-overlay transition-opacity duration-200 ease-out',
              expanded ? 'opacity-100' : 'opacity-0',
            )}
          />
          {/* GPU-clipped 220px solid rail surface (stays opaque throughout expand & collapse) */}
          <div
            aria-hidden="true"
            data-expanded={expanded ? 'true' : 'false'}
            className={cn(
              'waygate-rail-clip pointer-events-none absolute inset-0 rounded-xl border bg-rail transition-colors duration-200',
              expanded ? 'border-line-rim' : 'border-line-hairline',
            )}
          />
          {/* Crisp 64px collapsed border frame (completes right edge cleanly once collapsed) */}
          <div
            aria-hidden="true"
            className={cn(
              'pointer-events-none absolute inset-y-0 left-0 w-16 rounded-xl border border-line-hairline transition-opacity ease-out',
              expanded ? 'opacity-0 duration-75' : 'opacity-100 delay-100 duration-150',
            )}
          />

          {/* GPU-clipped navigation content — pointer events strictly clipped to visible capsule */}
          <div
            data-expanded={expanded ? 'true' : 'false'}
            className="waygate-rail-clip pointer-events-auto relative z-10 flex h-full w-full flex-col justify-between py-3"
          >
            <div className="flex min-h-0 w-full flex-1 flex-col gap-2 overflow-x-hidden overflow-y-auto px-3">
              <nav aria-label={t('nav.primaryRailNavigation')} className="flex w-full flex-col gap-1">
                {MAIN_NAV_GROUPS.map((group, groupIdx) => {
                  const items = NAV_ITEMS.filter((i) => i.group === group.id);
                  return (
                    <Fragment key={group.id}>
                      {groupIdx > 0 ? (
                        <div
                          aria-hidden="true"
                          className={cn(
                            'my-0.5 h-px w-full origin-left bg-line-hairline transition-transform duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
                            expanded ? 'scale-x-100' : 'scale-x-[0.204]',
                          )}
                        />
                      ) : null}
                      <span
                        aria-hidden={!expanded}
                        className={cn(
                          'type-header flex h-4 shrink-0 items-center px-2.5 whitespace-nowrap text-fg-muted transition-[opacity,transform] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
                          expanded
                            ? 'translate-x-0 opacity-100 delay-50'
                            : 'pointer-events-none -translate-x-1.5 opacity-0',
                        )}
                      >
                        {t(group.labelKey)}
                      </span>
                      <div className="flex flex-col gap-1">
                        {items.map((item) => {
                          const active = isNavItemActive(item, pathname);
                          const label = t(item.labelKey);
                          const showAlertDot = item.id === 'alerts' && activeAlertsCount > 0;

                          return (
                            <div key={item.id} className="relative">
                              <Link
                                {...parseRouterTarget(item.to)}
                                title={!expanded ? label : undefined}
                                aria-label={label}
                                aria-current={active ? 'page' : undefined}
                                onClick={collapseFocusOnPointerClick}
                                className={cn(
                                  'peer relative z-10 flex h-9 items-center rounded-full transition-colors duration-150 ease-out',
                                  expanded ? 'w-full pr-2.5' : 'w-10',
                                  active ? 'text-btn-primary-text' : 'text-fg-secondary hover:text-fg',
                                )}
                              >
                                <span className="relative z-10 grid h-9 w-10 shrink-0 place-items-center">
                                  <NavIcon id={item.iconId} size={18} className="shrink-0" />
                                  {showAlertDot && !expanded ? (
                                    <span
                                      data-testid="rail-alerts-dot"
                                      aria-hidden="true"
                                      className={cn(
                                        'absolute top-2 right-2 size-1.5 rounded-full ring-2',
                                        active
                                          ? 'bg-btn-primary-text ring-accent-action'
                                          : 'bg-danger ring-rail',
                                      )}
                                    />
                                  ) : null}
                                </span>
                                <span
                                  aria-hidden={!expanded}
                                  className={cn(
                                    'type-table relative z-10 ml-1 truncate whitespace-nowrap transition-[opacity,transform] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
                                    expanded
                                      ? 'translate-x-0 opacity-100 delay-50'
                                      : 'pointer-events-none -translate-x-1.5 opacity-0',
                                  )}
                                >
                                  {label}
                                </span>
                                {showAlertDot && expanded ? (
                                  <Pill
                                    size="xs"
                                    data-testid="rail-alerts-dot"
                                    aria-hidden="true"
                                    className={cn(
                                      'mono relative z-10 ml-auto min-w-5 justify-center border-0 px-1.5 font-semibold',
                                      active
                                        ? 'bg-btn-primary-text text-accent-action'
                                        : 'bg-danger text-btn-primary-text',
                                    )}
                                  >
                                    {activeAlertsCount > 99 ? '99+' : activeAlertsCount}
                                  </Pill>
                                ) : null}
                              </Link>
                              <span
                                aria-hidden="true"
                                data-expanded={expanded ? 'true' : 'false'}
                                className={cn(
                                  'waygate-rail-pill-clip pointer-events-none absolute inset-0 z-0 rounded-full',
                                  active ? 'waygate-cta-primary' : 'peer-hover:bg-elevated',
                                )}
                              />
                            </div>
                          );
                        })}
                      </div>
                    </Fragment>
                  );
                })}
              </nav>
            </div>

            {/* Bottom System capsule tray — icons share the exact x=32px vertical axis */}
            <nav
              aria-label={t('nav.systemNavigation')}
              className="relative mx-2 mt-2 flex shrink-0 flex-col gap-1 p-1"
            >
              <div
                aria-hidden="true"
                data-expanded={expanded ? 'true' : 'false'}
                className="waygate-rail-capsule-clip pointer-events-none absolute inset-0 rounded-lg border border-line-divider bg-capsule"
              />
              <div
                aria-hidden="true"
                className={cn(
                  'pointer-events-none absolute inset-y-0 left-0 w-12 rounded-lg border border-line-divider transition-opacity ease-out',
                  expanded ? 'opacity-0 duration-75' : 'opacity-100 delay-100 duration-150',
                )}
              />
              <span
                aria-hidden={!expanded}
                className={cn(
                  'type-header relative z-10 flex h-4 shrink-0 items-center px-2.5 whitespace-nowrap text-fg-muted transition-[opacity,transform] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
                  expanded
                    ? 'translate-x-0 opacity-100 delay-50'
                    : 'pointer-events-none -translate-x-1.5 opacity-0',
                )}
              >
                {t('nav.system')}
              </span>
              {systemItems.map((item) => {
                const active = isNavItemActive(item, pathname);
                const label = t(item.labelKey);
                return (
                  <div key={item.id} className="relative z-10">
                    <Link
                      {...parseRouterTarget(item.to)}
                      title={!expanded ? label : undefined}
                      aria-label={label}
                      aria-current={active ? 'page' : undefined}
                      onClick={collapseFocusOnPointerClick}
                      className={cn(
                        'peer relative z-10 flex h-9 items-center rounded-full transition-colors duration-150 ease-out',
                        expanded ? 'w-full pr-2.5' : 'w-10',
                        active ? 'text-btn-primary-text' : 'text-fg-secondary hover:text-fg',
                      )}
                    >
                      <span className="relative z-10 grid h-9 w-10 shrink-0 place-items-center">
                        <NavIcon id={item.iconId} size={18} className="shrink-0" />
                      </span>
                      <span
                        aria-hidden={!expanded}
                        className={cn(
                          'type-table relative z-10 ml-1 truncate whitespace-nowrap transition-[opacity,transform] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
                          expanded
                            ? 'translate-x-0 opacity-100 delay-50'
                            : 'pointer-events-none -translate-x-1.5 opacity-0',
                        )}
                      >
                        {label}
                      </span>
                    </Link>
                    <span
                      aria-hidden="true"
                      data-expanded={expanded ? 'true' : 'false'}
                      className={cn(
                        'waygate-rail-pill-clip pointer-events-none absolute inset-0 z-0 rounded-full',
                        active ? 'waygate-cta-primary' : 'peer-hover:bg-elevated-hover',
                      )}
                    />
                  </div>
                );
              })}
            </nav>
          </div>
        </div>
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
                        <Pill
                          size="xs"
                          data-testid="mobile-drawer-alerts-dot"
                          aria-hidden="true"
                          className={cn(
                            'mono ml-auto min-w-5 justify-center border-0 px-1.5 font-semibold',
                            active
                              ? 'bg-btn-primary-text text-accent-action'
                              : 'bg-danger text-btn-primary-text',
                          )}
                        >
                          {activeAlertsCount > 99 ? '99+' : activeAlertsCount}
                        </Pill>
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
