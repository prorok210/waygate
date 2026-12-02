import type { KeyboardEvent, MouseEvent } from 'react';

const INTERACTIVE_SELECTOR =
  'button, a, input, select, textarea, [role="button"], [role="menuitem"], [role="radio"], [role="combobox"]';

export function isInteractiveClickTarget(target: EventTarget | null, currentTarget: EventTarget): boolean {
  if (!(target instanceof Element) || target === currentTarget) return false;
  const closest = target.closest(INTERACTIVE_SELECTOR);
  return closest !== null && closest !== currentTarget;
}

export function handleCardSurfaceClick(event: MouseEvent<HTMLElement>, onNavigate: () => void): void {
  if (event.defaultPrevented || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  if (isInteractiveClickTarget(event.target, event.currentTarget)) return;
  const selectedText = window.getSelection?.()?.toString();
  if (selectedText && selectedText.length > 0) return;
  onNavigate();
}

export function handleCardSurfaceKeyDown(event: KeyboardEvent<HTMLElement>, onNavigate: () => void): void {
  if (event.key !== 'Enter' && event.key !== ' ') return;
  if (isInteractiveClickTarget(event.target, event.currentTarget)) return;
  event.preventDefault();
  onNavigate();
}
