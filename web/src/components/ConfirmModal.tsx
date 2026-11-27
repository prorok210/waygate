import { useI18n } from "../i18n";
import { Modal } from "./Modal";

export interface ConfirmModalProps {
  open: boolean;
  title: string;
  message: string;
  confirmLabel?: string;
  cancelLabel?: string;
  busy?: boolean;
  danger?: boolean;
  onConfirm: () => void;
  onClose: () => void;
}

export function ConfirmModal({
  open,
  title,
  message,
  confirmLabel,
  cancelLabel,
  busy = false,
  danger = true,
  onConfirm,
  onClose
}: ConfirmModalProps) {
  const { t } = useI18n();
  const safeClose = busy ? () => undefined : onClose;

  return (
    <Modal
      open={open}
      title={title}
      onClose={safeClose}
      small
      footer={
        <>
          <button type="button" className="wg-btn" disabled={busy} onClick={safeClose}>
            {cancelLabel ?? t("common.cancel")}
          </button>
          <button
            type="button"
            className={`wg-btn ${danger ? "wg-btn-danger" : "wg-btn-primary"}`}
            disabled={busy}
            onClick={onConfirm}
          >
            {confirmLabel ?? t("common.confirmDelete")}
          </button>
        </>
      }
    >
      <p className="wg-confirm-message">{message}</p>
    </Modal>
  );
}
