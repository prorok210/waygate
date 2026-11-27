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
