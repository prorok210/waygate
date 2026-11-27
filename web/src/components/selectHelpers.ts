import type { KeyboardEvent as ReactKeyboardEvent } from "react";

export interface SelectOption {
  value: string;
  label: string;
  description?: string;
  badge?: string;
  disabled?: boolean;
}

export interface PopoverCoords {
  top?: number;
  bottom?: number;
  left: number;
  minWidth: number;
  maxHeight: number;
  openUpward: boolean;
}

export function findNextEnabledIndex(
  options: SelectOption[],
  startIndex: number,
  step: 1 | -1
): number {
  const len = options.length;
  if (len === 0) {
    return -1;
  }
  for (let offset = 1; offset <= len; offset += 1) {
    const idx = (startIndex + step * offset + len) % len;
    if (!options[idx].disabled) {
      return idx;
    }
  }
  return -1;
}

export function findEdgeEnabledIndex(options: SelectOption[], fromEnd: boolean): number {
  if (fromEnd) {
    for (let i = options.length - 1; i >= 0; i -= 1) {
      if (!options[i].disabled) {
        return i;
      }
    }
    return -1;
  }
  return options.findIndex((o) => !o.disabled);
}

export function isScrollableOverflow(overflowValue: string): boolean {
  return (
    overflowValue === "auto" ||
    overflowValue === "scroll" ||
    overflowValue === "hidden" ||
    overflowValue === "clip"
  );
}

export function isTriggerVisible(triggerEl: HTMLElement): boolean {
  const rect = triggerEl.getBoundingClientRect();
  if (
    rect.bottom <= 0 ||
    rect.top >= window.innerHeight ||
    rect.right <= 0 ||
    rect.left >= window.innerWidth
  ) {
    return false;
  }
  let parent = triggerEl.parentElement;
  while (parent && parent !== document.body && parent !== document.documentElement) {
    const style = window.getComputedStyle(parent);
    if (isScrollableOverflow(style.overflowY) || isScrollableOverflow(style.overflowX)) {
      const pRect = parent.getBoundingClientRect();
      if (
        rect.bottom <= pRect.top + 4 ||
        rect.top >= pRect.bottom - 4 ||
        rect.right <= pRect.left ||
        rect.left >= pRect.right
      ) {
        return false;
      }
    }
    parent = parent.parentElement;
  }
  return true;
}

export function computePopoverCoords(
  triggerEl: HTMLElement,
  optionCount: number
): PopoverCoords {
  const rect = triggerEl.getBoundingClientRect();
  const viewportW = window.innerWidth;
  const viewportH = window.innerHeight;
  const margin = 8;
  const gap = 5;
  const estHeight = Math.min(264, Math.max(46, optionCount * 38 + 12));
  const spaceBelow = Math.max(0, viewportH - rect.bottom - margin - gap);
  const spaceAbove = Math.max(0, rect.top - margin - gap);
  const openUpward = spaceBelow < estHeight && spaceAbove > spaceBelow;
  const minWidth = Math.max(rect.width, 168);
  const clampedLeft = Math.max(margin, Math.min(rect.left, viewportW - minWidth - margin));
  const availSpace = openUpward ? spaceAbove : spaceBelow;
  const availHeight = Math.max(72, Math.min(280, availSpace));

  if (openUpward) {
    return {
      bottom: Math.max(margin, viewportH - rect.top + gap),
      left: clampedLeft,
      minWidth,
      maxHeight: availHeight,
      openUpward: true
    };
  }
  return {
    top: Math.max(margin, rect.bottom + gap),
    left: clampedLeft,
    minWidth,
    maxHeight: availHeight,
    openUpward: false
  };
}

export function resolveInitialHighlight(
  options: SelectOption[],
  selectedIndex: number,
  preferIndex?: number
): number {
  if (preferIndex !== undefined && preferIndex >= 0 && !options[preferIndex]?.disabled) {
    return preferIndex;
  }
  if (selectedIndex >= 0 && !options[selectedIndex]?.disabled) {
    return selectedIndex;
  }
  return findEdgeEnabledIndex(options, false);
}

export function findTypeaheadMatch(
  options: SelectOption[],
  query: string,
  startFrom: number
): number {
  const len = options.length;
  for (let offset = 0; offset < len; offset += 1) {
    const idx = (startFrom + offset) % len;
    const opt = options[idx];
    if (!opt.disabled && opt.label.toLocaleLowerCase().startsWith(query)) {
      return idx;
    }
  }
  return -1;
}

export interface SelectKeyContext {
  open: boolean;
  options: SelectOption[];
  highlightedIndex: number;
  openMenu: (preferIndex?: number) => void;
  closeMenu: (restoreFocus?: boolean) => void;
  selectOption: (opt: SelectOption) => void;
  setHighlightedIndex: (updater: number | ((prev: number) => number)) => void;
  onTypeahead: (ch: string) => void;
}

function handleArrowNavigation(
  key: "ArrowDown" | "ArrowUp" | "Home" | "End",
  event: Pick<ReactKeyboardEvent<HTMLButtonElement>, "preventDefault">,
  ctx: SelectKeyContext
) {
  if (key === "ArrowDown") {
    event.preventDefault();
    if (!ctx.open) {
      ctx.openMenu();
    } else {
      ctx.setHighlightedIndex((prev) => findNextEnabledIndex(ctx.options, prev, 1));
    }
    return;
  }
  if (key === "ArrowUp") {
    event.preventDefault();
    if (!ctx.open) {
      ctx.openMenu(findEdgeEnabledIndex(ctx.options, true));
    } else {
      ctx.setHighlightedIndex((prev) =>
        findNextEnabledIndex(ctx.options, prev < 0 ? 0 : prev, -1)
      );
    }
    return;
  }
  if (ctx.open) {
    event.preventDefault();
    ctx.setHighlightedIndex(findEdgeEnabledIndex(ctx.options, key === "End"));
  }
}

export type SelectKeyEventLike = Pick<
  ReactKeyboardEvent<HTMLButtonElement>,
  "key" | "ctrlKey" | "metaKey" | "altKey" | "preventDefault" | "stopPropagation"
>;

export function handleSelectKeyboard(event: SelectKeyEventLike, ctx: SelectKeyContext) {
  const { key } = event;
  if (key === "ArrowDown" || key === "ArrowUp" || key === "Home" || key === "End") {
    handleArrowNavigation(key, event, ctx);
    return;
  }
  if (key === "Enter" || key === " ") {
    event.preventDefault();
    if (!ctx.open) {
      ctx.openMenu();
    } else if (ctx.highlightedIndex >= 0 && ctx.options[ctx.highlightedIndex]) {
      ctx.selectOption(ctx.options[ctx.highlightedIndex]);
    }
    return;
  }
  if (key === "Escape" && ctx.open) {
    event.preventDefault();
    event.stopPropagation();
    ctx.closeMenu(true);
    return;
  }
  if (key === "Tab" && ctx.open) {
    ctx.closeMenu(false);
    return;
  }
  if (key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) {
    ctx.onTypeahead(key);
  }
}
