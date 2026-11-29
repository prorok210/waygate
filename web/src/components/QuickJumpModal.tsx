import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode
} from "react";
import { createPortal } from "react-dom";
import type { NavTab } from "../appRouteHelpers";
import { useI18n } from "../i18n";
import { SearchIcon } from "./Icons";
import { filterQuickJumpItems, stepQuickJumpIndex } from "./quickJumpHelpers";

export interface QuickJumpEntry {
  id: NavTab;
  groupId: string;
  groupLabel: string;
  label: string;
  icon: ReactNode;
  keywords?: readonly string[];
  badgeCount?: number;
}

export interface QuickJumpModalProps {
  open: boolean;
  activeTab: NavTab;
  items: readonly QuickJumpEntry[];
  onSelect: (tab: NavTab) => void;
  onClose: () => void;
}

function groupFilteredEntries(entries: readonly QuickJumpEntry[]) {
  const groups: Array<{ groupId: string; groupLabel: string; items: QuickJumpEntry[] }> = [];
  for (const item of entries) {
    const last = groups[groups.length - 1];
    if (last && last.groupId === item.groupId) {
      last.items.push(item);
    } else {
      groups.push({ groupId: item.groupId, groupLabel: item.groupLabel, items: [item] });
    }
  }
  return groups;
}

function QuickJumpList({
  listboxId,
  filtered,
  activeTab,
  safeIndex,
  emptyLabel,
  currentLabel,
  onHoverIndex,
  onSelectEntry
}: {
  listboxId: string;
  filtered: readonly QuickJumpEntry[];
  activeTab: NavTab;
  safeIndex: number;
  emptyLabel: string;
  currentLabel: string;
  onHoverIndex: (idx: number) => void;
  onSelectEntry: (tab: NavTab) => void;
}) {
  if (filtered.length === 0) {
    return (
      <div className="wg-cmdk-list" id={listboxId} role="listbox">
        <div className="wg-empty">{emptyLabel}</div>
      </div>
    );
  }

  const indexById = new Map<NavTab, number>();
  filtered.forEach((entry, idx) => indexById.set(entry.id, idx));
  const groups = groupFilteredEntries(filtered);

  return (
    <div className="wg-cmdk-list" id={listboxId} role="listbox">
      {groups.map((group) => (
        <div key={group.groupId}>
          <div className="wg-cmdk-group-label">{group.groupLabel}</div>
          {group.items.map((item) => {
            const flatIndex = indexById.get(item.id) ?? 0;
            const highlighted = flatIndex === safeIndex;
            const isCurrent = item.id === activeTab;
            return (
              <button
                key={item.id}
                id={`${listboxId}-opt-${flatIndex}`}
                type="button"
                role="option"
                aria-selected={highlighted}
                className={`wg-cmdk-item ${highlighted ? "is-highlighted" : ""}`.trim()}
                onMouseEnter={() => onHoverIndex(flatIndex)}
                onClick={() => onSelectEntry(item.id)}
              >
                <span className="wg-cmdk-item-main">
                  <span className="wg-cmdk-item-icon">{item.icon}</span>
                  <span>{item.label}</span>
                </span>
                <span className="wg-cmdk-item-meta">
                  {item.badgeCount && item.badgeCount > 0 ? (
                    <span className="wg-nav-pill">{item.badgeCount}</span>
                  ) : null}
                  {isCurrent ? (
                    <span className="wg-badge wg-badge-accent">{currentLabel}</span>
                  ) : null}
                </span>
              </button>
            );
          })}
        </div>
      ))}
    </div>
  );
}

export function QuickJumpModal({
  open,
  activeTab,
  items,
  onSelect,
  onClose
}: QuickJumpModalProps) {
  const { lang, t } = useI18n();
  const [query, setQuery] = useState("");
  const [highlightedIndex, setHighlightedIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);
  const listboxId = useId();

  const filtered = useMemo(() => filterQuickJumpItems(items, query), [items, query]);
  const safeIndex =
    filtered.length === 0 ? -1 : Math.min(Math.max(highlightedIndex, 0), filtered.length - 1);

  useEffect(() => {
    if (!open) {
      return;
    }
    const previousActive =
      typeof document !== "undefined" ? (document.activeElement as HTMLElement | null) : null;
    inputRef.current?.focus();

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        onClose();
      }
    };
    if (typeof window !== "undefined") {
      window.addEventListener("keydown", onKeyDown);
    }
    return () => {
      if (typeof window !== "undefined") {
        window.removeEventListener("keydown", onKeyDown);
      }
      previousActive?.focus?.();
    };
  }, [open, onClose]);

  if (!open) {
    return null;
  }

  const dialogLabel = lang === "ru" ? "Быстрый переход" : "Quick jump";
  const placeholder = lang === "ru" ? "Перейти к разделу…" : "Jump to section…";
  const emptyLabel = lang === "ru" ? "Разделы не найдены" : "No matching sections";
  const currentLabel = lang === "ru" ? "Текущий" : "Current";
  const navigateHint = lang === "ru" ? "Выбор" : "Navigate";

  function handleSelectEntry(tab: NavTab) {
    setQuery("");
    setHighlightedIndex(0);
    onSelect(tab);
    onClose();
  }

  function handleInputKeyDown(event: ReactKeyboardEvent<HTMLInputElement>) {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      setHighlightedIndex((prev) => stepQuickJumpIndex(prev, filtered.length, 1));
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      setHighlightedIndex((prev) => stepQuickJumpIndex(prev, filtered.length, -1));
    } else if (event.key === "Home") {
      event.preventDefault();
      setHighlightedIndex(filtered.length > 0 ? 0 : -1);
    } else if (event.key === "End") {
      event.preventDefault();
      setHighlightedIndex(filtered.length > 0 ? filtered.length - 1 : -1);
    } else if (event.key === "Enter" && safeIndex >= 0 && filtered[safeIndex]) {
      event.preventDefault();
      handleSelectEntry(filtered[safeIndex].id);
    }
  }

  const activeDescendant = safeIndex >= 0 ? `${listboxId}-opt-${safeIndex}` : undefined;

  const dialog = (
    <div
      className="wg-cmdk-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={dialogLabel}
      onClick={(event) => {
        if (event.target === event.currentTarget) {
          onClose();
        }
      }}
    >
      <div className="wg-cmdk-dialog">
        <div className="wg-cmdk-input-wrap">
          <SearchIcon size={15} />
          <input
            ref={inputRef}
            type="text"
            className="wg-cmdk-input"
            role="combobox"
            aria-expanded="true"
            aria-controls={listboxId}
            aria-activedescendant={activeDescendant}
            aria-label={placeholder}
            placeholder={placeholder}
            value={query}
            onChange={(event) => {
              setQuery(event.target.value);
              setHighlightedIndex(0);
            }}
            onKeyDown={handleInputKeyDown}
          />
          <kbd className="wg-kbd">Esc</kbd>
        </div>

        <QuickJumpList
          listboxId={listboxId}
          filtered={filtered}
          activeTab={activeTab}
          safeIndex={safeIndex}
          emptyLabel={emptyLabel}
          currentLabel={currentLabel}
          onHoverIndex={setHighlightedIndex}
          onSelectEntry={handleSelectEntry}
        />

        <div className="wg-cmdk-footer">
          <div className="wg-cmdk-hints">
            <span className="wg-cmdk-hint">
              <kbd className="wg-kbd">↑↓</kbd> {navigateHint}
            </span>
            <span className="wg-cmdk-hint">
              <kbd className="wg-kbd">↵</kbd> {t("common.open")}
            </span>
          </div>
          <span className="wg-cmdk-hint">
            <kbd className="wg-kbd">Esc</kbd> {t("common.close")}
          </span>
        </div>
      </div>
    </div>
  );

  if (typeof document !== "undefined" && document.body) {
    return createPortal(dialog, document.body);
  }
  return dialog;
}
