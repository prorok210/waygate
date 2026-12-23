import { Link, useNavigate } from '@tanstack/react-router';
import type { SSEConnectionState } from '@/api/sseClient';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { getCommandShortcutLabel } from '@/common/platform';
import { useTheme } from '@/common/theme';
import {
  BrandLockupHorizontal,
  Chevron,
  DropdownMenu,
  Menu,
  MoonIcon,
  NavAccount,
  NavAdmins,
  NavAlerts,
  Search,
  SunIcon,
} from '@/common/ui';
import type { DropdownMenuItemConfig } from '@/common/ui';
import { LangSwitcher, useI18n, usePlural } from '@/i18n';
import { ElevatedSessionPill } from './ElevatedSessionPill';
import { ShellLiveStatus, ShellLiveStatusCompactButton } from './ShellLiveStatus';

export interface TopPillNavBarProps {
  admin: Schemas['AdminIdentity'] | null;
  elevatedUntil?: string | null;
  onLockStepUp?: () => Promise<void> | void;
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

export function TopPillNavBar({
  admin,
  elevatedUntil = null,
  onLockStepUp,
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
  onSignOut,
}: TopPillNavBarProps) {
  const navigate = useNavigate();
  const { t } = useI18n();
  const plural = usePlural();
  const { theme, toggleTheme } = useTheme();

  const username = admin?.username ?? 'admin';
  const initials = getInitials(username);
  const hasTotp = Boolean(admin?.totp_enabled);
  const isOwner = admin?.role === 'owner';

  const adminMenuItems: DropdownMenuItemConfig[] = [
    {
      id: 'account',
      label: t('nav.account'),
      icon: <NavAccount size={16} />,
      onSelect: () => void navigate({ to: '/account' }),
    },
    ...(isOwner
      ? [
          {
            id: 'admins',
            label: t('nav.admins'),
            icon: <NavAdmins size={16} />,
            onSelect: () => void navigate({ to: '/settings', search: { tab: 'access', section: 'admins' } }),
          },
        ]
      : []),
    {
      id: 'sign-out',
      label: t('nav.logout'),
      tone: 'danger',
      separatorBefore: true,
      onSelect: onSignOut,
    },
  ];

  const formattedAlertCount = activeAlertsCount > 99 ? '99+' : String(activeAlertsCount);
  const shortcutLabel = getCommandShortcutLabel();

  return (
    <header className="@container sticky top-0 z-40 flex h-14 w-full shrink-0 items-center justify-between gap-2 border-b border-line-hairline bg-rail/95 px-3 backdrop-blur-md sm:px-5 lg:px-4">
      {/* Left slot: Mobile hamburger + Brand + Command Search Trigger */}
      <div className="flex min-w-0 items-center gap-2 sm:gap-3">
        <button
          ref={mobileMenuButtonRef}
          type="button"
          aria-label={t('nav.openMenu')}
          aria-expanded={mobileDrawerOpen}
          onClick={onOpenMobileDrawer}
          className="waygate-touch-target grid size-9 shrink-0 place-items-center rounded-md text-fg-secondary transition-[background-color,color] duration-150 ease-out hover:bg-elevated hover:text-fg lg:hidden"
        >
          <Menu size={18} />
        </button>

        <Link to="/" aria-label={t('common.brandName')} className="shrink-0 focus-visible:rounded-md">
          <BrandLockupHorizontal markSize={20} wordmarkClassName="hidden sm:inline" />
        </Link>

        <span aria-hidden="true" className="hidden h-5 w-px shrink-0 bg-line-hairline sm:block" />

        {/* Crisp rectangular recessed search input button (⌘K) */}
        <button
          type="button"
          onClick={onOpenCommandPalette}
          className="waygate-touch-target inline-flex size-9 max-w-full min-w-0 items-center justify-center gap-2 rounded-md border border-line-hairline bg-input p-0 text-[0.8125rem] text-fg-secondary transition-[border-color,color,background-color] duration-150 ease-out hover:border-line-control-hover hover:text-fg @[36rem]:w-56 @[36rem]:justify-start @[36rem]:px-3 @[48rem]:w-72"
        >
          <Search size={15} className="shrink-0 text-fg-muted" />
          <span className="sr-only">{t('nav.searchTriggerLabel')}</span>
          <span aria-hidden="true" className="hidden truncate @[36rem]:inline">
            {t('nav.searchTriggerPlaceholder')}
          </span>
          <kbd
            aria-hidden="true"
            className="waygate-kbd-shortcut type-mono-sm ml-auto hidden shrink-0 items-center rounded-sm border border-line-hairline bg-surface px-1.5 py-0.5 text-fg-muted @[36rem]:inline-flex"
          >
            {shortcutLabel}
          </kbd>
        </button>
      </div>

      {/* Right utility cluster */}
      <div className="flex shrink-0 items-center gap-1 sm:gap-1.5">
        {elevatedUntil && onLockStepUp ? (
          <ElevatedSessionPill elevatedUntil={elevatedUntil} onLockNow={onLockStepUp} />
        ) : null}

        {/* Compact inline Live connection indicator (Desktop/Tablet) */}
        <ShellLiveStatus
          state={sseState}
          paused={ssePaused}
          onTogglePaused={onTogglePauseSSE}
          onReconnect={onReconnectSSE}
          className="hidden @[36rem]:inline-flex"
        />

        {/* Compact Live indicator button on narrow/mobile viewports */}
        <ShellLiveStatusCompactButton
          state={sseState}
          paused={ssePaused}
          onTogglePaused={onTogglePauseSSE}
          onReconnect={onReconnectSSE}
          className="@[36rem]:hidden"
        />

        <span aria-hidden="true" className="mx-0.5 hidden h-4 w-px bg-line-hairline @[36rem]:block" />

        {/* EN | RU LangSwitcher (Desktop/Tablet; mobile exposes it in the nav drawer) */}
        <div className="hidden items-center md:flex">
          <LangSwitcher size="sm" />
        </div>

        {/* Persistent Light / Dark Theme toggle */}
        <button
          type="button"
          data-testid="theme-toggle"
          onClick={toggleTheme}
          aria-pressed={theme === 'light'}
          aria-label={theme === 'light' ? t('nav.themeSwitchToDark') : t('nav.themeSwitchToLight')}
          title={theme === 'light' ? t('nav.themeSwitchToDark') : t('nav.themeSwitchToLight')}
          className="waygate-touch-target grid size-9 shrink-0 place-items-center rounded-md text-fg-secondary transition-[background-color,color] duration-150 ease-out hover:bg-elevated hover:text-fg"
        >
          {theme === 'light' ? <MoonIcon size={17} /> : <SunIcon size={17} />}
        </button>

        {/* Quiet ghost Notifications trigger with compact count badge */}
        <button
          ref={bellButtonRef}
          type="button"
          onClick={onToggleNotifications}
          aria-expanded={notificationsOpen}
          aria-controls="notifications-center"
          aria-label={plural(activeAlertsCount, {
            one: t('nav.notificationsTriggerOne'),
            few: t('nav.notificationsTriggerFew'),
            many: t('nav.notificationsTrigger'),
            other: t('nav.notificationsTrigger'),
          })}
          className={cn(
            'waygate-touch-target inline-flex shrink-0 items-center justify-center rounded-md transition-[background-color,color] duration-150 ease-out',
            activeAlertsCount > 0 ? 'h-9 gap-1.5 px-2' : 'size-9',
            notificationsOpen ? 'bg-elevated text-fg' : 'text-fg-secondary hover:bg-elevated hover:text-fg',
          )}
        >
          <NavAlerts size={17} className={cn('shrink-0', activeAlertsCount > 0 && 'text-crit')} />
          {activeAlertsCount > 0 ? (
            <span
              data-testid="topbar-alerts-count"
              aria-hidden="true"
              className="mono inline-flex h-5 min-w-5 items-center justify-center rounded-sm bg-crit-tint px-1.5 text-[0.6875rem] leading-none font-semibold text-crit"
            >
              {formattedAlertCount}
            </span>
          ) : null}
        </button>

        {/* Clean User Menu Trigger */}
        <DropdownMenu
          align="end"
          sideOffset={8}
          contentClassName="min-w-[200px] rounded-lg"
          items={adminMenuItems}
          trigger={
            <button
              type="button"
              className="waygate-touch-target inline-flex size-9 items-center justify-center rounded-md p-0 text-[0.8125rem] text-fg transition-[background-color,color] duration-150 ease-out hover:bg-elevated @[40rem]:w-auto @[40rem]:gap-2 @[40rem]:px-2"
            >
              <span className="sr-only">{t('nav.adminMenuFor', { username })}</span>
              <span
                aria-hidden="true"
                className="grid size-7 shrink-0 place-items-center rounded-md bg-accent-tint text-[0.75rem] font-semibold text-accent-signal"
              >
                {initials}
              </span>
              <span aria-hidden="true" className="hidden items-center gap-1.5 @[40rem]:inline-flex">
                <span translate="no" className="max-w-[120px] truncate font-medium text-fg">
                  {username}
                </span>
                <span
                  className={cn(
                    'inline-flex items-center rounded-sm px-1.5 py-0.5 text-[0.6875rem] leading-none font-medium',
                    hasTotp ? 'bg-ok-tint text-ok' : 'bg-warn-tint text-warn',
                  )}
                >
                  {hasTotp ? t('nav.twoFaOn') : t('nav.twoFaOff')}
                </span>
              </span>
              <Chevron size={14} className="hidden text-fg-muted @[40rem]:inline" />
            </button>
          }
        />
      </div>
    </header>
  );
}
