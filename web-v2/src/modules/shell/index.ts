export { useCommandPaletteShortcut } from './hooks/useCommandPaletteShortcut';
export { useRouteCloseDrawer } from './hooks/useRouteCloseDrawer';
export { useShellLiveData } from './hooks/useShellLiveData';
export type { ShellLiveDataResult, UseShellLiveDataOptions } from './hooks/useShellLiveData';
export { SIDEBAR_EXPANDED_STORAGE_KEY, useSidebarExpanded } from './hooks/useSidebarExpanded';
export {
  MAIN_NAV_GROUPS,
  MOBILE_QUICK_IDS,
  NAV_ITEMS,
  isNavItemActive,
  normalizePath,
  resolveActiveSectionKey,
  resolveActiveSectionLabel,
} from './model/navConfig';
export type { NavGroupId, NavIconId, NavItemDef } from './model/navConfig';
export type { CommandPaletteAction, CommandPaletteEntity } from './model/shellTypes';
export { AppShell } from './ui/AppShell';
export type { AppShellProps } from './ui/AppShell';
export { CommandPalette } from './ui/CommandPalette';
export type { CommandPaletteProps } from './ui/CommandPalette';
export { FloatingIconRail } from './ui/FloatingIconRail';
export type { FloatingIconRailProps } from './ui/FloatingIconRail';
export { InfraSubContext } from './ui/InfraSubContext';
export type { InfraSection, InfraSubContextProps } from './ui/InfraSubContext';
export { NotificationsCenter, NotificationsDrawer } from './ui/NotificationsDrawer';
export type {
  NotificationsCenterProps,
  NotificationsDrawerProps,
  NotificationsTab,
} from './ui/NotificationsDrawer';
export { TopPillNavBar } from './ui/TopPillNavBar';
export type { TopPillNavBarProps } from './ui/TopPillNavBar';
