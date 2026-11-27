import { useEffect, useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useI18n } from "../i18n";
import { CloseIcon } from "./Icons";
import {
  computeModalTabTarget,
  isModalFocusable,
  MODAL_FOCUSABLE_SELECTOR
} from "./modalHelpers";

interface ModalProps {
  open: boolean;
  title: string;
  onClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
  wide?: boolean;
  small?: boolean;
}

function getFocusableElements(container: HTMLElement): HTMLElement[] {
  return Array.from(container.querySelectorAll<HTMLElement>(MODAL_FOCUSABLE_SELECTOR)).filter(
    isModalFocusable
  );
}

export function Modal({ open, title, onClose, children, footer, wide, small }: ModalProps) {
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
      const active = document.activeElement as HTMLElement | null;
      const nextTarget = computeModalTabTarget(
        focusables,
        active,
        dialogRef.current,
        Boolean(active && dialogRef.current.contains(active)),
        event.shiftKey
      );
      if (nextTarget) {
        event.preventDefault();
        nextTarget.focus();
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

  const sizeClass = wide ? "wg-modal-wide" : small ? "wg-modal-sm" : "";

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
      <div ref={dialogRef} tabIndex={-1} className={`wg-modal ${sizeClass}`.trim()}>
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
