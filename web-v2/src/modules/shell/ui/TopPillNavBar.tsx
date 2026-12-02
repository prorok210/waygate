import { Link, useNavigate } from '@tanstack/react-router';
import type { SSEConnectionState } from '@/api/sseClient';
import type { AdminIdentity, IPRotationDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  BrandLockupHorizontal,
  Chevron,
  DropdownMenu,
  Menu,
  NavAccount,
  NavAdmins,
  NavAlerts,
  PanelLeft,
  Refresh,
  Search,
} from '@/common/ui';
import type { DropdownMenuItemConfig } from '@/common/ui';
import { LangSwitcher, useI18n } from '@/i18n';
import type { I18nKey } from '@/i18n';
import { LiveStatusPill } from '@/modules/live';

export interface TopPillNavBarProps {
  admin: AdminIdentity | null;
  sseState: SSEConnectionState;
  ssePaused?: boolean;
  onTogglePauseSSE?: () => void;
  onReconnectSSE: () => void;
  activeAlertsCount: number;
  notificationsOpen: boolean;
  onToggleNotifications: () => void;
  bellButtonRef: React.RefObject<HTMLButtonElement | null>;
  onOpenCommandPalette: () => void;
  onOpenMobileDrawer: () => void;
  mobileDrawerOpen?: boolean;
  mobileMenuButtonRef?: React.RefObject<HTMLButtonElement | null>;
  sidebarExpanded?: boolean;
  onToggleSidebar?: () => void;
  activeRotation?: IPRotationDTO | null;
  onSignOut: () => void;
}

function getInitials(username: string): string {
  const clean = username.trim();
  if (!clean) return 'AD';
  const parts = clean.split(/[-_.\s]+/).filter(Boolean);
  if (parts.length >= 2 && parts[0] && parts[1]) {
    return `${parts[0][0] ?? ''}${parts[1][0] ?? ''}`.toUpperCase();
  }
  return clean.slice(0, 2).toUpperCase();
}

const ROTATION_LABEL_KEYS: Record<string, I18nKey> = {
  planned: 'nav.rotationStatePlanned',
  gated: 'nav.rotationStateGated',
  cutting_over: 'nav.rotationStateCuttingOver',
  verifying: 'nav.rotationStateVerifying',
  rolling_back: 'nav.rotationStateRollingBack',
};

export function TopPillNavBar({
  admin,
  sseState,
  ssePaused,
  onTogglePauseSSE,
  onReconnectSSE,
  activeAlertsCount,
  notificationsOpen,
  onToggleNotifications,
  bellButtonRef,
  onOpenCommandPalette,
  onOpenMobileDrawer,
  mobileDrawerOpen = false,
  mobileMenuButtonRef,
  sidebarExpanded = false,
  onToggleSidebar,
  activeRotation,
  onSignOut,
}: TopPillNavBarProps) {
  const navigate = useNavigate();
  const { t } = useI18n();

  const username = admin?.username ?? 'admin';
  const initials = getInitials(username);
  const hasTotp = Boolean(admin?.totp_enabled);

  const rotationStateKey = activeRotation ? ROTATION_LABEL_KEYS[activeRotation.state] : undefined;
  const rotationStateLabel = activeRotation
    ? rotationStateKey
      ? t(rotationStateKey)
      : activeRotation.state
    : '';

  const adminMenuItems: DropdownMenuItemConfig[] = [
    {
      id: 'account',
      label: t('nav.account'),
      icon: <NavAccount size={16} />,
      onSelect: () => void navigate({ to: '/account' }),
    },
    {
      id: 'admins',
      label: t('nav.admins'),
      icon: <NavAdmins size={16} />,
      onSelect: () => void navigate({ to: '/settings/admins' }),
    },
    {
      id: 'sign-out',
      label: t('nav.logout'),
      tone: 'danger',
      separatorBefore: true,
      onSelect: onSignOut,
    },
  ];

  const effectivePaused = ssePaused ?? sseState === 'paused';
  const mobileDotTone = effectivePaused
    ? 'border-line-rim bg-muted-tint text-fg-muted'
    : sseState === 'live'
      ? 'border-ok/35 bg-ok-tint text-ok'
      : 'border-warn/35 bg-warn-tint text-warn';

  return (
    <header className="sticky top-0 z-20 px-3 pt-3 md:px-6">
      <div className="flex h-14 items-center justify-between gap-2 overflow-visible rounded-xl border border-line-hairline bg-rail px-2.5 md:h-[60px] md:gap-3 md:px-4">
        {/* Left slot: Mobile hamburger + Mobile Brand / Desktop Sidebar Toggle */}
        <div className="flex min-w-0 items-center gap-2 md:gap-3">
          <button
            ref={mobileMenuButtonRef}
            type="button"
            aria-label={t('nav.openMenu')}
            aria-expanded={mobileDrawerOpen}
            onClick={onOpenMobileDrawer}
            className="waygate-touch-target grid size-9 shrink-0 place-items-center rounded-full border border-line-rim bg-elevated text-fg hover:border-accent-signal md:hidden"
          >
            <Menu size={16} />
          </button>

          <Link
            to="/"
            aria-label={t('common.brandName')}
            className="shrink-0 focus-visible:rounded-md md:hidden"
          >
            <BrandLockupHorizontal markSize={20} wordmarkClassName="hidden sm:inline" />
          </Link>

          {onToggleSidebar ? (
            <button
              type="button"
              data-testid="sidebar-toggle"
              aria-expanded={sidebarExpanded}
              aria-label={sidebarExpanded ? t('nav.collapseSidebar') : t('nav.expandSidebar')}
              title={sidebarExpanded ? t('nav.collapseSidebar') : t('nav.expandSidebar')}
              onClick={onToggleSidebar}
              className="waygate-touch-target hidden h-9 shrink-0 items-center gap-2 rounded-full border border-line-rim bg-elevated px-3 text-[0.8125rem] font-medium text-fg-secondary transition-[border-color,background-color,color] duration-150 ease-out hover:border-accent-signal hover:bg-elevated-hover hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring md:inline-flex"
            >
              <PanelLeft size={16} className="shrink-0" />
              <span className="hidden lg:inline">
                {sidebarExpanded ? t('nav.collapseSidebar') : t('nav.expandSidebar')}
              </span>
              <Chevron direction={sidebarExpanded ? 'left' : 'right'} size={13} className="shrink-0" />
            </button>
          ) : null}
        </div>

        {/* Right Quick-Action Cluster */}
        <div className="flex shrink-0 items-center gap-1 overflow-visible sm:gap-2">
          {/* Search Cmd+K Trigger */}
          <button
            type="button"
            onClick={onOpenCommandPalette}
            className="waygate-touch-target inline-flex size-9 items-center justify-center gap-2 rounded-full border border-line-control/70 bg-input p-0 text-[0.8125rem] text-fg-secondary transition-[border-color,color] duration-150 ease-out hover:border-accent-signal hover:text-fg sm:w-auto sm:px-3 md:h-10"
          >
            <Search size={15} className="shrink-0 text-fg-secondary" />
            <span className="sr-only">{t('nav.searchTriggerLabel')}</span>
            <span aria-hidden="true" className="hidden lg:inline">
              {t('nav.searchTriggerPlaceholder')}
            </span>
            <kbd
              aria-hidden="true"
              className="type-mono-sm hidden items-center rounded-sm border border-line-hairline bg-elevated px-1.5 py-0.5 text-fg-secondary sm:inline-flex"
            >
              ⌘K
            </kbd>
          </button>

          {/* Conditional ActiveRotationChip */}
          {activeRotation ? (
            <Link
              to="/ip-lifecycle"
              search={{ tab: 'rotations', rotation: String(activeRotation.id) }}
              className="waygate-pill-active hidden h-10 items-center gap-1.5 rounded-full border border-accent-signal/40 px-3 text-[0.75rem] font-medium text-accent-signal transition-[border-color] duration-150 ease-out hover:border-accent-signal xl:inline-flex"
            >
              <Refresh size={14} />
              <span className="num">
                {t('nav.rotationChip', { id: activeRotation.id, state: rotationStateLabel })}
              </span>
            </Link>
          ) : null}

          {/* Interactive SSE LiveStatusPill (Desktop/Tablet) */}
          <div className="hidden items-center sm:flex">
            <LiveStatusPill
              state={sseState}
              paused={ssePaused}
              onTogglePaused={onTogglePauseSSE}
              onReconnect={onReconnectSSE}
            />
          </div>

          {/* Compact SSE indicator button on Mobile (<640px) */}
          <button
            type="button"
            onClick={onTogglePauseSSE ?? onReconnectSSE}
            aria-pressed={onTogglePauseSSE ? effectivePaused : undefined}
            aria-label={effectivePaused ? t('live.resumeUpdates') : t('live.pauseUpdates')}
            className={cn(
              'waygate-touch-target grid size-9 shrink-0 place-items-center rounded-full border sm:hidden',
              mobileDotTone,
            )}
          >
            <span aria-hidden="true" className="size-2 rounded-full bg-current" />
          </button>

          {/* EN | RU LangSwitcher (Desktop/Tablet; mobile exposes it in the nav drawer) */}
          <div className="hidden items-center md:flex">
            <LangSwitcher size="sm" />
          </div>

          {/* Unclipped Bell Trigger (40x40 desktop, 36x36 mobile, overflow: visible) */}
          <button
            ref={bellButtonRef}
            type="button"
            onClick={onToggleNotifications}
            aria-expanded={notificationsOpen}
            aria-controls="notifications-center"
            aria-label={t('nav.notificationsTrigger', { count: activeAlertsCount })}
            className={cn(
              'waygate-touch-target relative grid size-9 shrink-0 place-items-center overflow-visible rounded-full border transition-[border-color,background-color] duration-150 ease-out md:size-10',
              activeAlertsCount > 0 || notificationsOpen
                ? 'border-crit/60 bg-crit-tint text-fg'
                : 'border-line-rim bg-elevated text-fg hover:border-accent-signal',
            )}
          >
            <NavAlerts size={18} />
            {activeAlertsCount > 0 ? (
              <span
                aria-hidden="true"
                className="type-mono-sm absolute -top-1 -right-1 grid h-[18px] min-w-[18px] place-items-center rounded-full border border-rail bg-crit px-1 text-[0.6875rem] leading-none font-bold text-canvas"
              >
                {activeAlertsCount > 99 ? '99+' : activeAlertsCount}
              </span>
            ) : null}
          </button>

          {/* Admin Profile Chip with tokenized common/ui DropdownMenu */}
          <DropdownMenu
            align="end"
            sideOffset={8}
            contentClassName="min-w-[200px] rounded-lg"
            items={adminMenuItems}
            trigger={
              <button
                type="button"
                className="waygate-touch-target inline-flex size-9 items-center justify-center gap-2 rounded-full border border-line-rim bg-elevated p-0 text-[0.8125rem] text-fg transition-[border-color,background-color] duration-150 ease-out hover:border-accent-signal md:h-10 md:w-auto md:pr-2.5 md:pl-1.5"
              >
                <span className="sr-only">{t('nav.adminMenuFor', { username })}</span>
                <span
                  aria-hidden="true"
                  className="grid size-7 place-items-center rounded-full bg-series-teal text-[0.75rem] font-bold text-canvas"
                >
                  {initials}
                </span>
                <span aria-hidden="true" className="hidden items-center gap-1.5 md:inline-flex">
                  <span translate="no" className="max-w-[120px] truncate font-medium">
                    {username}
                  </span>
                  <span className="text-fg-muted">·</span>
                  <span className={hasTotp ? 'text-ok' : 'text-warn'}>
                    {hasTotp ? t('nav.twoFaOn') : t('nav.twoFaOff')}
                  </span>
                </span>
                <Chevron size={14} className="hidden text-fg-secondary md:inline" />
              </button>
            }
          />
        </div>
      </div>
    </header>
  );
}
