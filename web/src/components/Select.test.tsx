import { afterEach, describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { Select } from "./Select";
import {
  computePopoverCoords,
  findEdgeEnabledIndex,
  findNextEnabledIndex,
  findTypeaheadMatch,
  handleSelectKeyboard,
  isScrollableOverflow,
  isTriggerVisible,
  resolveInitialHighlight,
  type SelectOption
} from "./selectHelpers";

describe("Select component", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });
  it("renders accessible combobox trigger, selected label, badge, and hidden listbox options", () => {
    const html = renderToStaticMarkup(
      <Select
        id="wg-demo-select"
        ariaLabel="Choose node"
        value="2"
        options={[
          { value: "1", label: "relay-1", badge: "relay" },
          { value: "2", label: "exit-1", badge: "exit", description: "Primary exit" }
        ]}
        onChange={() => undefined}
      />
    );

    expect(html).toContain('id="wg-demo-select"');
    expect(html).toContain('role="combobox"');
    expect(html).toContain('aria-haspopup="listbox"');
    expect(html).toContain('aria-expanded="false"');
    expect(html).toContain('aria-label="Choose node"');
    expect(html).toContain("exit-1");
    expect(html).toContain("wg-select-badge");
    expect(html).toContain('role="listbox"');
    expect(html).toContain('data-value="1"');
    expect(html).toContain('data-value="2"');
    expect(html).toContain('aria-selected="true"');
    expect(html).not.toContain("<select");
  });

  it("renders placeholder styling, disabled state, autoWidth class, and required proxy input", () => {
    const html = renderToStaticMarkup(
      <Select
        id="wg-req-select"
        value=""
        placeholder="Pick an item"
        required
        disabled
        autoWidth
        options={[
          { value: "", label: "Pick an item" },
          { value: "a", label: "Alpha" }
        ]}
        onChange={() => undefined}
      />
    );

    expect(html).toContain("is-placeholder");
    expect(html).toContain("is-auto");
    expect(html).toContain('aria-required="true"');
    expect(html).toContain("wg-select-required-proxy");
    expect(html).toContain("disabled");
  });

  it("handles empty options list gracefully using placeholder fallback", () => {
    const html = renderToStaticMarkup(
      <Select
        value=""
        placeholder="Nothing available"
        options={[]}
        onChange={() => undefined}
      />
    );
    expect(html).toContain("Nothing available");
    expect(html).toContain("is-placeholder");
  });

  it("handles navigation, typeahead, popover coordinate flipping, visibility, and keyboard controls", () => {
    const options: SelectOption[] = [
      { value: "a", label: "Alpha" },
      { value: "b", label: "Beta", disabled: true },
      { value: "g", label: "Gamma" },
      { value: "d", label: "Delta" }
    ];

    expect(findNextEnabledIndex([], 0, 1)).toBe(-1);
    expect(findNextEnabledIndex(options, 0, 1)).toBe(2);
    expect(findNextEnabledIndex(options, 2, -1)).toBe(0);
    expect(findNextEnabledIndex([{ value: "x", label: "X", disabled: true }], 0, 1)).toBe(-1);

    expect(findEdgeEnabledIndex(options, false)).toBe(0);
    expect(findEdgeEnabledIndex(options, true)).toBe(3);
    expect(findEdgeEnabledIndex([{ value: "x", label: "X", disabled: true }], true)).toBe(-1);

    expect(resolveInitialHighlight(options, 2, 3)).toBe(3);
    expect(resolveInitialHighlight(options, 2, 1)).toBe(2);
    expect(resolveInitialHighlight(options, 1)).toBe(0);

    expect(findTypeaheadMatch(options, "g", 0)).toBe(2);
    expect(findTypeaheadMatch(options, "b", 0)).toBe(-1);

    expect(isScrollableOverflow("auto")).toBe(true);
    expect(isScrollableOverflow("hidden")).toBe(true);
    expect(isScrollableOverflow("visible")).toBe(false);

    vi.stubGlobal("window", {
      innerWidth: 1024,
      innerHeight: 600,
      getComputedStyle: () => ({ overflowY: "auto", overflowX: "visible" })
    });
    vi.stubGlobal("document", { body: {}, documentElement: {} });

    const downward = computePopoverCoords(
      {
        getBoundingClientRect: () => ({
          top: 80,
          bottom: 112,
          left: 40,
          right: 240,
          width: 200
        })
      } as HTMLElement,
      4
    );
    expect(downward.openUpward).toBe(false);
    expect(downward.top).toBe(117);

    const upward = computePopoverCoords(
      {
        getBoundingClientRect: () => ({
          top: 520,
          bottom: 552,
          left: 950,
          right: 1010,
          width: 60
        })
      } as HTMLElement,
      5
    );
    expect(upward.openUpward).toBe(true);
    expect(upward.bottom).toBe(85);
    expect(upward.left).toBe(848);

    const visibleTrigger = {
      getBoundingClientRect: () => ({ top: 100, bottom: 132, left: 50, right: 200 }),
      parentElement: {
        getBoundingClientRect: () => ({ top: 0, bottom: 500, left: 0, right: 500 }),
        parentElement: null
      }
    } as unknown as HTMLElement;
    expect(isTriggerVisible(visibleTrigger)).toBe(true);

    const offscreenTrigger = {
      getBoundingClientRect: () => ({ top: -40, bottom: -5, left: 50, right: 200 }),
      parentElement: null
    } as unknown as HTMLElement;
    expect(isTriggerVisible(offscreenTrigger)).toBe(false);

    const clippedTrigger = {
      getBoundingClientRect: () => ({ top: 498, bottom: 530, left: 50, right: 200 }),
      parentElement: {
        getBoundingClientRect: () => ({ top: 0, bottom: 500, left: 0, right: 500 }),
        parentElement: null
      }
    } as unknown as HTMLElement;
    expect(isTriggerVisible(clippedTrigger)).toBe(false);

    let open = false;
    let highlightedIndex = -1;
    const openMenu = vi.fn((idx?: number) => {
      open = true;
      highlightedIndex = idx ?? 0;
    });
    const closeMenu = vi.fn(() => {
      open = false;
    });
    const selectOption = vi.fn();
    const onTypeahead = vi.fn();
    const setHighlightedIndex = (u: number | ((prev: number) => number)) => {
      highlightedIndex = typeof u === "function" ? u(highlightedIndex) : u;
    };

    const mkEvt = (
      key: string,
      mods: { ctrl?: boolean; meta?: boolean; alt?: boolean } = {}
    ) => ({
      key,
      ctrlKey: Boolean(mods.ctrl),
      metaKey: Boolean(mods.meta),
      altKey: Boolean(mods.alt),
      preventDefault: vi.fn(),
      stopPropagation: vi.fn()
    });

    const ctx = {
      get open() {
        return open;
      },
      options,
      get highlightedIndex() {
        return highlightedIndex;
      },
      openMenu,
      closeMenu,
      selectOption,
      setHighlightedIndex,
      onTypeahead
    };

    handleSelectKeyboard(mkEvt("ArrowDown"), ctx);
    expect(openMenu).toHaveBeenCalledTimes(1);
    handleSelectKeyboard(mkEvt("ArrowDown"), ctx);
    expect(highlightedIndex).toBe(2);
    handleSelectKeyboard(mkEvt("End"), ctx);
    expect(highlightedIndex).toBe(3);
    handleSelectKeyboard(mkEvt("Home"), ctx);
    expect(highlightedIndex).toBe(0);
    handleSelectKeyboard(mkEvt("ArrowUp"), ctx);
    expect(highlightedIndex).toBe(3);
    handleSelectKeyboard(mkEvt("Enter"), ctx);
    expect(selectOption).toHaveBeenCalledWith(options[3]);
    handleSelectKeyboard(mkEvt("Escape"), ctx);
    expect(closeMenu).toHaveBeenCalledWith(true);

    open = false;
    handleSelectKeyboard(mkEvt("ArrowUp"), ctx);
    expect(openMenu).toHaveBeenLastCalledWith(3);
    handleSelectKeyboard(mkEvt("Tab"), ctx);
    expect(closeMenu).toHaveBeenLastCalledWith(false);
    handleSelectKeyboard(mkEvt("a"), ctx);
    expect(onTypeahead).toHaveBeenCalledWith("a");
    handleSelectKeyboard(mkEvt("a", { ctrl: true }), ctx);
    expect(onTypeahead).toHaveBeenCalledTimes(1);
  });
});
