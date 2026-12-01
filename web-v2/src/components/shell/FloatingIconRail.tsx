import { Fragment, useEffect, useRef } from 'react';
import { Dialog } from 'radix-ui';
import { Link, useLocation } from 'react-router-dom';
import { cn } from '../../lib/cn';
import { BrandLockupHorizontal, BrandMark } from '../icons';
import { CloseButton } from '../ui/Button';
import { MAIN_NAV_GROUPS, MOBILE_QUICK_IDS, NAV_ITEMS, isNavItemActive } from './navConfig';

export interface FloatingIconRailProps {
  flyoutExpanded: boolean;
  onFlyoutExpandedChange: (expanded: boolean) => void;
  mobileDrawerOpen: boolean;
  onMobileDrawerOpenChange: (open: boolean) => void;
  mobileMenuButtonRef?: React.RefObject<HTMLButtonElement | null>;
  activeAlertsCount: number;
}

export function FloatingIconRail({
  flyoutExpanded,
  onFlyoutExpandedChange,
  mobileDrawerOpen,
  onMobileDrawerOpenChange,
  mobileMenuButtonRef,
  activeAlertsCount,
}: FloatingIconRailProps) {
  const { pathname } = useLocation();
  const prevPathnameRef = useRef(pathname);
  const closedByNavigationRef = useRef(false);
  const systemItems = NAV_ITEMS.filter((item) => item.group === 'system');
  const mobileQuickItems = NAV_ITEMS.filter((item) => MOBILE_QUICK_IDS.has(item.id));

  useEffect(() => {
    if (prevPathnameRef.current !== pathname) {
      prevPathnameRef.current = pathname;
      closedByNavigationRef.current = true;
      onMobileDrawerOpenChange(false);
    }
  }, [pathname, onMobileDrawerOpenChange]);

  return (
    <>
      {/* Desktop & Tablet floating left capsule rail */}
      <aside
        aria-label="Sidebar rail"
        className={cn(
          'fixed top-3 bottom-3 left-3 z-30 hidden md:flex flex-col justify-between',
          'rounded-[20px] border border-white/8 bg-[#0E0E15] py-3',
          'transition-[width] duration-200 ease-out',
          flyoutExpanded ? 'w-[220px] px-3 shadow-[0_16px_40px_rgba(0,0,0,0.68)]' : 'w-16 items-center px-2',
        )}
      >
        <div className={cn('flex flex-col gap-2.5', flyoutExpanded ? 'w-full' : 'items-center')}>
          {/* BrandMark toggle for 220px flyout */}
          <button
            type="button"
            aria-expanded={flyoutExpanded}
            aria-label={flyoutExpanded ? 'Collapse navigation labels' : 'Expand navigation labels'}
            onClick={() => onFlyoutExpandedChange(!flyoutExpanded)}
            className={cn(
              'flex h-10 items-center rounded-[12px] border border-white/8 bg-[#171721] text-[#F8FAFC] hover:border-[#9D86FF]',
              'transition-[border-color,background-color] duration-150 ease-out',
              flyoutExpanded ? 'w-full justify-start gap-2.5 px-2.5' : 'w-10 justify-center p-0',
            )}
          >
            <BrandMark size={20} variant="gradient" />
            {flyoutExpanded ? (
              <span
                translate="no"
                className="font-display text-[1.125rem] font-bold leading-none tracking-[-0.03em] text-[#F8FAFC]"
              >
                waygate
              </span>
            ) : null}
          </button>

          <nav aria-label="Primary rail navigation" className="flex flex-col gap-2">
            {MAIN_NAV_GROUPS.map((group, groupIdx) => {
              const items = NAV_ITEMS.filter((i) => i.group === group.id);
              return (
                <Fragment key={group.id}>
                  {groupIdx > 0 ? <div className="my-0.5 h-px w-full bg-white/8" aria-hidden="true" /> : null}
                  {flyoutExpanded ? (
                    <span className="type-header px-2 pt-1 text-[#8B8FA3]">{group.label}</span>
                  ) : null}
                  <div className={cn('flex flex-col gap-1.5', flyoutExpanded ? '' : 'items-center')}>
                    {items.map((item) => {
                      const active = isNavItemActive(item, pathname);
                      const Icon = item.icon;
                      const showAlertDot = item.id === 'alerts' && activeAlertsCount > 0;

                      return (
                        <Link
                          key={item.id}
                          to={item.to}
                          title={!flyoutExpanded ? item.label : undefined}
                          aria-label={item.label}
                          aria-current={active ? 'page' : undefined}
                          className={cn(
                            'relative flex h-10 items-center rounded-full transition-[background-color,color,border-color,box-shadow] duration-150 ease-out',
                            flyoutExpanded ? 'w-full gap-3 px-3' : 'w-10 justify-center',
                            active
                              ? 'waygate-cta-primary text-white'
                              : 'text-[#A0A4B8] hover:bg-[#171721] hover:text-[#F8FAFC]',
                          )}
                        >
                          <Icon size={20} className="shrink-0" />
                          {flyoutExpanded ? <span className="type-table truncate">{item.label}</span> : null}
                          {showAlertDot ? (
                            <span
                              aria-hidden="true"
                              className="absolute top-1.5 right-1.5 size-2 rounded-full bg-[#F87171] ring-2 ring-[#0E0E15]"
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
          aria-label="System navigation"
          className={cn(
            'flex flex-col gap-1.5 rounded-[16px] border border-white/6 bg-[#13131D] p-1.5',
            flyoutExpanded ? 'w-full' : 'items-center',
          )}
        >
          {flyoutExpanded ? <span className="type-header px-2 pt-1 text-[#8B8FA3]">System</span> : null}
          {systemItems.map((item) => {
            const active = isNavItemActive(item, pathname);
            const Icon = item.icon;
            return (
              <Link
                key={item.id}
                to={item.to}
                title={!flyoutExpanded ? item.label : undefined}
                aria-label={item.label}
                aria-current={active ? 'page' : undefined}
                className={cn(
                  'flex h-10 items-center rounded-full transition-[background-color,color,box-shadow] duration-150 ease-out',
                  flyoutExpanded ? 'w-full gap-3 px-3' : 'w-10 justify-center',
                  active
                    ? 'waygate-cta-primary text-white'
                    : 'text-[#A0A4B8] hover:bg-[#1F1F2D] hover:text-[#F8FAFC]',
                )}
              >
                <Icon size={20} className="shrink-0" />
                {flyoutExpanded ? <span className="type-table truncate">{item.label}</span> : null}
              </Link>
            );
          })}
        </nav>
      </aside>

      {/* Mobile slide-over 280px nav drawer (Radix Dialog for focus entry, trap & restore) */}
      <Dialog.Root
        open={mobileDrawerOpen}
        onOpenChange={(next) => {
          if (next) {
            closedByNavigationRef.current = false;
          }
          onMobileDrawerOpenChange(next);
        }}
      >
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-40 bg-[rgba(4,4,8,0.72)] backdrop-blur-[2px] md:hidden" />
          <Dialog.Content
            aria-label="Mobile navigation"
            onCloseAutoFocus={(event) => {
              if (closedByNavigationRef.current) {
                closedByNavigationRef.current = false;
                return;
              }
              if (mobileMenuButtonRef?.current) {
                event.preventDefault();
                mobileMenuButtonRef.current.focus();
              }
            }}
            className="fixed inset-y-0 left-0 z-50 flex w-[280px] max-w-[85vw] flex-col justify-between overflow-y-auto overscroll-contain border-r border-white/14 bg-[#0E0E15] p-4 shadow-[0_16px_40px_rgba(0,0,0,0.68)] focus-visible:outline-none md:hidden"
          >
            <Dialog.Title className="sr-only">Mobile navigation</Dialog.Title>
            <Dialog.Description className="sr-only">Primary and system navigation links</Dialog.Description>
            <nav aria-label="Mobile primary navigation" className="flex flex-col gap-4">
              <div className="flex items-center justify-between gap-2">
                <BrandLockupHorizontal markSize={22} />
                <CloseButton
                  aria-label="Close navigation"
                  onClick={() => {
                    closedByNavigationRef.current = false;
                    onMobileDrawerOpenChange(false);
                  }}
                />
              </div>

              {[...MAIN_NAV_GROUPS, { id: 'system' as const, label: 'System' }].map((group) => {
                const items = NAV_ITEMS.filter((i) => i.group === group.id);
                return (
                  <div key={group.id} className="flex flex-col gap-1">
                    <span className="type-header px-2 text-[#8B8FA3]">{group.label}</span>
                    {items.map((item) => {
                      const active = isNavItemActive(item, pathname);
                      const Icon = item.icon;
                      const showAlertDot = item.id === 'alerts' && activeAlertsCount > 0;
                      return (
                        <Link
                          key={item.id}
                          to={item.to}
                          aria-current={active ? 'page' : undefined}
                          onClick={() => {
                            closedByNavigationRef.current = true;
                            onMobileDrawerOpenChange(false);
                          }}
                          className={cn(
                            'relative flex min-h-11 items-center gap-3 rounded-full px-3 text-[0.875rem] font-medium',
                            active
                              ? 'waygate-cta-primary text-white'
                              : 'text-[#A0A4B8] hover:bg-[#171721] hover:text-[#F8FAFC]',
                          )}
                        >
                          <Icon size={20} />
                          <span>{item.label}</span>
                          {showAlertDot ? (
                            <span
                              aria-hidden="true"
                              className="ml-auto size-2 rounded-full bg-[#F87171] ring-2 ring-[#0E0E15]"
                            />
                          ) : null}
                        </Link>
                      );
                    })}
                  </div>
                );
              })}
            </nav>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>

      {/* Mobile 4-item bottom quick-triage pill bar */}
      <nav
        aria-label="Mobile quick navigation"
        className="fixed inset-x-3 bottom-2 z-30 flex items-center justify-around rounded-full border border-white/12 bg-[#0E0E15]/95 px-2 py-1.5 pb-[max(6px,env(safe-area-inset-bottom))] backdrop-blur-md md:hidden"
      >
        {mobileQuickItems.map((item) => {
          const active = isNavItemActive(item, pathname);
          const Icon = item.icon;
          const showAlertDot = item.id === 'alerts' && activeAlertsCount > 0;
          return (
            <Link
              key={item.id}
              to={item.to}
              aria-current={active ? 'page' : undefined}
              className={cn(
                'relative flex min-h-11 min-w-11 flex-col items-center justify-center gap-0.5 rounded-full px-3 text-[0.6875rem] font-medium',
                active ? 'waygate-cta-primary text-white' : 'text-[#A0A4B8]',
              )}
            >
              <Icon size={18} />
              <span>{item.shortLabel ?? item.label}</span>
              {showAlertDot ? (
                <span
                  aria-hidden="true"
                  className="absolute top-1.5 right-2 size-2 rounded-full bg-[#F87171]"
                />
              ) : null}
            </Link>
          );
        })}
      </nav>
    </>
  );
}
