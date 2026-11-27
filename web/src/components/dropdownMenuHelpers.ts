import type { ReactNode } from "react";

export interface DropdownMenuItem {
  id: string;
  label: string;
  icon?: ReactNode;
  onSelect: () => void;
  danger?: boolean;
  disabled?: boolean;
  dividerBefore?: boolean;
}

export interface MenuCoords {
  top?: number;
  bottom?: number;
  left?: number;
  right?: number;
  minWidth: number;
  maxHeight: number;
  openUpward: boolean;
}

export const MENU_MIN_WIDTH = 196;

export function computeMenuCoords(
  rect: Pick<DOMRect, "top" | "bottom" | "left" | "right">,
  itemCount: number,
  viewportW: number,
  viewportH: number
): MenuCoords {
  const margin = 8;
  const gap = 6;
  const estHeight = Math.min(320, Math.max(48, itemCount * 36 + 16));
  const spaceBelow = Math.max(0, viewportH - rect.bottom - margin - gap);
  const spaceAbove = Math.max(0, rect.top - margin - gap);
  const openUpward = spaceBelow < estHeight && spaceAbove > spaceBelow;
  const availSpace = openUpward ? spaceAbove : spaceBelow;
  const maxHeight = Math.max(88, Math.min(340, availSpace));

  // Right-align to trigger when there is room on the left so wider localized labels never overflow right.
  const canAnchorRight = rect.right >= MENU_MIN_WIDTH + margin;
  const horizontal = canAnchorRight
    ? { right: Math.max(margin, viewportW - rect.right) }
    : { left: Math.max(margin, Math.min(rect.left, viewportW - MENU_MIN_WIDTH - margin)) };

  if (openUpward) {
    return {
      bottom: Math.max(margin, viewportH - rect.top + gap),
      ...horizontal,
      minWidth: MENU_MIN_WIDTH,
      maxHeight,
      openUpward: true
    };
  }
  return {
    top: Math.max(margin, rect.bottom + gap),
    ...horizontal,
    minWidth: MENU_MIN_WIDTH,
    maxHeight,
    openUpward: false
  };
}

export function findNextEnabledItem(
  items: DropdownMenuItem[],
  startIndex: number,
  step: 1 | -1
): number {
  const len = items.length;
  if (len === 0) {
    return -1;
  }
  for (let offset = 1; offset <= len; offset += 1) {
    const idx = (startIndex + step * offset + len) % len;
    if (!items[idx].disabled) {
      return idx;
    }
  }
  return -1;
}

export function findEdgeEnabledItem(items: DropdownMenuItem[], fromEnd: boolean): number {
  if (fromEnd) {
    for (let i = items.length - 1; i >= 0; i -= 1) {
      if (!items[i].disabled) {
        return i;
      }
    }
    return -1;
  }
  return items.findIndex((item) => !item.disabled);
}

export interface MenuKeyHandlers {
  items: DropdownMenuItem[];
  highlightedIndex: number;
  setHighlightedIndex: (updater: number | ((prev: number) => number)) => void;
  onSelectItem: (item: DropdownMenuItem) => void;
  closeMenu: (restoreFocus?: boolean) => void;
}

export function handleDropdownMenuKeyDown(
  event: { key: string; preventDefault: () => void },
  ctx: MenuKeyHandlers
): void {
  if (event.key === "ArrowDown") {
    event.preventDefault();
    ctx.setHighlightedIndex((prev) => findNextEnabledItem(ctx.items, prev, 1));
  } else if (event.key === "ArrowUp") {
    event.preventDefault();
    ctx.setHighlightedIndex((prev) => findNextEnabledItem(ctx.items, prev < 0 ? 0 : prev, -1));
  } else if (event.key === "Home") {
    event.preventDefault();
    ctx.setHighlightedIndex(findEdgeEnabledItem(ctx.items, false));
  } else if (event.key === "End") {
    event.preventDefault();
    ctx.setHighlightedIndex(findEdgeEnabledItem(ctx.items, true));
  } else if (event.key === "Enter" || event.key === " ") {
    event.preventDefault();
    if (ctx.highlightedIndex >= 0 && ctx.items[ctx.highlightedIndex]) {
      ctx.onSelectItem(ctx.items[ctx.highlightedIndex]);
    }
  } else if (event.key === "Tab") {
    ctx.closeMenu(true);
  }
}
