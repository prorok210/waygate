/// <reference types="vite/client" />

import { describe, expect, it } from "vitest";
import indexHtml from "../index.html?raw";
import packageJsonRaw from "../package.json?raw";

const sourceModules = import.meta.glob(
  ["./**/*.{ts,tsx,css}", "!./**/*.test.{ts,tsx}"],
  {
    query: "?raw",
    import: "default",
    eager: true
  }
) as Record<string, string>;

describe("Web UI static security invariants", () => {
  const allFiles: Array<[string, string]> = [
    ["index.html", indexHtml],
    ...Object.entries(sourceModules)
  ];

  it("discovers all SPA source files for audit", () => {
    expect(allFiles.length).toBeGreaterThanOrEqual(10);
  });

  it("contains zero dangerouslySetInnerHTML, eval, or raw HTML injection sinks", () => {
    const forbidden = [
      "dangerouslySetInnerHTML",
      ".innerHTML",
      ".outerHTML",
      "document.write(",
      "eval(",
      "new Function("
    ];
    for (const [file, content] of allFiles) {
      for (const sink of forbidden) {
        expect(content, `${file} must not use ${sink}`).not.toContain(sink);
      }
    }
  });

  it("contains zero external CDN, font, icon, or analytics links", () => {
    const urlPattern = /https?:\/\/[a-z0-9.-]+/gi;
    const allowedExact = new Set(["http://www.w3.org"]);

    for (const [file, content] of allFiles) {
      const matches = content.match(urlPattern) ?? [];
      for (const match of matches) {
        expect(
          allowedExact.has(match.toLowerCase()),
          `${file} contains disallowed external URL: ${match}`
        ).toBe(true);
      }
    }
  });

  it("keeps package.json runtime dependencies strictly limited to react and react-dom", () => {
    const pkg = JSON.parse(packageJsonRaw) as {
      dependencies?: Record<string, string>;
    };
    expect(Object.keys(pkg.dependencies ?? {}).sort()).toEqual([
      "react",
      "react-dom"
    ]);
  });
});
