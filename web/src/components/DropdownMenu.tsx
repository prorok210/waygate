import { useEffect, useId, useRef, useState } from "react";
import { useI18n } from "../i18n";
import { MoreHorizontalIcon } from "./Icons";

export interface DropdownMenuItem {
  id: string;
  label: string;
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

export function DropdownMenu({ items, ariaLabel, defaultOpen = false }: DropdownMenuProps) {
  const { t } = useI18n();
  const [open, setOpen] = useState(defaultOpen);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const menuId = useId();

  useEffect(() => {
    if (!open || typeof document === "undefined") {
      return;
    }
    const handlePointerDown = (event: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", handlePointerDown);
    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("mousedown", handlePointerDown);
      document.removeEventListener("keydown", handleKeyDown);
    };
  }, [open]);

  return (
    <div ref={containerRef} className="wg-dropdown">
      <button
        type="button"
        className="wg-btn wg-btn-sm wg-btn-icon"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        aria-label={ariaLabel ?? t("common.moreActions")}
        title={ariaLabel ?? t("common.moreActions")}
        onClick={() => setOpen((prev) => !prev)}
      >
        <MoreHorizontalIcon size={15} />
      </button>

      {open ? (
        <div id={menuId} className="wg-dropdown-menu" role="menu">
          {items.map((item) => (
            <div key={item.id}>
              {item.dividerBefore ? (
                <div className="wg-dropdown-divider" role="separator" />
              ) : null}
              <button
                type="button"
                role="menuitem"
                className={`wg-dropdown-item ${item.danger ? "is-danger" : ""}`}
                disabled={item.disabled}
                onClick={() => {
                  setOpen(false);
                  item.onSelect();
                }}
              >
                {item.label}
              </button>
            </div>
          ))}
        </div>
      ) : null}
    </div>
  );
}
