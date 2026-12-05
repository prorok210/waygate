/**
 * Picks CSS text-box trimming rules for pill labels so mixed-case labels align
 * visually on their cap-height while lowercase-only tokens align on ex-height.
 */
export function getPillLabelClass(label: string): string {
  const hasLowercase = /\p{Ll}/u.test(label);
  const hasCapOrDigit = /[\p{Lu}\d]/u.test(label);
  return hasLowercase && !hasCapOrDigit ? 'waygate-pill-label-lower' : 'waygate-pill-label';
}
