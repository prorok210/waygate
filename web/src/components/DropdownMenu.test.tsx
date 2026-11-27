import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { I18nProvider } from "../i18n";
import { DropdownMenu } from "./DropdownMenu";
import {
  computeMenuCoords,
  findEdgeEnabledItem,
  findNextEnabledItem,
  handleDropdownMenuKeyDown,
  type DropdownMenuItem
} from "./dropdownMenuHelpers";

const SAMPLE_ITEMS: DropdownMenuItem[] = [
  { id: "edit", label: "Edit", onSelect: () => undefined },
  { id: "disabled", label: "Disabled", disabled: true, onSelect: () => undefined },
  {
    id: "delete",
    label: "Delete",
    danger: true,
    dividerBefore: true,
    onSelect: () => undefined
  }
];

describe("DropdownMenu & dropdownMenuHelpers", () => {
  it("renders closed and defaultOpen menu markup with ARIA, dividers, icons, disabled and danger items", () => {
    const closedHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <DropdownMenu items={SAMPLE_ITEMS} ariaLabel="More actions (alice)" />
      </I18nProvider>
    );
    expect(closedHtml).toContain('aria-haspopup="menu"');
    expect(closedHtml).toContain('aria-expanded="false"');
    expect(closedHtml).toContain('aria-label="More actions (alice)"');
    expect(closedHtml).not.toContain('role="menu"');

    const openHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <DropdownMenu
          defaultOpen
          items={[
            {
              id: "rename",
              label: "Переименовать",
              icon: <span data-icon="edit" />,
              onSelect: () => undefined
            },
            ...SAMPLE_ITEMS
          ]}
        />
      </I18nProvider>
    );
    expect(openHtml).toContain('aria-expanded="true"');
    expect(openHtml).toContain('aria-label="Дополнительные действия"');
    expect(openHtml).toContain('role="menu"');
    expect(openHtml).toContain('role="menuitem"');
    expect(openHtml).toContain('role="separator"');
    expect(openHtml).toContain("is-danger");
    expect(openHtml).toContain('data-icon="edit"');
    expect(openHtml).toContain("disabled");
  });

  it("computes downward/upward and right/left-anchored menu coordinates with viewport clamping", () => {
    const downwardRight = computeMenuCoords(
      { top: 100, bottom: 132, left: 900, right: 932 },
      4,
      1280,
      800
    );
    expect(downwardRight.openUpward).toBe(false);
    expect(downwardRight.top).toBe(138);
    expect(downwardRight.right).toBe(348);
    expect(downwardRight.left).toBeUndefined();

    const upwardLeft = computeMenuCoords(
      { top: 740, bottom: 772, left: 20, right: 52 },
      6,
      1280,
      800
    );
    expect(upwardLeft.openUpward).toBe(true);
    expect(upwardLeft.bottom).toBe(66);
    expect(upwardLeft.left).toBe(20);
    expect(upwardLeft.right).toBeUndefined();
  });

  it("navigates enabled menu items and handles Arrow/Home/End/Enter/Space/Tab keyboard events", () => {
    expect(findNextEnabledItem([], 0, 1)).toBe(-1);
    expect(findNextEnabledItem(SAMPLE_ITEMS, 0, 1)).toBe(2);
    expect(findNextEnabledItem(SAMPLE_ITEMS, 2, -1)).toBe(0);
    expect(findEdgeEnabledItem(SAMPLE_ITEMS, false)).toBe(0);
    expect(findEdgeEnabledItem(SAMPLE_ITEMS, true)).toBe(2);
    expect(
      findEdgeEnabledItem(
        [{ id: "x", label: "X", disabled: true, onSelect: () => undefined }],
        true
      )
    ).toBe(-1);

    let highlighted = 0;
    const setHighlightedIndex = (updater: number | ((prev: number) => number)) => {
      highlighted = typeof updater === "function" ? updater(highlighted) : updater;
    };
    const onSelectItem = vi.fn();
    const closeMenu = vi.fn();
    const ctx = {
      items: SAMPLE_ITEMS,
      get highlightedIndex() {
        return highlighted;
      },
      setHighlightedIndex,
      onSelectItem,
      closeMenu
    };

    const mkEvent = (key: string) => ({ key, preventDefault: vi.fn() });

    const downEvt = mkEvent("ArrowDown");
    handleDropdownMenuKeyDown(downEvt, ctx);
    expect(downEvt.preventDefault).toHaveBeenCalled();
    expect(highlighted).toBe(2);

    const upEvt = mkEvent("ArrowUp");
    handleDropdownMenuKeyDown(upEvt, ctx);
    expect(highlighted).toBe(0);

    handleDropdownMenuKeyDown(mkEvent("End"), ctx);
    expect(highlighted).toBe(2);

    handleDropdownMenuKeyDown(mkEvent("Home"), ctx);
    expect(highlighted).toBe(0);

    handleDropdownMenuKeyDown(mkEvent("Enter"), ctx);
    expect(onSelectItem).toHaveBeenCalledWith(SAMPLE_ITEMS[0]);

    handleDropdownMenuKeyDown(mkEvent(" "), ctx);
    expect(onSelectItem).toHaveBeenCalledTimes(2);

    handleDropdownMenuKeyDown(mkEvent("Tab"), ctx);
    expect(closeMenu).toHaveBeenCalledWith(true);
  });
});
