import { DropdownMenu } from 'radix-ui';
import { Link, useLocation } from 'react-router-dom';
import type { SSEConnectionState } from '../../api/sse';
import type { AdminIdentity, IPRotationDTO } from '../../api/types';
import { cn } from '../../lib/cn';
import {
  BrandLockupHorizontal,
  Chevron,
  Menu,
  NavAccount,
  NavAdmins,
  NavAlerts,
  Refresh,
  Search,
} from '../icons';
import { resolveActiveSectionLabel } from './navConfig';

export interface TopPillNavBarProps {
  admin: AdminIdentity | null;
  sseState: SSEConnectionState;
  onReconnectSSE: () => void;
  activeAlertsCount: number;
  notificationsOpen: boolean;
  onToggleNotifications: () => void;
  bellButtonRef: React.RefObject<HTMLButtonElement | null>;
  onOpenCommandPalette: () => void;
  onOpenMobileDrawer: () => void;
  mobileDrawerOpen?: boolean;
  mobileMenuButtonRef?: React.RefObject<HTMLButtonElement | null>;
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

const ROTATION_LABELS: Record<string, string> = {
  planned: 'Planned',
  gated: 'Gated',
  cutting_over: 'Cutting Over',
  verifying: 'Verifying',
  rolling_back: 'Rolling Back',
};

export function TopPillNavBar({
  admin,
  sseState,
  onReconnectSSE,
  activeAlertsCount,
  notificationsOpen,
  onToggleNotifications,
  bellButtonRef,
  onOpenCommandPalette,
  onOpenMobileDrawer,
  mobileDrawerOpen = false,
  mobileMenuButtonRef,
  activeRotation,
  onSignOut,
}: TopPillNavBarProps) {
  const { pathname } = useLocation();
  const activeSection = resolveActiveSectionLabel(pathname);

  const sseAnnouncement =
    sseState === 'live'
      ? 'Real-time event stream connected'
      : sseState === 'polling'
        ? 'Real-time stream unavailable, using 15 second polling fallback'
        : sseState === 'reconnecting'
          ? 'Reconnecting to event stream'
          : '';

  const username = admin?.username ?? 'admin';
  const initials = getInitials(username);
  const hasTotp = Boolean(admin?.totp_enabled);

  return (
    <header className="sticky top-0 z-20 px-3 pt-3 md:px-6">
      <div className="flex h-14 md:h-[60px] items-center justify-between gap-3 rounded-[20px] border border-white/8 bg-[#0E0E15] px-3 md:px-4 overflow-visible">
        {/* Left slot: Mobile hamburger + Brand + Active Section Pill (NO DomainTrack pills) */}
        <div className="flex min-w-0 items-center gap-3">
          <button
            ref={mobileMenuButtonRef}
            type="button"
            aria-label="Open navigation menu"
            aria-expanded={mobileDrawerOpen}
            onClick={onOpenMobileDrawer}
            className="waygate-touch-target grid size-9 shrink-0 place-items-center rounded-full border border-white/10 bg-[#171721] text-[#F8FAFC] md:hidden"
          >
            <Menu size={16} />
          </button>

          <Link to="/" className="shrink-0 focus-visible:rounded-[12px]">
            <BrandLockupHorizontal markSize={20} />
          </Link>

          <span className="waygate-pill-active hidden sm:inline-flex h-8 min-w-0 items-center rounded-full border border-[#9D86FF]/35 px-3.5 text-[0.8125rem] font-medium text-[#F8FAFC]">
            <span className="truncate">{activeSection}</span>
          </span>
        </div>

        {/* Right Quick-Action Cluster */}
        <div className="flex shrink-0 items-center gap-2 overflow-visible">
          {/* Search Cmd+K Trigger */}
          <button
            type="button"
            onClick={onOpenCommandPalette}
            aria-label="Search nodes, chains, and commands (Command K)"
            className="waygate-touch-target inline-flex h-9 md:h-10 items-center gap-2 rounded-full border border-[#626780]/70 bg-[#0D0D14] px-3 text-[0.8125rem] text-[#A0A4B8] hover:border-[#9D86FF] hover:text-[#F8FAFC]"
          >
            <Search size={15} className="shrink-0 text-[#A0A4B8]" />
            <span className="hidden lg:inline">Search nodes, chains…</span>
            <kbd className="type-mono-sm hidden sm:inline-flex items-center rounded-[6px] border border-white/10 bg-[#171721] px-1.5 py-0.5 text-[#A0A4B8]">
              ⌘K
            </kbd>
          </button>

          {/* Conditional ActiveRotationChip */}
          {activeRotation ? (
            <Link
              to={`/ip-lifecycle?tab=rotations&rotation=${activeRotation.id}`}
              className="waygate-pill-active hidden xl:inline-flex h-10 items-center gap-1.5 rounded-full border border-[#9D86FF]/40 px-3 text-[0.75rem] font-medium text-[#9D86FF] hover:border-[#9D86FF]"
            >
              <Refresh size={14} />
              <span className="num">
                Rot #{activeRotation.id} · {ROTATION_LABELS[activeRotation.state] ?? activeRotation.state}
              </span>
            </Link>
          ) : null}

          {/* SSEHealthPill */}
          <div className="hidden sm:flex items-center">
            <span className="sr-only" aria-live="polite">
              {sseAnnouncement}
            </span>
            {sseState === 'live' ? (
              <span
                aria-live="off"
                className="inline-flex h-9 md:h-10 items-center gap-2 rounded-full border border-[#34D399]/35 bg-[#102C26] px-3 text-[0.75rem] font-medium text-[#34D399]"
              >
                <span aria-hidden="true" className="size-1.5 rounded-full bg-[#34D399]" />
                <span>Live · 15s</span>
              </span>
            ) : sseState === 'polling' ? (
              <div className="inline-flex h-9 md:h-10 items-center gap-2 rounded-full border border-[#FBBF24]/40 bg-[#2D2514] px-3 text-[0.75rem] font-medium text-[#FBBF24]">
                <span aria-hidden="true" className="size-1.5 rounded-full bg-[#FBBF24]" />
                <span>Polling Fallback</span>
                <button
                  type="button"
                  onClick={onReconnectSSE}
                  className="rounded-full border border-[#FBBF24]/40 bg-[#171721] px-2 py-0.5 text-[0.6875rem] text-[#F8FAFC] hover:border-[#9D86FF]"
                >
                  Reconnect
                </button>
              </div>
            ) : (
              <span className="inline-flex h-9 md:h-10 items-center gap-2 rounded-full border border-[#FBBF24]/35 bg-[#2D2514] px-3 text-[0.75rem] font-medium text-[#FBBF24]">
                <span aria-hidden="true" className="size-1.5 rounded-full bg-[#FBBF24]" />
                <span>{sseState === 'connecting' ? 'Connecting…' : 'Reconnecting…'}</span>
              </span>
            )}
          </div>

          {/* Unclipped Bell Trigger (40x40, overflow: visible) */}
          <button
            ref={bellButtonRef}
            type="button"
            onClick={onToggleNotifications}
            aria-expanded={notificationsOpen}
            aria-controls="notifications-center"
            aria-label={`Notifications: ${activeAlertsCount} active`}
            className={cn(
              'waygate-touch-target relative grid size-10 shrink-0 place-items-center overflow-visible rounded-full border transition-[border-color,background-color] duration-150 ease-out',
              activeAlertsCount > 0 || notificationsOpen
                ? 'border-[#F87171]/60 bg-[#311B22] text-[#F8FAFC]'
                : 'border-white/12 bg-[#171721] text-[#F8FAFC] hover:border-[#9D86FF]',
            )}
          >
            <NavAlerts size={18} />
            {activeAlertsCount > 0 ? (
              <span className="type-mono-sm absolute -top-1 -right-1 grid min-w-[18px] h-[18px] place-items-center rounded-full border border-[#0E0E15] bg-[#F87171] px-1 text-[0.6875rem] leading-none font-bold text-[#07070A]">
                {activeAlertsCount > 99 ? '99+' : activeAlertsCount}
              </span>
            ) : null}
          </button>

          {/* Admin Profile Chip */}
          <DropdownMenu.Root>
            <DropdownMenu.Trigger asChild>
              <button
                type="button"
                aria-label={`Admin menu for ${username}`}
                className="waygate-touch-target inline-flex h-10 items-center gap-2 rounded-full border border-white/12 bg-[#171721] pr-2.5 pl-1.5 text-[0.8125rem] text-[#F8FAFC] hover:border-[#9D86FF]"
              >
                <span className="grid size-7 place-items-center rounded-full bg-[#4FD1C5] text-[0.75rem] font-bold text-[#07070A]">
                  {initials}
                </span>
                <span className="hidden md:inline-flex items-center gap-1.5">
                  <span translate="no" className="max-w-[120px] truncate font-medium">
                    {username}
                  </span>
                  <span className="text-[#8B8FA3]">·</span>
                  <span className={hasTotp ? 'text-[#34D399]' : 'text-[#FBBF24]'}>
                    {hasTotp ? '2FA' : '2FA Off'}
                  </span>
                </span>
                <Chevron size={14} className="hidden md:inline text-[#A0A4B8]" />
              </button>
            </DropdownMenu.Trigger>

            <DropdownMenu.Portal>
              <DropdownMenu.Content
                align="end"
                sideOffset={8}
                className="z-50 min-w-[200px] rounded-[16px] border border-white/14 bg-[#171721] p-1.5 shadow-[0_16px_40px_rgba(0,0,0,0.68)]"
              >
                <DropdownMenu.Item asChild>
                  <Link
                    to="/account"
                    className="flex items-center gap-2 rounded-[10px] px-3 py-2 text-[0.8125rem] font-medium text-[#F8FAFC] outline-none hover:bg-[#1F1F2D] focus:bg-[#1F1F2D]"
                  >
                    <NavAccount size={16} />
                    <span>Account Security</span>
                  </Link>
                </DropdownMenu.Item>
                <DropdownMenu.Item asChild>
                  <Link
                    to="/settings/admins"
                    className="flex items-center gap-2 rounded-[10px] px-3 py-2 text-[0.8125rem] font-medium text-[#F8FAFC] outline-none hover:bg-[#1F1F2D] focus:bg-[#1F1F2D]"
                  >
                    <NavAdmins size={16} />
                    <span>Admin Accounts</span>
                  </Link>
                </DropdownMenu.Item>
                <DropdownMenu.Separator className="my-1 h-px bg-white/8" />
                <DropdownMenu.Item
                  onSelect={onSignOut}
                  className="flex cursor-pointer items-center gap-2 rounded-[10px] px-3 py-2 text-[0.8125rem] font-medium text-[#F87171] outline-none hover:bg-[#311B22] focus:bg-[#311B22]"
                >
                  <span>Sign Out</span>
                </DropdownMenu.Item>
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
        </div>
      </div>
    </header>
  );
}
