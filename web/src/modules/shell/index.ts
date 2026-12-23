export { useCommandPaletteShortcut } from './hooks/useCommandPaletteShortcut';
export { useElevatedCountdown } from './hooks/useElevatedCountdown';
export type { ElevatedCountdownState } from './hooks/useElevatedCountdown';
export { useRouteCloseDrawer } from './hooks/useRouteCloseDrawer';
export { useShellLiveData } from './hooks/useShellLiveData';
export { useSidebarExpanded } from './hooks/useSidebarExpanded';
export type { ShellLiveDataResult, UseShellLiveDataOptions } from './hooks/useShellLiveData';
export {
  MAIN_NAV_GROUPS,
  MOBILE_QUICK_IDS,
  NAV_ITEMS,
  isNavItemActive,
  isNavItemVisible,
  normalizePath,
  resolveActiveSectionKey,
  resolveActiveSectionLabel,
} from './model/navConfig';
export type { NavGroupId, NavIconId, NavItemDef } from './model/navConfig';
export type { CommandPaletteAction, CommandPaletteEntity } from './model/shellTypes';
export { AppShell } from './ui/AppShell';
export type { AppShellProps } from './ui/AppShell';
export { ElevatedSessionPill } from './ui/ElevatedSessionPill';
export type { ElevatedSessionPillProps } from './ui/ElevatedSessionPill';
export type { CommandPaletteProps } from './ui/CommandPalette';
export { FloatingIconRail } from './ui/FloatingIconRail';
export type { FloatingIconRailProps } from './ui/FloatingIconRail';
export { NotificationsCenter, NotificationsDrawer } from './ui/NotificationsDrawer';
export type {
  NotificationsCenterProps,
  NotificationsDrawerProps,
  NotificationsTab,
} from './ui/NotificationsDrawer';
export { TopPillNavBar } from './ui/TopPillNavBar';
export type { TopPillNavBarProps } from './ui/TopPillNavBar';
