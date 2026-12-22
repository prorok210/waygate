import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterEach, vi } from 'vitest';
import { registerLocaleMessages } from '@/i18n';
import { en } from '@/i18n/locales/en';
import { ru } from '@/i18n/locales/ru';

registerLocaleMessages('en', en);
registerLocaleMessages('ru', ru);

afterEach(() => {
  cleanup();
});

if (typeof window !== 'undefined' && typeof window.matchMedia !== 'function') {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  });
}

if (typeof window !== 'undefined') {
  Object.defineProperty(window, 'scrollTo', {
    writable: true,
    value: vi.fn(),
  });
}

if (typeof HTMLElement !== 'undefined') {
  if (typeof HTMLElement.prototype.hasPointerCapture !== 'function') {
    HTMLElement.prototype.hasPointerCapture = () => false;
  }
  if (typeof HTMLElement.prototype.setPointerCapture !== 'function') {
    HTMLElement.prototype.setPointerCapture = () => {};
  }
  if (typeof HTMLElement.prototype.releasePointerCapture !== 'function') {
    HTMLElement.prototype.releasePointerCapture = () => {};
  }
  if (typeof HTMLElement.prototype.scrollIntoView !== 'function') {
    HTMLElement.prototype.scrollIntoView = () => {};
  }
  HTMLElement.prototype.showPopover = function showPopover() {};
  HTMLElement.prototype.hidePopover = function hidePopover() {};
  if (!('inert' in HTMLElement.prototype)) {
    Object.defineProperty(HTMLElement.prototype, 'inert', {
      configurable: true,
      get(this: HTMLElement) {
        return this.hasAttribute('inert');
      },
      set(this: HTMLElement, value: boolean) {
        if (value) {
          this.setAttribute('inert', '');
        } else {
          this.removeAttribute('inert');
        }
      },
    });
  }
}

if (typeof Element !== 'undefined') {
  Element.prototype.getAnimations = () => [];
  Element.prototype.checkVisibility = () => true;
  if (typeof Element.prototype.animate !== 'function') {
    Element.prototype.animate = () =>
      ({
        cancel() {},
        finish() {},
        pause() {},
        play() {},
        reverse() {},
        addEventListener() {},
        removeEventListener() {},
        finished: Promise.resolve(),
        onfinish: null,
        oncancel: null,
      }) as unknown as Animation;
  }
}

if (typeof document !== 'undefined') {
  document.elementFromPoint = () => null;
  document.elementsFromPoint = () => [];
  const popoverStyle = document.createElement('style');
  popoverStyle.textContent = '[popover]:not([hidden]) { display: block !important }';
  document.head.append(popoverStyle);
}

if (typeof globalThis.ResizeObserver === 'undefined') {
  globalThis.ResizeObserver = class ResizeObserver {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
}
