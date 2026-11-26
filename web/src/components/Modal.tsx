import { useEffect, useRef, type ReactNode } from "react";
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

export function Modal({ open, title, onClose, children, footer, wide }: ModalProps) {
  const { t } = useI18n();
  const dialogRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!open || typeof window === "undefined") {
      return;
    }
    const previousActive =
      typeof document !== "undefined" ? (document.activeElement as HTMLElement | null) : null;

    dialogRef.current?.focus();

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        onClose();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      previousActive?.focus?.();
    };
  }, [open, onClose]);

  if (!open) {
    return null;
  }

  return (
    <div
      className="wg-modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onClick={(event) => {
        if (event.target === event.currentTarget) {
          onClose();
        }
      }}
    >
      <div ref={dialogRef} tabIndex={-1} className={`wg-modal ${wide ? "wg-modal-wide" : ""}`}>
        <div className="wg-modal-header">
          <h2>{title}</h2>
          <button
            type="button"
            className="wg-btn wg-btn-icon"
            onClick={onClose}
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
}
