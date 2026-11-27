import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent as ReactKeyboardEvent,
  type RefObject
} from "react";
import { createPortal } from "react-dom";
import { CheckIcon, ChevronDownIcon } from "./Icons";

export interface SelectOption {
  value: string;
  label: string;
  description?: string;
  badge?: string;
  disabled?: boolean;
}

export interface SelectProps {
  id?: string;
  value: string;
  options: SelectOption[];
  onChange: (value: string) => void;
  placeholder?: string;
  ariaLabel?: string;
  disabled?: boolean;
  required?: boolean;
  autoWidth?: boolean;
  className?: string;
}

interface PopoverCoords {
  top?: number;
  bottom?: number;
  left: number;
  minWidth: number;
  maxHeight: number;
  openUpward: boolean;
}

function findNextEnabledIndex(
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

function findEdgeEnabledIndex(options: SelectOption[], fromEnd: boolean): number {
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

function isScrollableOverflow(overflowValue: string): boolean {
  return (
    overflowValue === "auto" ||
    overflowValue === "scroll" ||
    overflowValue === "hidden" ||
    overflowValue === "clip"
  );
}

function isTriggerVisible(triggerEl: HTMLElement): boolean {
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

function computePopoverCoords(triggerEl: HTMLElement, optionCount: number): PopoverCoords {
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

function isAssociatedLabelTarget(target: Node, triggerEl: HTMLButtonElement | null): boolean {
  if (!triggerEl || !(target instanceof Element)) {
    return false;
  }
  const label = target.closest("label");
  return label !== null && label.control === triggerEl;
}

function useSelectPopoverEffects(
  open: boolean,
  optionCount: number,
  highlightedIndex: number,
  triggerRef: RefObject<HTMLButtonElement | null>,
  popoverRef: RefObject<HTMLDivElement | null>,
  onClose: (restoreFocus?: boolean) => void,
  onUpdateCoords: (coords: PopoverCoords) => void
) {
  useEffect(() => {
    if (!open || typeof document === "undefined") {
      return;
    }
    const handlePointerDown = (event: PointerEvent) => {
      const target = event.target as Node;
      if (
        triggerRef.current?.contains(target) ||
        popoverRef.current?.contains(target) ||
        isAssociatedLabelTarget(target, triggerRef.current)
      ) {
        return;
      }
      onClose(false);
    };
    const handleCaptureEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        onClose(true);
      }
    };
    const handleReposition = (event: Event) => {
      if (event.type === "scroll" && popoverRef.current?.contains(event.target as Node)) {
        return;
      }
      if (!triggerRef.current || !isTriggerVisible(triggerRef.current)) {
        onClose(false);
        return;
      }
      onUpdateCoords(computePopoverCoords(triggerRef.current, optionCount));
    };
    document.addEventListener("pointerdown", handlePointerDown);
    window.addEventListener("keydown", handleCaptureEscape, true);
    window.addEventListener("resize", handleReposition);
    window.addEventListener("scroll", handleReposition, true);
    return () => {
      document.removeEventListener("pointerdown", handlePointerDown);
      window.removeEventListener("keydown", handleCaptureEscape, true);
      window.removeEventListener("resize", handleReposition);
      window.removeEventListener("scroll", handleReposition, true);
    };
  }, [onClose, onUpdateCoords, open, optionCount, popoverRef, triggerRef]);

  useEffect(() => {
    if (!open || highlightedIndex < 0 || !popoverRef.current) {
      return;
    }
    const item =
      popoverRef.current.querySelectorAll<HTMLElement>('[role="option"]')[highlightedIndex];
    if (item && typeof item.scrollIntoView === "function") {
      item.scrollIntoView({ block: "nearest" });
    }
  }, [highlightedIndex, open, popoverRef]);
}

interface SelectKeyContext {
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
  event: ReactKeyboardEvent<HTMLButtonElement>,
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

function handleSelectKeyboard(
  event: ReactKeyboardEvent<HTMLButtonElement>,
  ctx: SelectKeyContext
) {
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

function SelectPopoverList({
  listboxId,
  ariaLabel,
  options,
  value,
  highlightedIndex,
  coords,
  popoverRef,
  onHighlight,
  onSelect
}: {
  listboxId: string;
  ariaLabel?: string;
  options: SelectOption[];
  value: string;
  highlightedIndex: number;
  coords: PopoverCoords;
  popoverRef: RefObject<HTMLDivElement | null>;
  onHighlight: (idx: number) => void;
  onSelect: (opt: SelectOption) => void;
}) {
  const style: CSSProperties = {
    position: "fixed",
    left: coords.left,
    minWidth: coords.minWidth,
    maxWidth: "min(380px, calc(100vw - 16px))",
    maxHeight: coords.maxHeight,
    ...(coords.openUpward ? { bottom: coords.bottom } : { top: coords.top })
  };

  return (
    <div
      ref={popoverRef}
      id={listboxId}
      role="listbox"
      aria-label={ariaLabel}
      className={`wg-select-popover ${coords.openUpward ? "is-upward" : ""}`}
      style={style}
    >
      {options.length === 0 ? (
        <div className="wg-select-empty">—</div>
      ) : (
        options.map((opt, idx) => {
          const isSelected = opt.value === value;
          const isHighlighted = idx === highlightedIndex;
          return (
            <button
              key={`${opt.value}-${idx}`}
              id={`${listboxId}-opt-${idx}`}
              type="button"
              role="option"
              data-value={opt.value}
              aria-selected={isSelected}
              disabled={opt.disabled}
              className={`wg-select-option ${isSelected ? "is-selected" : ""} ${isHighlighted ? "is-highlighted" : ""}`}
              onMouseEnter={() => {
                if (!opt.disabled) {
                  onHighlight(idx);
                }
              }}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => onSelect(opt)}
            >
              <span className="wg-select-option-main">
                <span className="wg-select-option-label">{opt.label}</span>
                {opt.description ? (
                  <span className="wg-select-option-desc">{opt.description}</span>
                ) : null}
              </span>
              <span className="wg-select-option-meta">
                {opt.badge ? (
                  <span className="wg-badge wg-select-badge">{opt.badge}</span>
                ) : null}
                {isSelected ? (
                  <span className="wg-select-check" aria-hidden="true">
                    <CheckIcon size={14} />
                  </span>
                ) : null}
              </span>
            </button>
          );
        })
      )}
    </div>
  );
}

function resolveInitialHighlight(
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

function findTypeaheadMatch(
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

function useSelectTypeahead(
  options: SelectOption[],
  open: boolean,
  highlightedIndex: number,
  openMenu: (preferIndex?: number) => void,
  setHighlightedIndex: (idx: number) => void
) {
  const typeaheadRef = useRef<{ query: string; timer: ReturnType<typeof setTimeout> | null }>({
    query: "",
    timer: null
  });

  useEffect(() => {
    const ref = typeaheadRef.current;
    return () => {
      if (ref.timer) {
        clearTimeout(ref.timer);
      }
    };
  }, []);

  return useCallback(
    (ch: string) => {
      const ta = typeaheadRef.current;
      const lower = ch.toLocaleLowerCase();
      const repeatedSameChar =
        ta.query.length > 0 && ta.query.split("").every((c) => c === lower);
      ta.query += lower;
      if (ta.timer) {
        clearTimeout(ta.timer);
      }
      ta.timer = setTimeout(() => {
        ta.query = "";
      }, 500);
      const searchQuery = repeatedSameChar ? lower : ta.query;
      const startFrom = repeatedSameChar && highlightedIndex >= 0 ? highlightedIndex + 1 : 0;
      const matchIdx = findTypeaheadMatch(options, searchQuery, startFrom);
      if (matchIdx >= 0) {
        if (!open) {
          openMenu(matchIdx);
        } else {
          setHighlightedIndex(matchIdx);
        }
      }
    },
    [highlightedIndex, open, openMenu, options, setHighlightedIndex]
  );
}

function SelectHiddenListbox({
  listboxId,
  ariaLabel,
  options,
  value
}: {
  listboxId: string;
  ariaLabel?: string;
  options: SelectOption[];
  value: string;
}) {
  return (
    <div id={listboxId} role="listbox" hidden aria-label={ariaLabel}>
      {options.map((opt, idx) => (
        <div
          key={`${opt.value}-${idx}`}
          role="option"
          data-value={opt.value}
          aria-selected={opt.value === value}
        >
          {opt.label}
          {opt.badge ? ` (${opt.badge})` : ""}
        </div>
      ))}
    </div>
  );
}

function SelectTriggerButton({
  triggerRef,
  id,
  open,
  listboxId,
  activeOptionId,
  ariaLabel,
  required,
  invalid,
  disabled,
  isPlaceholder,
  displayLabel,
  badge,
  onClick,
  onKeyDown
}: {
  triggerRef: RefObject<HTMLButtonElement | null>;
  id?: string;
  open: boolean;
  listboxId: string;
  activeOptionId?: string;
  ariaLabel?: string;
  required: boolean;
  invalid: boolean;
  disabled: boolean;
  isPlaceholder: boolean;
  displayLabel: string;
  badge?: string;
  onClick: () => void;
  onKeyDown: (event: ReactKeyboardEvent<HTMLButtonElement>) => void;
}) {
  return (
    <button
      ref={triggerRef}
      id={id}
      type="button"
      role="combobox"
      aria-haspopup="listbox"
      aria-expanded={open}
      aria-controls={listboxId}
      aria-activedescendant={activeOptionId}
      aria-label={ariaLabel}
      aria-required={required || undefined}
      aria-invalid={invalid || undefined}
      disabled={disabled}
      className={`wg-select-trigger ${open ? "is-open" : ""} ${isPlaceholder ? "is-placeholder" : ""} ${invalid ? "is-invalid" : ""}`.trim()}
      onClick={onClick}
      onKeyDown={onKeyDown}
    >
      <span className="wg-select-trigger-text">{displayLabel}</span>
      {badge ? <span className="wg-badge wg-select-badge">{badge}</span> : null}
      <span className={`wg-select-chevron ${open ? "is-open" : ""}`} aria-hidden="true">
        <ChevronDownIcon size={15} />
      </span>
    </button>
  );
}

function SelectRequiredProxy({
  required,
  disabled,
  value,
  triggerRef,
  onInvalid
}: {
  required: boolean;
  disabled: boolean;
  value: string;
  triggerRef: RefObject<HTMLButtonElement | null>;
  onInvalid: () => void;
}) {
  if (!required) {
    return null;
  }
  return (
    <input
      tabIndex={-1}
      aria-hidden="true"
      required
      disabled={disabled}
      value={value}
      onChange={() => undefined}
      onInvalid={onInvalid}
      onFocus={() => triggerRef.current?.focus()}
      className="wg-select-required-proxy"
    />
  );
}

function SelectMenuPortal({
  isOpen,
  coords,
  listboxId,
  ariaLabel,
  options,
  value,
  highlightedIndex,
  popoverRef,
  onHighlight,
  onSelect
}: {
  isOpen: boolean;
  coords: PopoverCoords | null;
  listboxId: string;
  ariaLabel?: string;
  options: SelectOption[];
  value: string;
  highlightedIndex: number;
  popoverRef: RefObject<HTMLDivElement | null>;
  onHighlight: (idx: number) => void;
  onSelect: (opt: SelectOption) => void;
}) {
  if (!isOpen) {
    return (
      <SelectHiddenListbox
        listboxId={listboxId}
        ariaLabel={ariaLabel}
        options={options}
        value={value}
      />
    );
  }
  if (!coords || typeof document === "undefined") {
    return null;
  }
  return createPortal(
    <SelectPopoverList
      listboxId={listboxId}
      ariaLabel={ariaLabel}
      options={options}
      value={value}
      highlightedIndex={highlightedIndex}
      coords={coords}
      popoverRef={popoverRef}
      onHighlight={onHighlight}
      onSelect={onSelect}
    />,
    document.body
  );
}

function useSelectState(disabled: boolean, value: string) {
  const [open, setOpen] = useState(false);
  const [invalid, setInvalid] = useState(false);
  const [prevDisabled, setPrevDisabled] = useState(disabled);
  const [prevValue, setPrevValue] = useState(value);
  const [highlightedIndex, setHighlightedIndex] = useState(-1);
  const [coords, setCoords] = useState<PopoverCoords | null>(null);

  if (disabled !== prevDisabled) {
    setPrevDisabled(disabled);
    if (disabled) {
      setOpen(false);
      setCoords(null);
    }
  }
  if (value !== prevValue) {
    setPrevValue(value);
    setInvalid(false);
  }

  return {
    open,
    setOpen,
    invalid,
    setInvalid,
    highlightedIndex,
    setHighlightedIndex,
    coords,
    setCoords
  };
}

export function Select(props: SelectProps) {
  const {
    id,
    value,
    options,
    onChange,
    placeholder,
    ariaLabel,
    disabled = false,
    required = false,
    autoWidth = false,
    className = ""
  } = props;
  const {
    open,
    setOpen,
    invalid,
    setInvalid,
    highlightedIndex,
    setHighlightedIndex,
    coords,
    setCoords
  } = useSelectState(disabled, value);
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const popoverRef = useRef<HTMLDivElement | null>(null);
  const listboxId = useId();

  const isOpen = open && !disabled;
  const isInvalid = invalid && !value;
  const selectedIndex = options.findIndex((o) => o.value === value);
  const selectedOption = selectedIndex >= 0 ? options[selectedIndex] : null;
  const displayLabel = selectedOption ? selectedOption.label : (placeholder ?? "—");
  const isPlaceholder =
    !selectedOption || (selectedOption.value === "" && Boolean(placeholder));
  const activeOptionId =
    isOpen && highlightedIndex >= 0 ? `${listboxId}-opt-${highlightedIndex}` : undefined;

  const closeMenu = useCallback(
    (restoreFocus = false) => {
      setOpen(false);
      setCoords(null);
      if (restoreFocus) {
        triggerRef.current?.focus();
      }
    },
    [setCoords, setOpen]
  );

  const openMenu = useCallback(
    (preferIndex?: number) => {
      if (disabled || !triggerRef.current) {
        return;
      }
      setHighlightedIndex(resolveInitialHighlight(options, selectedIndex, preferIndex));
      setCoords(computePopoverCoords(triggerRef.current, options.length));
      setOpen(true);
    },
    [disabled, options, selectedIndex, setCoords, setHighlightedIndex, setOpen]
  );

  const selectOption = useCallback(
    (opt: SelectOption) => {
      if (opt.disabled) {
        return;
      }
      if (opt.value) {
        setInvalid(false);
      }
      onChange(opt.value);
      closeMenu(true);
    },
    [closeMenu, onChange, setInvalid]
  );

  useSelectPopoverEffects(
    isOpen,
    options.length,
    highlightedIndex,
    triggerRef,
    popoverRef,
    closeMenu,
    setCoords
  );

  const handleTypeahead = useSelectTypeahead(
    options,
    isOpen,
    highlightedIndex,
    openMenu,
    setHighlightedIndex
  );

  return (
    <div className={`wg-select-wrap ${autoWidth ? "is-auto" : ""} ${className}`.trim()}>
      <SelectTriggerButton
        triggerRef={triggerRef}
        id={id}
        open={isOpen}
        listboxId={listboxId}
        activeOptionId={activeOptionId}
        ariaLabel={ariaLabel}
        required={required}
        invalid={isInvalid}
        disabled={disabled}
        isPlaceholder={isPlaceholder}
        displayLabel={displayLabel}
        badge={selectedOption?.badge}
        onClick={() => (isOpen ? closeMenu(false) : openMenu())}
        onKeyDown={(event) => {
          if (!disabled) {
            handleSelectKeyboard(event, {
              open: isOpen,
              options,
              highlightedIndex,
              openMenu,
              closeMenu,
              selectOption,
              setHighlightedIndex,
              onTypeahead: handleTypeahead
            });
          }
        }}
      />

      <SelectRequiredProxy
        required={required}
        disabled={disabled}
        value={value}
        triggerRef={triggerRef}
        onInvalid={() => setInvalid(true)}
      />

      <SelectMenuPortal
        isOpen={isOpen}
        coords={coords}
        listboxId={listboxId}
        ariaLabel={ariaLabel}
        options={options}
        value={value}
        highlightedIndex={highlightedIndex}
        popoverRef={popoverRef}
        onHighlight={setHighlightedIndex}
        onSelect={selectOption}
      />
    </div>
  );
}
