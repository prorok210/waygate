import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  type RefObject
} from "react";
import { createPortal } from "react-dom";
import { useI18n } from "../i18n";
import { MoreHorizontalIcon } from "./Icons";

export interface DropdownMenuItem {
  id: string;
  label: string;
  icon?: ReactNode;
  onSelect: () => void;
  danger?: boolean;
  disabled?: boolean;
  dividerBefore?: boolean;
}

interface DropdownMenuProps {
  items: DropdownMenuItem[];
  ariaLabel?: string;
  defaultOpen?: boolean;
}

interface MenuCoords {
  top?: number;
  bottom?: number;
  left?: number;
  right?: number;
  minWidth: number;
  maxHeight: number;
  openUpward: boolean;
}

const MENU_MIN_WIDTH = 196;

function computeMenuCoords(triggerEl: HTMLElement, itemCount: number): MenuCoords {
  const rect = triggerEl.getBoundingClientRect();
  const viewportW = window.innerWidth;
  const viewportH = window.innerHeight;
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

function findNextEnabledItem(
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

function findEdgeEnabledItem(items: DropdownMenuItem[], fromEnd: boolean): number {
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

function useDropdownPortalEffects(
  open: boolean,
  itemCount: number,
  triggerRef: RefObject<HTMLButtonElement | null>,
  menuRef: RefObject<HTMLDivElement | null>,
  onClose: (restoreFocus?: boolean) => void,
  onCoords: (coords: MenuCoords) => void
) {
  useEffect(() => {
    if (!open || typeof window === "undefined" || typeof document === "undefined") {
      return;
    }

    const updatePosition = () => {
      if (triggerRef.current) {
        onCoords(computeMenuCoords(triggerRef.current, itemCount));
      }
    };
    updatePosition();

    const handlePointerDown = (event: PointerEvent) => {
      const target = event.target as Node | null;
      if (!target) {
        return;
      }
      if (triggerRef.current?.contains(target) || menuRef.current?.contains(target)) {
        return;
      }
      onClose(false);
    };

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        onClose(true);
      }
    };

    const handleScroll = (event: Event) => {
      const target = event.target as Node | null;
      if (target && menuRef.current?.contains(target)) {
        return;
      }
      if (!triggerRef.current) {
        onClose(false);
        return;
      }
      const rect = triggerRef.current.getBoundingClientRect();
      if (
        rect.bottom <= 0 ||
        rect.top >= window.innerHeight ||
        rect.right <= 0 ||
        rect.left >= window.innerWidth
      ) {
        onClose(false);
        return;
      }
      updatePosition();
    };

    document.addEventListener("pointerdown", handlePointerDown);
    document.addEventListener("keydown", handleKeyDown, true);
    window.addEventListener("resize", updatePosition);
    window.addEventListener("scroll", handleScroll, true);
    return () => {
      document.removeEventListener("pointerdown", handlePointerDown);
      document.removeEventListener("keydown", handleKeyDown, true);
      window.removeEventListener("resize", updatePosition);
      window.removeEventListener("scroll", handleScroll, true);
    };
  }, [open, itemCount, triggerRef, menuRef, onClose, onCoords]);
}

function DropdownMenuList({
  menuId,
  items,
  coords,
  highlightedIndex,
  menuRef,
  onHoverIndex,
  onSelectItem,
  onKeyDown
}: {
  menuId: string;
  items: DropdownMenuItem[];
  coords: MenuCoords | null;
  highlightedIndex: number;
  menuRef: RefObject<HTMLDivElement | null>;
  onHoverIndex: (idx: number) => void;
  onSelectItem: (item: DropdownMenuItem) => void;
  onKeyDown: (event: ReactKeyboardEvent<HTMLDivElement>) => void;
}) {
  const style: CSSProperties | undefined = coords
    ? {
        position: "fixed",
        top: coords.top !== undefined ? `${coords.top}px` : undefined,
        bottom: coords.bottom !== undefined ? `${coords.bottom}px` : undefined,
        left: coords.left !== undefined ? `${coords.left}px` : undefined,
        right: coords.right !== undefined ? `${coords.right}px` : undefined,
        minWidth: `${coords.minWidth}px`,
        maxWidth: "calc(100vw - 16px)",
        maxHeight: `${coords.maxHeight}px`
      }
    : undefined;

  const activeDescendant =
    highlightedIndex >= 0 && items[highlightedIndex]
      ? `${menuId}-item-${highlightedIndex}`
      : undefined;

  const menuEl = (
    <div
      ref={menuRef}
      id={menuId}
      role="menu"
      tabIndex={-1}
      aria-activedescendant={activeDescendant}
      className={`wg-dropdown-menu ${coords?.openUpward ? "is-upward" : ""}`}
      style={style}
      onKeyDown={onKeyDown}
    >
      {items.map((item, idx) => (
        <div key={item.id}>
          {item.dividerBefore ? (
            <div className="wg-dropdown-divider" role="separator" />
          ) : null}
          <button
            id={`${menuId}-item-${idx}`}
            type="button"
            role="menuitem"
            tabIndex={-1}
            className={`wg-dropdown-item ${item.danger ? "is-danger" : ""} ${
              highlightedIndex === idx ? "is-highlighted" : ""
            }`}
            disabled={item.disabled}
            onMouseEnter={() => {
              if (!item.disabled) {
                onHoverIndex(idx);
              }
            }}
            onClick={() => onSelectItem(item)}
          >
            {item.icon ? <span className="wg-dropdown-item-icon">{item.icon}</span> : null}
            <span>{item.label}</span>
          </button>
        </div>
      ))}
    </div>
  );

  if (typeof document !== "undefined" && document.body) {
    return createPortal(menuEl, document.body);
  }
  return menuEl;
}

export function DropdownMenu({ items, ariaLabel, defaultOpen = false }: DropdownMenuProps) {
  const { t } = useI18n();
  const [open, setOpen] = useState(defaultOpen);
  const [coords, setCoords] = useState<MenuCoords | null>(null);
  const [highlightedIndex, setHighlightedIndex] = useState(-1);
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const menuRef = useRef<HTMLDivElement | null>(null);
  const menuId = useId();

  const closeMenu = useCallback((restoreFocus = false) => {
    setOpen(false);
    setHighlightedIndex(-1);
    if (restoreFocus) {
      triggerRef.current?.focus();
    }
  }, []);

  const openMenu = useCallback(() => {
    if (triggerRef.current && typeof window !== "undefined") {
      setCoords(computeMenuCoords(triggerRef.current, items.length));
    }
    setHighlightedIndex(findNextEnabledItem(items, -1, 1));
    setOpen(true);
  }, [items]);

  useDropdownPortalEffects(open, items.length, triggerRef, menuRef, closeMenu, setCoords);

  useEffect(() => {
    if (open && menuRef.current) {
      menuRef.current.focus({ preventScroll: true });
    }
  }, [open]);

  function handleSelectItem(item: DropdownMenuItem) {
    if (item.disabled) {
      return;
    }
    // Restore focus to trigger before invoking action so both in-place actions and modals keep valid focus origin.
    closeMenu(true);
    item.onSelect();
  }

  function handleTriggerKeyDown(event: ReactKeyboardEvent<HTMLButtonElement>) {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (!open) {
        openMenu();
      }
    }
  }

  function handleMenuKeyDown(event: ReactKeyboardEvent<HTMLDivElement>) {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      setHighlightedIndex((prev) => findNextEnabledItem(items, prev, 1));
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      setHighlightedIndex((prev) => findNextEnabledItem(items, prev < 0 ? 0 : prev, -1));
    } else if (event.key === "Home") {
      event.preventDefault();
      setHighlightedIndex(findEdgeEnabledItem(items, false));
    } else if (event.key === "End") {
      event.preventDefault();
      setHighlightedIndex(findEdgeEnabledItem(items, true));
    } else if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      if (highlightedIndex >= 0 && items[highlightedIndex]) {
        handleSelectItem(items[highlightedIndex]);
      }
    } else if (event.key === "Tab") {
      closeMenu(true);
    }
  }

  return (
    <div className="wg-dropdown">
      <button
        ref={triggerRef}
        type="button"
        className={`wg-btn wg-btn-sm wg-btn-icon ${open ? "is-active" : ""}`}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        aria-label={ariaLabel ?? t("common.moreActions")}
        title={ariaLabel ?? t("common.moreActions")}
        onClick={() => (open ? closeMenu(false) : openMenu())}
        onKeyDown={handleTriggerKeyDown}
      >
        <MoreHorizontalIcon size={15} />
      </button>

      {open ? (
        <DropdownMenuList
          menuId={menuId}
          items={items}
          coords={coords}
          highlightedIndex={highlightedIndex}
          menuRef={menuRef}
          onHoverIndex={setHighlightedIndex}
          onSelectItem={handleSelectItem}
          onKeyDown={handleMenuKeyDown}
        />
      ) : null}
    </div>
  );
}
