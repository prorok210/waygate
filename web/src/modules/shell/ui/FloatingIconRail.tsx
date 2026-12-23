import { Fragment, useCallback, useState } from 'react';
import { Link, useLocation } from '@tanstack/react-router';
import type { SSEConnectionState } from '@/api/sseClient';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { parseRouterTarget } from '@/common/router';
import { PanelLeft } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useSidebarExpanded } from '../hooks/useSidebarExpanded';
import {
  MAIN_NAV_GROUPS,
  NAV_ITEMS,
  isNavItemActive,
  isNavItemVisible,
  shouldShowNavGroupHeader,
} from '../model/navConfig';
import { MobileNavBars } from './MobileNavBars';
import { NavIcon } from './navIcons';

export interface FloatingIconRailProps {
  adminRole?: Schemas['AdminRole'] | null;
  defaultExpanded?: boolean;
  expanded?: boolean;
  onExpandedChange?: (expanded: boolean) => void;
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
  adminRole,
  defaultExpanded = true,
  expanded: controlledPinned,
  onExpandedChange,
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
  const internalSidebar = useSidebarExpanded(defaultExpanded);
  const pinned = controlledPinned ?? internalSidebar.expanded;

  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const visuallyExpanded = pinned || hovered || focused;

  const handleToggleSidebar = useCallback(
    (event: React.MouseEvent<HTMLButtonElement>) => {
      const nextPinned = !pinned;
      setHovered(false);
      setFocused(false);
      if (event.detail > 0) {
        event.currentTarget.blur();
      }
      if (onExpandedChange) {
        onExpandedChange(nextPinned);
      } else {
        internalSidebar.setExpanded(nextPinned);
      }
    },
    [pinned, onExpandedChange, internalSidebar],
  );

  const handleNavClick = useCallback(
    (event: React.MouseEvent<HTMLAnchorElement>) => {
      if (!pinned && event.detail > 0) {
        setHovered(false);
        setFocused(false);
        event.currentTarget.blur();
      }
    },
    [pinned],
  );

  const closeMobileDrawer = useCallback(() => {
    onMobileDrawerOpenChange(false);
  }, [onMobileDrawerOpenChange]);

  const systemItems = NAV_ITEMS.filter(
    (item) => item.group === 'system' && isNavItemVisible(item, adminRole),
  );
  const formattedAlertCount = activeAlertsCount > 99 ? '99+' : String(activeAlertsCount);
  const toggleLabel = pinned ? t('nav.collapseSidebar') : t('nav.expandSidebar');

  return (
    <>
      {/* Desktop sidebar slot (1024px+): docked 232px when pinned, 64px rail with smooth floating hover/focus auto-expand when unpinned */}
      <div className={cn('relative hidden shrink-0 lg:block', pinned ? 'w-[232px]' : 'w-16')}>
        <aside
          aria-label={t('nav.sidebarRail')}
          data-testid="sidebar-rail"
          data-expanded={visuallyExpanded ? 'true' : 'false'}
          data-pinned={pinned ? 'true' : 'false'}
          onMouseEnter={() => {
            if (!pinned) setHovered(true);
          }}
          onMouseLeave={() => {
            setHovered(false);
          }}
          onPointerLeave={() => {
            setHovered(false);
          }}
          onFocus={() => {
            if (!pinned) setFocused(true);
          }}
          onBlur={(event) => {
            if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
              setFocused(false);
            }
          }}
          onKeyDown={(event) => {
            if (event.key === 'Escape' && !pinned) {
              setHovered(false);
              setFocused(false);
            }
          }}
          className={cn(
            'flex h-[calc(100vh-3.5rem)] flex-col border-r bg-rail transition-[width,box-shadow,border-color] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
            pinned
              ? 'sticky top-14 w-[232px] border-line-hairline'
              : cn(
                  'fixed top-14 bottom-0 left-0 z-30',
                  visuallyExpanded ? 'w-[232px] border-line-rim shadow-overlay' : 'w-16 border-line-hairline',
                ),
          )}
        >
          {/* Primary navigation groups */}
          <div className="flex min-h-0 flex-1 flex-col overflow-x-hidden overflow-y-auto px-3 py-3">
            <nav aria-label={t('nav.primaryRailNavigation')} className="flex flex-col">
              {MAIN_NAV_GROUPS.map((group, groupIdx) => {
                const items = NAV_ITEMS.filter((i) => i.group === group.id);
                const showHeader = shouldShowNavGroupHeader(group, items);
                return (
                  <Fragment key={group.id}>
                    {showHeader ? (
                      <div
                        className={cn(
                          'flex h-5 items-center',
                          groupIdx > 0 ? 'mt-2.5' : 'mt-0',
                          visuallyExpanded ? 'px-2.5' : 'justify-center',
                        )}
                      >
                        {visuallyExpanded ? (
                          <span className="type-header whitespace-nowrap text-fg-muted">
                            {t(group.labelKey)}
                          </span>
                        ) : groupIdx > 0 ? (
                          <div aria-hidden="true" className="h-px w-6 bg-line-hairline" />
                        ) : null}
                      </div>
                    ) : groupIdx > 0 ? (
                      <div
                        aria-hidden="true"
                        className={cn(
                          'my-2 flex h-px items-center',
                          visuallyExpanded ? 'px-2.5' : 'justify-center',
                        )}
                      >
                        <div className={cn('h-px bg-line-hairline', visuallyExpanded ? 'w-full' : 'w-6')} />
                      </div>
                    ) : null}

                    <div className={cn('flex flex-col gap-0.5', showHeader && 'mt-0.5')}>
                      {items.map((item) => {
                        const active = isNavItemActive(item, pathname);
                        const label = t(item.labelKey);
                        const showAlertDot = item.id === 'alerts' && activeAlertsCount > 0;

                        return (
                          <Link
                            key={item.id}
                            {...parseRouterTarget(item.to)}
                            title={!visuallyExpanded ? label : undefined}
                            aria-label={visuallyExpanded && showAlertDot ? undefined : label}
                            aria-current={active ? 'page' : undefined}
                            onClick={handleNavClick}
                            className={cn(
                              'group relative flex h-9 items-center rounded-md transition-[background-color,box-shadow,color] duration-150 ease-out',
                              visuallyExpanded ? 'w-full pr-2.5' : 'w-10',
                              active
                                ? 'bg-accent-tint font-semibold text-fg ring-1 ring-accent-signal/25 ring-inset'
                                : 'text-fg-secondary hover:bg-elevated/70 hover:text-fg',
                            )}
                          >
                            <span className="relative grid h-9 w-10 shrink-0 place-items-center">
                              <NavIcon
                                id={item.iconId}
                                size={17}
                                className={cn(
                                  'shrink-0 transition-colors duration-150',
                                  active ? 'text-accent-signal' : 'text-fg-secondary group-hover:text-fg',
                                )}
                              />
                              {showAlertDot && !visuallyExpanded ? (
                                <span
                                  data-testid="rail-alerts-dot"
                                  aria-hidden="true"
                                  className="absolute top-2 right-2 size-1.5 rounded-full bg-crit ring-2 ring-rail"
                                />
                              ) : null}
                            </span>

                            {visuallyExpanded ? (
                              <>
                                <span className="type-table min-w-0 flex-1 truncate">{label}</span>
                                {showAlertDot ? (
                                  <span
                                    data-testid="rail-alerts-dot"
                                    aria-hidden="true"
                                    className="mono ml-2 inline-flex h-5 min-w-5 shrink-0 items-center justify-center rounded-sm bg-crit-tint px-1.5 text-[0.6875rem] leading-none font-semibold text-crit"
                                  >
                                    {formattedAlertCount}
                                  </span>
                                ) : null}
                              </>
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

          {/* Bottom System section separated by a single quiet hairline (no nested capsule box) */}
          <nav
            aria-label={t('nav.systemNavigation')}
            className="flex shrink-0 flex-col gap-0.5 border-t border-line-hairline px-3 py-2.5"
          >
            <div className={cn('flex h-5 items-center', visuallyExpanded ? 'px-2.5' : 'justify-center')}>
              {visuallyExpanded ? (
                <span className="type-header whitespace-nowrap text-fg-muted">{t('nav.system')}</span>
              ) : null}
            </div>
            {systemItems.map((item) => {
              const active = isNavItemActive(item, pathname);
              const label = t(item.labelKey);
              return (
                <Link
                  key={item.id}
                  {...parseRouterTarget(item.to)}
                  title={!visuallyExpanded ? label : undefined}
                  aria-label={label}
                  aria-current={active ? 'page' : undefined}
                  onClick={handleNavClick}
                  className={cn(
                    'group relative flex h-9 items-center rounded-md transition-[background-color,box-shadow,color] duration-150 ease-out',
                    visuallyExpanded ? 'w-full pr-2.5' : 'w-10',
                    active
                      ? 'bg-accent-tint font-semibold text-fg ring-1 ring-accent-signal/25 ring-inset'
                      : 'text-fg-secondary hover:bg-elevated/70 hover:text-fg',
                  )}
                >
                  <span className="grid h-9 w-10 shrink-0 place-items-center">
                    <NavIcon
                      id={item.iconId}
                      size={17}
                      className={cn(
                        'shrink-0 transition-colors duration-150',
                        active ? 'text-accent-signal' : 'text-fg-secondary group-hover:text-fg',
                      )}
                    />
                  </span>
                  {visuallyExpanded ? (
                    <span className="type-table min-w-0 flex-1 truncate">{label}</span>
                  ) : null}
                </Link>
              );
            })}
          </nav>

          {/* Persistent pin / collapse toggle — stays mounted on the exact same x=32px icon axis across all states */}
          <div className="shrink-0 border-t border-line-hairline px-3 py-2">
            <button
              type="button"
              data-testid="sidebar-toggle"
              aria-expanded={pinned}
              aria-label={visuallyExpanded ? undefined : toggleLabel}
              title={toggleLabel}
              onClick={handleToggleSidebar}
              className={cn(
                'flex h-8 items-center rounded-md text-fg-secondary transition-[background-color,color] duration-150 ease-out hover:bg-elevated hover:text-fg',
                visuallyExpanded ? 'w-full pr-2.5' : 'w-10',
              )}
            >
              <span className="grid h-8 w-10 shrink-0 place-items-center">
                <PanelLeft size={16} />
              </span>
              {visuallyExpanded ? (
                <span className="type-meta min-w-0 flex-1 truncate text-left">{toggleLabel}</span>
              ) : null}
            </button>
          </div>
        </aside>
      </div>

      <MobileNavBars
        adminRole={adminRole}
        pathname={pathname}
        mobileDrawerOpen={mobileDrawerOpen}
        onMobileDrawerOpenChange={onMobileDrawerOpenChange}
        onCloseMobileDrawer={closeMobileDrawer}
        mobileMenuButtonRef={mobileMenuButtonRef}
        activeAlertsCount={activeAlertsCount}
        formattedAlertCount={formattedAlertCount}
        sseState={sseState}
        ssePaused={ssePaused}
        onTogglePauseSSE={onTogglePauseSSE}
        onReconnectSSE={onReconnectSSE}
      />
    </>
  );
}
