import { afterEach, describe, expect, it, vi } from "vitest";
import {
  addDaysISO,
  applySidebarCollapsed,
  applyTheme,
  calcUsagePercent,
  detectInitialTheme,
  detectSidebarCollapsed,
  formatBps,
  formatBytes,
  formatChartTooltipTime,
  formatDateTime,
  formatLocalClock,
  formatPercent,
  formatRtt,
  formatShortTime,
  fromDatetimeLocalValue,
  shortHash,
  toDatetimeLocalValue,
  toSafeHttpUrl,
  toSafeSvgDataUri
} from "./format";

describe("formatting helpers", () => {
  it("formats bytes and rates accurately", () => {
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(-5)).toBe("0 B");
    expect(formatBytes(512)).toBe("512 B");
    expect(formatBytes(1024)).toBe("1.00 KiB");
    expect(formatBytes(15 * 1024 * 1024)).toBe("15.0 MiB");
    expect(formatBytes(200 * 1024 * 1024 * 1024)).toBe("200 GiB");
    expect(formatBps(0)).toBe("0 B/s");
    expect(formatBps(2048)).toBe("2.00 KiB/s");
  });

  it("formats percentages, timestamps, rtt, hashes, and usage bars", () => {
    expect(formatPercent(-1)).toBe("0.0%");
    expect(formatPercent(42.34)).toBe("42.3%");
    expect(formatPercent(140)).toBe("100.0%");
    expect(formatRtt(null)).toBe("—");
    expect(formatRtt(28.6)).toBe("29 ms");
    expect(shortHash("")).toBe("—");
    expect(shortHash("abcdef0123456789", 8)).toBe("abcdef01…");
    expect(calcUsagePercent(50, 200)).toBe(25);
    expect(calcUsagePercent(250, 200)).toBe(100);
    expect(calcUsagePercent(10, 0)).toBe(0);
    expect(formatDateTime("2026-05-01T10:15:30Z")).toBe("2026-05-01 10:15:30 UTC");
    expect(formatDateTime(null)).toBe("—");
    expect(formatShortTime(1700000000, "1h")).toMatch(/^\d{2}:\d{2}$/);
    expect(formatShortTime(1700000000, "7d")).toMatch(/^\d{2}-\d{2} \d{2}:00$/);

    const localSample = new Date(1700000000 * 1000);
    const expectedLocalHm = `${String(localSample.getHours()).padStart(2, "0")}:${String(
      localSample.getMinutes()
    ).padStart(2, "0")}`;
    expect(formatShortTime(1700000000, "1h")).toBe(expectedLocalHm);
    expect(formatChartTooltipTime(1700000000, "1h")).toBe(expectedLocalHm);
    expect(formatChartTooltipTime(1700000000, "24h")).toMatch(/^\d{2}\.\d{2} \d{2}:\d{2}$/);
    expect(formatLocalClock(localSample.getTime())).toMatch(/^\d{2}:\d{2}:\d{2}$/);
    expect(formatLocalClock(null)).toBe("");
  });

  it("converts datetime-local and adds expiry days", () => {
    expect(toDatetimeLocalValue("2026-06-15T12:30:00Z")).toBe("2026-06-15T12:30");
    expect(fromDatetimeLocalValue("2026-06-15T12:30")).toBe("2026-06-15T12:30:00.000Z");
    expect(fromDatetimeLocalValue("2026-06-15T12:30:45")).toBe("2026-06-15T12:30:45.000Z");
    expect(fromDatetimeLocalValue("2026-06-15T12:30:45.250")).toBe("2026-06-15T12:30:45.250Z");
    expect(fromDatetimeLocalValue("2026-06-15T12:30:45Z")).toBe("2026-06-15T12:30:45.000Z");
    expect(fromDatetimeLocalValue("2026-06-15T15:30:45+03:00")).toBe(
      "2026-06-15T12:30:45.000Z"
    );
    expect(fromDatetimeLocalValue("")).toBeNull();
    expect(fromDatetimeLocalValue("invalid-datetime")).toBeNull();

    const futureBase = "2099-01-01T00:00:00.000Z";
    const extended = addDaysISO(futureBase, 30);
    expect(extended).toBe("2099-01-31T00:00:00.000Z");
  });
});

describe("theme detection and persistence", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("reads persisted theme from localStorage and applies data-theme attribute", () => {
    const store = new Map<string, string>();
    const attrs = new Map<string, string>();

    vi.stubGlobal("window", {
      localStorage: {
        getItem: (k: string) => store.get(k) ?? null,
        setItem: (k: string, v: string) => {
          store.set(k, v);
        }
      },
      matchMedia: () => ({ matches: false })
    });
    vi.stubGlobal("document", {
      documentElement: {
        setAttribute: (k: string, v: string) => {
          attrs.set(k, v);
        }
      }
    });

    expect(detectInitialTheme()).toBe("dark");
    applyTheme("light");
    expect(attrs.get("data-theme")).toBe("light");
    expect(store.get("waygate.theme")).toBe("light");
    expect(detectInitialTheme()).toBe("light");
  });

  it("falls back to prefers-color-scheme: light when no localStorage value exists", () => {
    vi.stubGlobal("window", {
      localStorage: {
        getItem: () => null,
        setItem: () => undefined
      },
      matchMedia: (q: string) => ({ matches: q === "(prefers-color-scheme: light)" })
    });

    expect(detectInitialTheme()).toBe("light");
  });

  it("persists collapsed sidebar preference in localStorage", () => {
    const store = new Map<string, string>();
    vi.stubGlobal("window", {
      localStorage: {
        getItem: (k: string) => store.get(k) ?? null,
        setItem: (k: string, v: string) => {
          store.set(k, v);
        }
      }
    });

    expect(detectSidebarCollapsed()).toBe(false);
    applySidebarCollapsed(true);
    expect(store.get("waygate.sidebar.collapsed")).toBe("1");
    expect(detectSidebarCollapsed()).toBe(true);
  });
});

describe("XSS-safe SVG QR and URL validation", () => {
  it("accepts clean QR SVG with standard W3C namespace and optional XML preamble", () => {
    const validQr =
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29" width="240" height="240"><rect width="100%" height="100%" fill="#ffffff"/><path fill="#000000" d="M4 4h7v1h-7z"/></svg>';
    const uri = toSafeSvgDataUri(validQr);
    expect(uri).not.toBeNull();
    expect(uri?.startsWith("data:image/svg+xml;charset=utf-8,")).toBe(true);

    const withXmlDecl = `<?xml version="1.0" encoding="UTF-8"?>\n${validQr}`;
    expect(toSafeSvgDataUri(withXmlDecl)).not.toBeNull();
  });

  it("rejects malicious SVG payloads with scripts, event handlers, foreignObject, or external refs", () => {
    const payloads = [
      "<svg><script>alert(1)</script></svg>",
      '<svg onload="alert(1)"><rect/></svg>',
      '<svg/onerror="alert(1)"><rect/></svg>',
      "<svg><foreignObject><body><iframe src='https://example.com'></iframe></body></foreignObject></svg>",
      '<svg><use href="https://example.com/x.svg#a"/></svg>',
      '<svg><a xlink:href="javascript:alert(1)"><rect/></a></svg>',
      '<svg><image href="data:image/png;base64,AAAA"/></svg>',
      '<!DOCTYPE svg [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><svg>&xxe;</svg>',
      '<svg style="background:url(https://example.com/a.png)"><rect/></svg>',
      "not an svg"
    ];
    for (const payload of payloads) {
      expect(toSafeSvgDataUri(payload)).toBeNull();
    }
  });

  it("allows only http/https URLs in toSafeHttpUrl", () => {
    expect(toSafeHttpUrl("https://sub.example.com/s/test-token")).toBe(
      "https://sub.example.com/s/test-token"
    );
    expect(toSafeHttpUrl("http://127.0.0.1:8091/s/test-token")).toBe(
      "http://127.0.0.1:8091/s/test-token"
    );
    expect(toSafeHttpUrl("javascript:alert(1)")).toBeNull();
    expect(toSafeHttpUrl("data:text/html,<script>alert(1)</script>")).toBeNull();
    expect(toSafeHttpUrl("vbscript:msgbox(1)")).toBeNull();
    expect(toSafeHttpUrl("")).toBeNull();
  });
});
