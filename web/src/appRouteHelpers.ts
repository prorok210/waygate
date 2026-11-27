import type { SettingsTab } from "./pages/SettingsPage";

export type NavTab =
  | "dashboard"
  | "monitoring"
  | "users"
  | "nodes"
  | "gateways"
  | "chains"
  | "upstreams"
  | "ip"
  | "audit"
  | "settings";

export const VALID_NAV_TABS = new Set<NavTab>([
  "dashboard",
  "monitoring",
  "users",
  "nodes",
  "gateways",
  "chains",
  "upstreams",
  "ip",
  "audit",
  "settings"
]);

export const VALID_SETTINGS_TABS = new Set<SettingsTab>([
  "general",
  "telegram",
  "subscription-page",
  "admins",
  "security",
  "backup"
]);

export function parseRouteHash(): { tab: NavTab | null; settingsTab: SettingsTab | null } {
  if (typeof window === "undefined") {
    return { tab: null, settingsTab: null };
  }
  const raw = (window.location?.hash ?? "").replace(/^#\/?/, "").trim();
  if (!raw) {
    return { tab: null, settingsTab: null };
  }
  const [first, second] = raw.split("/");
  if (!VALID_NAV_TABS.has(first as NavTab)) {
    return { tab: null, settingsTab: null };
  }
  const tab = first as NavTab;
  const settingsTab =
    tab === "settings" && VALID_SETTINGS_TABS.has(second as SettingsTab)
      ? (second as SettingsTab)
      : null;
  return { tab, settingsTab };
}

export function writeRouteHash(tab: NavTab, settingsTab: SettingsTab): void {
  if (typeof window === "undefined" || typeof window.history?.replaceState !== "function") {
    return;
  }
  const nextHash = tab === "settings" ? `#settings/${settingsTab}` : `#${tab}`;
  if (window.location?.hash === nextHash) {
    return;
  }
  try {
    window.history.replaceState(null, "", nextHash);
  } catch {
    // Ignore SecurityError under restricted History API environments.
  }
}
