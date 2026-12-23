import { useRef } from 'react';
import { Link } from '@tanstack/react-router';
import type { SSEConnectionState } from '@/api/sseClient';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { parseRouterTarget } from '@/common/router';
import { useTheme } from '@/common/theme';
import { Drawer, MoonIcon, MoreVertical, SunIcon } from '@/common/ui';
import { LangSwitcher, useI18n } from '@/i18n';
import { useDrawerFocusRestore } from '../hooks/useDrawerFocusRestore';
import { useRouteCloseDrawer } from '../hooks/useRouteCloseDrawer';
import {
  MAIN_NAV_GROUPS,
  MOBILE_QUICK_IDS,
  NAV_ITEMS,
  isNavItemActive,
  isNavItemVisible,
  shouldShowNavGroupHeader,
} from '../model/navConfig';
import { NavIcon } from './navIcons';
import { ShellLiveStatus } from './ShellLiveStatus';

export interface MobileNavBarsProps {
  adminRole?: Schemas['AdminRole'] | null;
  pathname: string;
  mobileDrawerOpen: boolean;
  onMobileDrawerOpenChange: (open: boolean) => void;
  onCloseMobileDrawer: () => void;
  mobileMenuButtonRef?: React.RefObject<HTMLButtonElement | null>;
  activeAlertsCount: number;
  formattedAlertCount: string;
  sseState: SSEConnectionState;
  ssePaused?: boolean;
  onTogglePauseSSE?: () => void;
  onReconnectSSE?: () => void;
}

export function MobileNavBars({
  adminRole,
  pathname,
  mobileDrawerOpen,
  onMobileDrawerOpenChange,
  onCloseMobileDrawer,
  mobileMenuButtonRef,
  activeAlertsCount,
  formattedAlertCount,
  sseState,
  ssePaused,
  onTogglePauseSSE,
  onReconnectSSE,
}: MobileNavBarsProps) {
  const { t } = useI18n();
  const { theme, toggleTheme } = useTheme();
  const moreButtonRef = useRef<HTMLButtonElement | null>(null);
  const mobileDrawerAnchorRef = useRef<HTMLButtonElement | null>(null);
  const mobileQuickItems = NAV_ITEMS.filter((item) => MOBILE_QUICK_IDS.has(item.id));

  useRouteCloseDrawer(pathname, onCloseMobileDrawer);
  useDrawerFocusRestore(mobileDrawerOpen, mobileDrawerAnchorRef, pathname, {
    fallbackRef: mobileMenuButtonRef,
    clearPrimaryOnClose: true,
  });

  return (
    <>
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
        className="bg-rail lg:hidden"
        footer={
          <div className="flex w-full flex-wrap items-center justify-between gap-2">
            <ShellLiveStatus
              state={sseState}
              paused={ssePaused}
              onTogglePaused={onTogglePauseSSE}
              onReconnect={onReconnectSSE}
              className="px-1"
            />
            <div className="flex items-center gap-2">
              <button
                type="button"
                data-testid="mobile-theme-toggle"
                onClick={toggleTheme}
                aria-pressed={theme === 'light'}
                aria-label={theme === 'light' ? t('nav.themeSwitchToDark') : t('nav.themeSwitchToLight')}
                className="waygate-touch-target grid size-9 shrink-0 place-items-center rounded-md border border-line-hairline bg-surface text-fg-secondary hover:bg-elevated hover:text-fg"
              >
                {theme === 'light' ? <MoonIcon size={16} /> : <SunIcon size={16} />}
              </button>
              <LangSwitcher size="sm" />
            </div>
          </div>
        }
      >
        <nav aria-label={t('nav.mobilePrimaryNavigation')} className="flex flex-col gap-4">
          {[
            ...MAIN_NAV_GROUPS,
            { id: 'system' as const, label: 'System', labelKey: 'nav.system' as const },
          ].map((group, groupIdx) => {
            const items = NAV_ITEMS.filter((i) => i.group === group.id && isNavItemVisible(i, adminRole));
            const showHeader = shouldShowNavGroupHeader(group, items);
            return (
              <div key={group.id} className="flex flex-col gap-1">
                {showHeader ? (
                  <span className="type-header px-2.5 text-fg-muted">{t(group.labelKey)}</span>
                ) : groupIdx > 0 ? (
                  <div aria-hidden="true" className="mx-2.5 mb-1 h-px bg-line-hairline" />
                ) : null}
                {items.map((item) => {
                  const active = isNavItemActive(item, pathname);
                  const label = t(item.labelKey);
                  const showAlertDot = item.id === 'alerts' && activeAlertsCount > 0;
                  return (
                    <Link
                      key={item.id}
                      {...parseRouterTarget(item.to)}
                      aria-current={active ? 'page' : undefined}
                      onClick={onCloseMobileDrawer}
                      className={cn(
                        'relative flex min-h-11 items-center gap-3 rounded-md border px-3 text-[0.875rem] font-medium transition-[background-color,border-color,color] duration-150 ease-out',
                        active
                          ? 'border-accent-signal/25 bg-accent-tint font-semibold text-fg'
                          : 'border-transparent text-fg-secondary hover:bg-elevated hover:text-fg',
                      )}
                    >
                      <NavIcon
                        id={item.iconId}
                        size={19}
                        className={cn('shrink-0', active ? 'text-accent-signal' : 'text-fg-secondary')}
                      />
                      <span className="min-w-0 flex-1 truncate">{label}</span>
                      {showAlertDot ? (
                        <span
                          data-testid="mobile-drawer-alerts-dot"
                          aria-hidden="true"
                          className="mono inline-flex h-5 min-w-5 shrink-0 items-center justify-center rounded-sm bg-crit-tint px-1.5 text-[0.6875rem] leading-none font-semibold text-crit"
                        >
                          {formattedAlertCount}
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

      {/* Mobile 5-slot docked bottom quick-triage bar (Overview / Nodes / Chains / Users / More) */}
      <nav
        aria-label={t('nav.mobileQuickNavigation')}
        className="fixed inset-x-0 bottom-0 z-30 grid grid-cols-5 items-center gap-1 border-t border-line-hairline bg-rail/95 px-2 py-1.5 pb-[max(6px,env(safe-area-inset-bottom))] backdrop-blur-md lg:hidden"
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
                'relative flex min-h-11 min-w-11 flex-col items-center justify-center gap-0.5 rounded-md px-1.5 text-[0.6875rem] font-medium transition-[background-color,color] duration-150 ease-out',
                active
                  ? 'bg-accent-tint font-semibold text-accent-signal'
                  : 'text-fg-secondary hover:text-fg',
              )}
            >
              <NavIcon id={item.iconId} size={18} />
              <span className="max-w-full truncate">{label}</span>
              {showAlertDot ? (
                <span
                  data-testid="mobile-quick-alerts-dot"
                  aria-hidden="true"
                  className="absolute top-1.5 right-2.5 size-1.5 rounded-full bg-crit ring-2 ring-rail"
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
            'relative flex min-h-11 min-w-11 flex-col items-center justify-center gap-0.5 rounded-md px-1.5 text-[0.6875rem] font-medium transition-[background-color,color] duration-150 ease-out',
            mobileDrawerOpen
              ? 'bg-accent-tint font-semibold text-accent-signal'
              : 'text-fg-secondary hover:text-fg',
          )}
        >
          <MoreVertical size={18} className="rotate-90" />
          <span className="max-w-full truncate">{t('nav.more')}</span>
        </button>
      </nav>
    </>
  );
}
