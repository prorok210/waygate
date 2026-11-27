import { afterEach, describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { WaygateApiClient } from "./api/client";
import { App } from "./App";
import { applyLang, detectInitialLang, translate } from "./i18n";
import { en } from "./i18n/en";
import { ru } from "./i18n/ru";

const noopApi = new WaygateApiClient({
  fetchImpl: () => Promise.resolve(new Response("{}", { status: 200 }))
});

function collectLeafKeys(obj: Record<string, unknown>, prefix = ""): string[] {
  const keys: string[] = [];
  for (const [k, v] of Object.entries(obj)) {
    const full = prefix ? `${prefix}.${k}` : k;
    if (typeof v === "string") {
      keys.push(full);
    } else if (typeof v === "object" && v !== null) {
      keys.push(...collectLeafKeys(v as Record<string, unknown>, full));
    }
  }
  return keys.sort();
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

  it("renders authenticated workspace shell with all 8 navigation tabs, EN/RU switch, theme toggle, and account button", () => {
    const enHtml = renderToStaticMarkup(
      <App
        api={noopApi}
        initialAdmin={{ id: 1, username: "admin", totp_enabled: true }}
        initialTab="dashboard"
        initialTheme="dark"
        initialLang="en"
      />
    );
    expect(enHtml).toContain("Dashboard");
    expect(enHtml).toContain("Monitoring");
    expect(enHtml).toContain("Users &amp; Subscriptions");
    expect(enHtml).toContain("Egress &amp; Upstreams");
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
    expect(ruHtml).toContain("Тёмная");
    expect(ruHtml).toContain("без 2FA");
    expect(ruHtml).toContain("is-collapsed");
    expect(ruHtml).toContain("Обзор");
    expect(ruHtml).toContain("Настройки");
  });

  it("keeps EN and RU translation dictionaries 100% aligned and persists language in localStorage", () => {
    expect(collectLeafKeys(en as unknown as Record<string, unknown>)).toEqual(
      collectLeafKeys(ru as unknown as Record<string, unknown>)
    );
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
});
