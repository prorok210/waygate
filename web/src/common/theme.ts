import { useSyncExternalStore } from 'react';

export type ThemeMode = 'dark' | 'light';

export const THEME_STORAGE_KEY = 'waygate.theme';

const listeners = new Set<() => void>();
let currentTheme: ThemeMode | null = null;

function readStoredTheme(): ThemeMode {
  if (typeof window === 'undefined') return 'dark';
  try {
    const saved = window.localStorage.getItem(THEME_STORAGE_KEY);
    if (saved === 'light' || saved === 'dark') {
      return saved;
    }
  } catch {
    // Ignore storage access errors in restricted contexts.
  }
  if (typeof window.matchMedia === 'function' && window.matchMedia('(prefers-color-scheme: light)').matches) {
    return 'light';
  }
  return 'dark';
}

export function detectInitialTheme(): ThemeMode {
  if (typeof document !== 'undefined') {
    const attr = document.documentElement.getAttribute('data-theme');
    if (attr === 'light' || attr === 'dark') {
      return attr;
    }
  }
  return readStoredTheme();
}

function updateMeta(name: string, content: string): void {
  const el = document.querySelector(`meta[name="${name}"]`);
  if (el) {
    el.setAttribute('content', content);
  }
}

export function applyTheme(theme: ThemeMode, persist = false): void {
  currentTheme = theme;
  if (typeof document !== 'undefined') {
    const root = document.documentElement;
    root.setAttribute('data-theme', theme);
    root.classList.toggle('dark', theme === 'dark');
    root.classList.toggle('light', theme === 'light');
    updateMeta('color-scheme', theme);
    const computedCanvas =
      typeof window !== 'undefined' && typeof window.getComputedStyle === 'function'
        ? window.getComputedStyle(root).getPropertyValue('--bg-canvas').trim()
        : '';
    if (computedCanvas) {
      updateMeta('theme-color', computedCanvas);
    }
  }
  if (persist && typeof window !== 'undefined') {
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, theme);
    } catch {
      // Ignore storage access errors in restricted contexts.
    }
  }
  for (const listener of listeners) {
    listener();
  }
}

export function getActiveTheme(): ThemeMode {
  if (currentTheme === null) {
    currentTheme = detectInitialTheme();
  }
  return currentTheme;
}

export function toggleTheme(): ThemeMode {
  const next: ThemeMode = getActiveTheme() === 'light' ? 'dark' : 'light';
  applyTheme(next, true);
  return next;
}

function subscribeTheme(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function useTheme(): {
  theme: ThemeMode;
  setTheme: (next: ThemeMode) => void;
  toggleTheme: () => void;
} {
  const theme = useSyncExternalStore<ThemeMode>(subscribeTheme, getActiveTheme, () => 'dark');
  return {
    theme,
    setTheme: (next: ThemeMode) => applyTheme(next, true),
    toggleTheme: () => {
      toggleTheme();
    },
  };
}
