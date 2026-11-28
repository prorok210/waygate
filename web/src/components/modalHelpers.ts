export const MODAL_FOCUSABLE_SELECTOR = [
  "a[href]",
  "button:not([disabled])",
  "input:not([disabled]):not([type='hidden'])",
  "select:not([disabled])",
  "textarea:not([disabled])",
  "[tabindex]:not([tabindex='-1'])"
].join(",");

export interface FocusableCandidate {
  tabIndex: number;
  offsetParent: unknown;
  getClientRects: () => { length: number };
}

export function isModalFocusable(el: FocusableCandidate): boolean {
  return el.tabIndex >= 0 && (el.offsetParent !== null || el.getClientRects().length > 0);
}

export function computeModalTabTarget<T>(
  focusables: T[],
  active: T | null,
  dialog: T,
  dialogContainsActive: boolean,
  shiftKey: boolean
): T | null {
  if (focusables.length === 0) {
    return dialog;
  }
  const first = focusables[0];
  const last = focusables[focusables.length - 1];
  if (shiftKey) {
    if (!active || active === first || active === dialog || !dialogContainsActive) {
      return last;
    }
    return null;
  }
  if (!active || active === last || !dialogContainsActive) {
    return first;
  }
  return null;
}

export interface DialogElementLike {
  contains(other: unknown): boolean;
}

export function isTopmostDialog(
  dialogs: ArrayLike<DialogElementLike>,
  dialogContent: unknown
): boolean {
  if (!dialogContent || dialogs.length === 0) {
    return false;
  }
  const topmost = dialogs[dialogs.length - 1];
  return topmost === dialogContent || topmost.contains(dialogContent);
}

export interface ModalKeyDownEventLike {
  key: string;
  shiftKey: boolean;
  defaultPrevented: boolean;
  preventDefault: () => void;
  stopPropagation: () => void;
}

export function handleModalKeyDown<T>(params: {
  event: ModalKeyDownEventLike;
  dialog: T | null;
  topmost: boolean;
  getFocusables: () => T[];
  activeElement: T | null;
  dialogContainsActive: boolean;
  onClose: () => void;
  focusTarget: (target: T) => void;
}): boolean {
  const {
    event,
    dialog,
    topmost,
    getFocusables,
    activeElement,
    dialogContainsActive,
    onClose,
    focusTarget
  } = params;
  if (!topmost) {
    return false;
  }
  if (event.key === "Escape" && !event.defaultPrevented) {
    event.preventDefault();
    event.stopPropagation();
    onClose();
    return true;
  }
  if (event.key !== "Tab" || !dialog) {
    return false;
  }
  const nextTarget = computeModalTabTarget(
    getFocusables(),
    activeElement,
    dialog,
    dialogContainsActive,
    event.shiftKey
  );
  if (nextTarget) {
    event.preventDefault();
    focusTarget(nextTarget);
    return true;
  }
  return false;
}
