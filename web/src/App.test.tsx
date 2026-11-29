import { afterEach, describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { WaygateApiClient } from "./api/client";
import type { AlertEventDTO } from "./api/types";
import { App } from "./App";
import { isChainsSubHash, parseRouteHash, writeRouteHash } from "./appRouteHelpers";
import { applyLang, detectInitialLang, LangSwitcher, translate } from "./i18n";
import { en } from "./i18n/en";
import { ru } from "./i18n/ru";
import {
  buildAlertToastId,
  buildAlertTransitionKey,
  resolveAlertToastPayload,
  shouldEmitAlertToast
} from "./pages/alertsHelpers";

const noopApi = new WaygateApiClient({
  fetchImpl: () => Promise.resolve(new Response("{}", { status: 200 }))
});

function collectLeafValues(obj: object, prefix = ""): Array<{ key: string; value: string }> {
  const entries: Array<{ key: string; value: string }> = [];
  for (const [k, v] of Object.entries(obj) as Array<[string, unknown]>) {
    const full = prefix ? `${prefix}.${k}` : k;
    if (typeof v === "string") {
      entries.push({ key: full, value: v });
    } else if (typeof v === "object" && v !== null) {
      entries.push(...collectLeafValues(v, full));
    }
  }
  return entries.sort((a, b) => a.key.localeCompare(b.key));
}

function collectLeafKeys(obj: object, prefix = ""): string[] {
  return collectLeafValues(obj, prefix).map((e) => e.key);
}

function extractPlaceholders(text: string): string[] {
  return Array.from(text.matchAll(/\{\{[^}]+\}\}/g), (m) => m[0]).sort();
}

describe("App shell & i18n", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("renders focused LoginScreen in English by default with EN|RU switcher and zero internal jargon", () => {
    const html = renderToStaticMarkup(<App />);
    expect(html).toContain("Waygate");
    expect(html).toContain("Control Plane Console");
    expect(html).toContain("Sign in");
    expect(html).toContain(">EN<");
    expect(html).toContain(">RU<");

    const forbiddenJargon = [
      "Embedded TypeScript SPA",
      "go:embed",
      "Node.js в рантайме",
      "/proc",
      "ip_checks",
      "allow_direct",
      "configured_keys"
    ];
    for (const term of forbiddenJargon) {
      expect(html).not.toContain(term);
    }

    const bootHtml = renderToStaticMarkup(<App initialAuthChecked={false} />);
    expect(bootHtml).toContain("wg-boot-shell");
    expect(bootHtml).not.toContain("Sign in");
  });

  it("renders authenticated workspace shell with all 10 navigation tabs, EN/RU switch, theme toggle, alerts badge on Alerts, and account button", () => {
    const enHtml = renderToStaticMarkup(
      <App
        api={noopApi}
        initialAdmin={{ id: 1, username: "admin", totp_enabled: true }}
        initialTab="dashboard"
        initialTheme="dark"
        initialLang="en"
        initialAlertsCount={3}
      />
    );
    expect(enHtml).toContain("Dashboard");
    expect(enHtml).toContain("Monitoring");
    expect(enHtml).toContain("Alerts");
    expect(enHtml).toContain('<span class="wg-nav-pill">3</span>');
    expect(enHtml).toMatch(
      /aria-label="Alerts"[^>]*>(?:(?!<\/button>).)*<span class="wg-nav-pill">3<\/span>/
    );
    expect(enHtml).not.toMatch(
      /aria-label="Monitoring"[^>]*>(?:(?!<\/button>).)*<span class="wg-nav-pill">3<\/span>/
    );
    expect(enHtml).toContain("Users &amp; Subscriptions");
    expect(enHtml).toContain("Gateways");
    expect(enHtml).toContain("Chains");
    expect(enHtml).toContain("Nodes");
    expect(enHtml).toContain("IP &amp; Providers");
    expect(enHtml).toContain("Audit Log");
    expect(enHtml).toContain("Settings");
    expect(enHtml).toContain("wg-menu-toggle");
    expect(enHtml).toContain("Light");
    expect(enHtml).toContain("admin");
    expect(enHtml).toContain("2FA");

    const ruHtml = renderToStaticMarkup(
      <App
        api={noopApi}
        initialAdmin={{ id: 1, username: "admin", totp_enabled: false }}
        initialTab="audit"
        initialTheme="light"
        initialLang="ru"
        initialSidebarCollapsed={true}
      />
    );
    expect(ruHtml).toContain("Журнал аудита");
    expect(ruHtml).toContain("Алерты");
    expect(ruHtml).toContain("Шлюзы");
    expect(ruHtml).toContain("Цепочки");
    expect(ruHtml).toContain("Тёмная");
    expect(ruHtml).toContain("без 2FA");
    expect(ruHtml).toContain("is-collapsed");
    expect(ruHtml).toContain("Обзор");
    expect(ruHtml).toContain("Настройки");
  });

  it("keeps EN and RU translation dictionaries 100% aligned and persists language in localStorage", () => {
    expect(collectLeafKeys(en)).toEqual(collectLeafKeys(ru));
    const enLeaves = collectLeafValues(en);
    const ruMap = new Map(collectLeafValues(ru).map((e) => [e.key, e.value]));
    for (const item of enLeaves) {
      expect(extractPlaceholders(ruMap.get(item.key) ?? ""), item.key).toEqual(
        extractPlaceholders(item.value)
      );
    }
    expect(translate("en", "users.subsCountPill", { active: 2, total: 3 })).toBe(
      "2 / 3 active"
    );
    expect(translate("ru", "users.subsCountPill", { active: 2, total: 3 })).toBe("2 / 3 акт.");

    const store = new Map<string, string>();
    const docEl = { lang: "en" };
    vi.stubGlobal("window", {
      localStorage: {
        getItem: (k: string) => store.get(k) ?? null,
        setItem: (k: string, v: string) => {
          store.set(k, v);
        }
      }
    });
    vi.stubGlobal("document", { documentElement: docEl });

    expect(detectInitialLang()).toBe("en");
    applyLang("ru");
    expect(store.get("waygate.lang")).toBe("ru");
    expect(docEl.lang).toBe("ru");
    expect(detectInitialLang()).toBe("ru");
  });

  it("renders lazy Suspense loading fallback inside main.wg-content, renders LangSwitcher, and handles hash routes", () => {
    const lazyTabs = [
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
    ] as const;

    for (const tab of lazyTabs) {
      const html = renderToStaticMarkup(
        <App
          api={noopApi}
          initialAdmin={{ id: 1, username: "admin", totp_enabled: false }}
          initialTab={tab}
          initialLang="en"
        />
      );
      expect(html).toContain('<main class="wg-content">');
      expect(html).toContain('role="status"');
      expect(html).toContain("Loading…");
    }

    const ruSettingsHtml = renderToStaticMarkup(
      <App
        api={noopApi}
        initialAdmin={{ id: 1, username: "admin", totp_enabled: false }}
        initialTab="settings"
        initialSettingsTab="admins"
        initialLang="ru"
      />
    );
    expect(ruSettingsHtml).toContain("Загрузка…");

    const switcherHtml = renderToStaticMarkup(
      <LangSwitcher lang="ru" onChange={() => undefined} />
    );
    expect(switcherHtml).toContain('aria-pressed="true"');
    expect(switcherHtml).toContain(">RU<");

    expect(translate("en", "users.subsCountPill", { active: 1 })).toContain("{{total}}");

    // Hash route parsing and writing
    const replaceState = vi.fn();
    vi.stubGlobal("window", {
      location: { hash: "#/settings/security" },
      history: { replaceState }
    });
    expect(parseRouteHash()).toEqual({ tab: "settings", settingsTab: "security" });

    vi.stubGlobal("window", {
      location: { hash: "#settings/not-a-subtab" },
      history: { replaceState }
    });
    expect(parseRouteHash()).toEqual({ tab: "settings", settingsTab: null });

    vi.stubGlobal("window", {
      location: { hash: "#invalid-tab" },
      history: { replaceState }
    });
    expect(parseRouteHash()).toEqual({ tab: null, settingsTab: null });

    writeRouteHash("settings", "admins");
    expect(replaceState).toHaveBeenCalledWith(null, "", "#settings/admins");
    writeRouteHash("alerts", "general");
    expect(replaceState).toHaveBeenCalledWith(null, "", "#alerts");
    vi.stubGlobal("window", {
      location: { hash: "#alerts" },
      history: { replaceState }
    });
    expect(parseRouteHash()).toEqual({ tab: "alerts", settingsTab: null });
    writeRouteHash("nodes", "general");
    expect(replaceState).toHaveBeenCalledWith(null, "", "#nodes");

    // Same hash is a no-op; restricted History API SecurityError is ignored
    vi.stubGlobal("window", {
      location: { hash: "#nodes" },
      history: {
        replaceState: () => {
          throw new Error("SecurityError");
        }
      }
    });
    writeRouteHash("nodes", "general");
    writeRouteHash("chains", "general");
  });

  it("formats and deduplicates SSE alert transition toasts with finite durations and EN/RU parity", () => {
    expect(translate("en", "monitoring.liveReconnecting")).toBe("Reconnecting…");
    expect(translate("ru", "monitoring.liveReconnecting")).toBe("Переподключение…");

    const baseAlert: AlertEventDTO = {
      id: 77,
      rule_id: 5,
      rule_name: "Node Down",
      node_id: 2,
      node_name: "eu-2",
      source: "rule",
      state: "firing",
      severity: "critical",
      value: 1,
      message: "node unreachable",
      meta: {},
      fired_at: "2026-11-28T21:00:00Z",
      resolved_at: null
    };

    const critToast = resolveAlertToastPayload(baseAlert, (key, vars) =>
      translate("en", key, vars)
    );
    expect(critToast).toEqual({
      id: "sse-alert-5-2",
      variant: "error",
      durationMs: 8000,
      message: "Alert firing: Node Down (eu-2)"
    });

    const warnToast = resolveAlertToastPayload(
      { ...baseAlert, severity: "warning" },
      (key, vars) => translate("ru", key, vars)
    );
    expect(warnToast.variant).toBe("warning");
    expect(warnToast.durationMs).toBe(6000);
    expect(warnToast.message).toBe("Сработал алерт: Node Down (eu-2)");

    const infoToast = resolveAlertToastPayload(
      { ...baseAlert, severity: "info", rule_id: null, node_id: null, node_name: "" },
      (key, vars) => translate("en", key, vars)
    );
    expect(infoToast.id).toBe("sse-alert-rule-cluster");
    expect(infoToast.variant).toBe("info");
    expect(infoToast.durationMs).toBe(5000);
    expect(infoToast.message).toContain("(Cluster)");

    const resolvedToast = resolveAlertToastPayload(
      { ...baseAlert, state: "resolved", resolved_at: "2026-11-28T21:02:00Z" },
      (key, vars) => translate("en", key, vars)
    );
    expect(resolvedToast.variant).toBe("success");
    expect(resolvedToast.durationMs).toBe(4000);
    expect(resolvedToast.message).toBe("Alert resolved: Node Down (eu-2)");

    const seen = new Map<string, number>();
    const fireKey = buildAlertTransitionKey(baseAlert);
    expect(shouldEmitAlertToast(seen, fireKey, 1000, 2)).toBe(true);
    expect(shouldEmitAlertToast(seen, fireKey, 1001, 2)).toBe(false);
    expect(shouldEmitAlertToast(seen, "other:firing:", 1002, 2)).toBe(true);
    expect(shouldEmitAlertToast(seen, "third:firing:", 1003, 2)).toBe(true);
    expect(seen.size).toBe(2);
    expect(seen.has(fireKey)).toBe(false);
    expect(buildAlertToastId(baseAlert)).toBe("sse-alert-5-2");
  });

  it("renders 4 named sidebar groups, unified sidebar footer without duplicate topbar controls, topbar breadcrumb, Command-K, and LiveStatusPill", () => {
    const enHtml = renderToStaticMarkup(
      <App
        api={noopApi}
        initialAdmin={{ id: 1, username: "admin", totp_enabled: true }}
        initialTab="nodes"
        initialTheme="dark"
        initialLang="en"
        initialAlertsCount={2}
      />
    );
    expect(enHtml).toContain("Overview");
    expect(enHtml).toContain("Infrastructure");
    expect(enHtml).toContain("Access");
    expect(enHtml).toContain("System");
    expect(enHtml).toContain("wg-sidebar-account-card");
    expect(enHtml).toContain("wg-admin-avatar");
    expect(enHtml).toContain("wg-sidebar-utils");
    expect(enHtml).toContain("wg-topbar-breadcrumb");
    expect(enHtml).toContain("wg-topbar-cmdk-btn");
    expect(enHtml).toContain("⌘K");
    expect(enHtml).toContain("wg-live-pill");

    // Account, language switcher, and theme toggle live exclusively in sidebar footer, not duplicated in topbar.
    const topbarMatch = enHtml.match(/<header class="wg-topbar">.*?<\/header>/);
    expect(topbarMatch).not.toBeNull();
    const topbarHtml = topbarMatch?.[0] ?? "";
    expect(topbarHtml).toContain("Infrastructure");
    expect(topbarHtml).toContain('<h1 class="wg-topbar-title">Nodes</h1>');
    expect(topbarHtml).toContain("wg-topbar-cmdk-btn");
    expect(topbarHtml).toContain("wg-live-pill");
    expect(topbarHtml).not.toContain("wg-account-btn");
    expect(topbarHtml).not.toContain("wg-sidebar-account-card");
    expect(topbarHtml).not.toContain(">EN<");
    expect(topbarHtml).not.toContain("Switch to light theme");

    // Login screen omits internal listener footer jargon.
    const loginHtml = renderToStaticMarkup(<App />);
    expect(loginHtml).not.toContain("Loopback");
    expect(loginHtml).not.toContain("wg0 listener");
  });

  it("preserves #chains/... sub-hashes in parseRouteHash and writeRouteHash for the full-page Route Builder", () => {
    const replaceState = vi.fn();
    vi.stubGlobal("window", {
      location: { hash: "#chains/new" },
      history: { replaceState }
    });
    expect(isChainsSubHash("#chains/new")).toBe(true);
    expect(isChainsSubHash("#/chains/123/edit")).toBe(true);
    expect(isChainsSubHash("#chains")).toBe(false);
    expect(isChainsSubHash("#chains/")).toBe(false);
    expect(isChainsSubHash("#nodes")).toBe(false);

    expect(parseRouteHash()).toEqual({ tab: "chains", settingsTab: null, subPath: "new" });
    writeRouteHash("chains", "general");
    expect(replaceState).not.toHaveBeenCalled();

    vi.stubGlobal("window", {
      location: { hash: "#/chains/123/edit" },
      history: { replaceState }
    });
    expect(parseRouteHash()).toEqual({
      tab: "chains",
      settingsTab: null,
      subPath: "123/edit"
    });
    writeRouteHash("chains", "general");
    expect(replaceState).not.toHaveBeenCalled();

    // Leaving chains updates hash cleanly to the target tab.
    writeRouteHash("nodes", "general");
    expect(replaceState).toHaveBeenCalledWith(null, "", "#nodes");

    // Plain #chains has no subPath key.
    vi.stubGlobal("window", {
      location: { hash: "#chains" },
      history: { replaceState }
    });
    expect(parseRouteHash()).toEqual({ tab: "chains", settingsTab: null });
  });
});
