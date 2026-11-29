import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { I18nProvider } from "../i18n";
import { AlertIcon, DashboardIcon, ServerIcon } from "./Icons";
import { QuickJumpModal, type QuickJumpEntry } from "./QuickJumpModal";
import { filterQuickJumpItems, stepQuickJumpIndex } from "./quickJumpHelpers";

const SAMPLE_ENTRIES: QuickJumpEntry[] = [
  {
    id: "dashboard",
    groupId: "overview",
    groupLabel: "Overview",
    label: "Dashboard",
    icon: <DashboardIcon size={16} />,
    keywords: ["home", "kpi"]
  },
  {
    id: "alerts",
    groupId: "overview",
    groupLabel: "Overview",
    label: "Alerts",
    icon: <AlertIcon size={16} />,
    keywords: ["incidents", "webhook"],
    badgeCount: 2
  },
  {
    id: "nodes",
    groupId: "infrastructure",
    groupLabel: "Infrastructure",
    label: "Nodes",
    icon: <ServerIcon size={16} />,
    keywords: ["xray", "servers"]
  }
];

describe("QuickJumpModal & quickJumpHelpers", () => {
  it("filters sections by label, group, id, and keywords and wraps navigation indices", () => {
    expect(filterQuickJumpItems(SAMPLE_ENTRIES, "")).toHaveLength(3);
    expect(filterQuickJumpItems(SAMPLE_ENTRIES, "xray").map((i) => i.id)).toEqual(["nodes"]);
    expect(filterQuickJumpItems(SAMPLE_ENTRIES, "overview inc").map((i) => i.id)).toEqual([
      "alerts"
    ]);
    expect(filterQuickJumpItems(SAMPLE_ENTRIES, "nonexistent")).toEqual([]);

    expect(stepQuickJumpIndex(0, 0, 1)).toBe(-1);
    expect(stepQuickJumpIndex(-1, 3, 1)).toBe(0);
    expect(stepQuickJumpIndex(-1, 3, -1)).toBe(2);
    expect(stepQuickJumpIndex(2, 3, 1)).toBe(0);
    expect(stepQuickJumpIndex(0, 3, -1)).toBe(2);
    expect(stepQuickJumpIndex(1, 3, 1)).toBe(2);
  });

  it("renders closed as empty and open as accessible grouped Command-K dialog in EN and RU", () => {
    const closedHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <QuickJumpModal
          open={false}
          activeTab="dashboard"
          items={SAMPLE_ENTRIES}
          onSelect={() => undefined}
          onClose={() => undefined}
        />
      </I18nProvider>
    );
    expect(closedHtml).toBe("");

    const enHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <QuickJumpModal
          open={true}
          activeTab="dashboard"
          items={SAMPLE_ENTRIES}
          onSelect={() => undefined}
          onClose={() => undefined}
        />
      </I18nProvider>
    );
    expect(enHtml).toContain('role="dialog"');
    expect(enHtml).toContain('aria-modal="true"');
    expect(enHtml).toContain('aria-label="Quick jump"');
    expect(enHtml).toContain('role="combobox"');
    expect(enHtml).toContain('role="listbox"');
    expect(enHtml).toContain("Overview");
    expect(enHtml).toContain("Infrastructure");
    expect(enHtml).toContain("Current");
    expect(enHtml).toContain('<span class="wg-nav-pill">2</span>');

    const ruHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <QuickJumpModal
          open={true}
          activeTab="nodes"
          items={[]}
          onSelect={() => undefined}
          onClose={() => undefined}
        />
      </I18nProvider>
    );
    expect(ruHtml).toContain('aria-label="Быстрый переход"');
    expect(ruHtml).toContain("Разделы не найдены");
  });
});
