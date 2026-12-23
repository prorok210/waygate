// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { THEME_STORAGE_KEY, applyTheme, detectInitialTheme, getActiveTheme, toggleTheme } from '../theme';

describe('theme utilities', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.documentElement.removeAttribute('data-theme');
    document.documentElement.classList.remove('dark', 'light');
    document.head.innerHTML =
      '<meta name="color-scheme" content="dark" /><meta name="theme-color" content="#0b111e" />';
  });

  afterEach(() => {
    applyTheme('dark', false);
    window.localStorage.clear();
  });

  it('defaults to dark when neither data-theme nor localStorage is set', () => {
    expect(detectInitialTheme()).toBe('dark');
  });

  it('reads persisted light theme from localStorage and applies attributes and meta tags', () => {
    window.localStorage.setItem(THEME_STORAGE_KEY, 'light');
    expect(detectInitialTheme()).toBe('light');

    applyTheme('light', true);
    expect(getActiveTheme()).toBe('light');
    expect(document.documentElement.getAttribute('data-theme')).toBe('light');
    expect(document.documentElement.classList.contains('light')).toBe(true);
    expect(document.documentElement.classList.contains('dark')).toBe(false);
    expect(document.querySelector('meta[name="color-scheme"]')?.getAttribute('content')).toBe('light');
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe('light');
  });

  it('toggles between dark and light and persists the next theme', () => {
    applyTheme('dark', false);
    expect(toggleTheme()).toBe('light');
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe('light');
    expect(document.documentElement.getAttribute('data-theme')).toBe('light');

    expect(toggleTheme()).toBe('dark');
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark');
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark');
  });
});
