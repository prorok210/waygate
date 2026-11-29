import type { SettingsTab } from "./pages/SettingsPage";

export type NavTab =
  | "dashboard"
  | "monitoring"
  | "alerts"
  | "users"
  | "nodes"
  | "gateways"
  | "chains"
  | "ip"
  | "audit"
  | "settings";

export const VALID_NAV_TABS = new Set<NavTab>([
  "dashboard",
  "monitoring",
  "alerts",
  "users",
  "nodes",
  "gateways",
  "chains",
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

export interface ParsedRouteHash {
  tab: NavTab | null;
  settingsTab: SettingsTab | null;
  subPath?: string;
}

function normalizeHashBody(rawHash?: string): string {
  return (rawHash ?? "").replace(/^#\/?/, "").trim();
}

export function isChainsSubHash(rawHash?: string): boolean {
  const body = normalizeHashBody(rawHash);
  if (!body.startsWith("chains/")) {
    return false;
  }
  return body.slice("chains/".length).trim().length > 0;
}

export function parseRouteHash(): ParsedRouteHash {
  if (typeof window === "undefined") {
    return { tab: null, settingsTab: null };
  }
  const raw = normalizeHashBody(window.location?.hash);
  if (!raw) {
    return { tab: null, settingsTab: null };
  }
  const segments = raw.split("/");
  const first = segments[0];
  const second = segments[1];
  if (!VALID_NAV_TABS.has(first as NavTab)) {
    return { tab: null, settingsTab: null };
  }
  const tab = first as NavTab;
  const settingsTab =
    tab === "settings" && VALID_SETTINGS_TABS.has(second as SettingsTab)
      ? (second as SettingsTab)
      : null;
  if (tab === "chains") {
    const rest = segments.slice(1).join("/").trim();
    if (rest.length > 0) {
      return { tab, settingsTab: null, subPath: rest };
    }
  }
  return { tab, settingsTab };
}

export function writeRouteHash(tab: NavTab, settingsTab: SettingsTab): void {
  if (typeof window === "undefined" || typeof window.history?.replaceState !== "function") {
    return;
  }
  const currentHash = window.location?.hash ?? "";
  if (tab === "chains" && isChainsSubHash(currentHash)) {
    return;
  }
  const nextHash = tab === "settings" ? `#settings/${settingsTab}` : `#${tab}`;
  if (currentHash === nextHash) {
    return;
  }
  try {
    window.history.replaceState(null, "", nextHash);
  } catch {
    // Ignore SecurityError under restricted History API environments.
  }
}
