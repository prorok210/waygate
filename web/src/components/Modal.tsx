import { useEffect, useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useI18n } from "../i18n";
import { CloseIcon } from "./Icons";

interface ModalProps {
  open: boolean;
  title: string;
  onClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
  wide?: boolean;
}

const FOCUSABLE_SELECTOR = [
  "a[href]",
  "button:not([disabled])",
  "input:not([disabled]):not([type='hidden'])",
  "select:not([disabled])",
  "textarea:not([disabled])",
  "[tabindex]:not([tabindex='-1'])"
].join(",");

function getFocusableElements(container: HTMLElement): HTMLElement[] {
  return Array.from(container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter(
    (el) => el.tabIndex >= 0 && (el.offsetParent !== null || el.getClientRects().length > 0)
  );
}

export function Modal({ open, title, onClose, children, footer, wide }: ModalProps) {
  const { t } = useI18n();
  const dialogRef = useRef<HTMLDivElement | null>(null);
  const onCloseRef = useRef(onClose);

  useEffect(() => {
    onCloseRef.current = onClose;
  }, [onClose]);

  useEffect(() => {
    if (!open || typeof window === "undefined") {
      return;
    }
    const previousActive =
      typeof document !== "undefined" ? (document.activeElement as HTMLElement | null) : null;

    if (
      dialogRef.current &&
      typeof document !== "undefined" &&
      !dialogRef.current.contains(document.activeElement)
    ) {
      dialogRef.current.focus();
    }

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !event.defaultPrevented) {
        event.preventDefault();
        event.stopPropagation();
        onCloseRef.current();
        return;
      }
      if (event.key !== "Tab" || !dialogRef.current || typeof document === "undefined") {
        return;
      }
      const focusables = getFocusableElements(dialogRef.current);
      if (focusables.length === 0) {
        event.preventDefault();
        dialogRef.current.focus();
        return;
      }
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const active = document.activeElement as HTMLElement | null;
      if (event.shiftKey) {
        if (
          !active ||
          active === first ||
          active === dialogRef.current ||
          !dialogRef.current.contains(active)
        ) {
          event.preventDefault();
          last.focus();
        }
      } else if (!active || active === last || !dialogRef.current.contains(active)) {
        event.preventDefault();
        first.focus();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      previousActive?.focus?.();
    };
  }, [open]);

  if (!open) {
    return null;
  }

  const content = (
    <div
      className="wg-modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onClick={(event) => {
        if (event.target === event.currentTarget) {
          onCloseRef.current();
        }
      }}
    >
      <div ref={dialogRef} tabIndex={-1} className={`wg-modal ${wide ? "wg-modal-wide" : ""}`}>
        <div className="wg-modal-header">
          <h2>{title}</h2>
          <button
            type="button"
            className="wg-btn wg-btn-icon wg-btn-ghost"
            onClick={() => onCloseRef.current()}
            aria-label={t("common.close")}
          >
            <CloseIcon size={16} />
          </button>
        </div>
        <div>{children}</div>
        {footer ? <div className="wg-modal-footer">{footer}</div> : null}
      </div>
    </div>
  );

  if (typeof document !== "undefined" && document.body) {
    return createPortal(content, document.body);
  }
  return content;
}
