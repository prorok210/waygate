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
import {
  computePopoverCoords,
  findTypeaheadMatch,
  handleSelectKeyboard,
  isTriggerVisible,
  resolveInitialHighlight,
  type PopoverCoords,
  type SelectOption
} from "./selectHelpers";

export type { SelectOption };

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
