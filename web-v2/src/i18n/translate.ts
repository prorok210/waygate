import { en, type I18nMessages } from './locales/en';
import { ru } from './locales/ru';

export type Lang = 'en' | 'ru';

export const LANG_STORAGE_KEY = 'waygate.lang';

const DICTIONARIES: Record<Lang, I18nMessages> = {
  en,
  ru,
};

type NestedKeys<T, Prefix extends string = ''> = T extends string
  ? Prefix
  : T extends Record<string, unknown>
    ? {
        [K in keyof T & string]: NestedKeys<T[K], Prefix extends '' ? K : `${Prefix}.${K}`>;
      }[keyof T & string]
    : never;

export type I18nKey = NestedKeys<I18nMessages>;
export type TranslateFn = (key: I18nKey, vars?: Record<string, string | number>) => string;

export function detectInitialLang(): Lang {
  if (typeof window === 'undefined') {
    return 'en';
  }
  try {
    const saved = window.localStorage.getItem(LANG_STORAGE_KEY);
    if (saved === 'ru' || saved === 'en') {
      return saved;
    }
  } catch {
    // Ignore storage read restrictions.
  }
  return 'en';
}

export function applyLang(lang: Lang): void {
  if (typeof document !== 'undefined' && document.documentElement) {
    document.documentElement.lang = lang;
  }
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.setItem(LANG_STORAGE_KEY, lang);
    } catch {
      // Ignore storage write restrictions.
    }
  }
}

function lookupRawMessage(dict: I18nMessages, key: string): string | null {
  const parts = key.split('.');
  let current: unknown = dict;
  for (const part of parts) {
    if (typeof current !== 'object' || current === null || !(part in current)) {
      return null;
    }
    current = (current as Record<string, unknown>)[part];
  }
  return typeof current === 'string' && current.length > 0 ? current : null;
}

export function translate(lang: Lang, key: I18nKey, vars?: Record<string, string | number>): string {
  const dict = DICTIONARIES[lang] ?? en;
  const resolved = lookupRawMessage(dict, key) ?? (lang !== 'en' ? lookupRawMessage(en, key) : null) ?? key;
  if (!vars) {
    return resolved;
  }
  return resolved.replace(/\{\{(\w+)\}\}/g, (_match, varName: string) => {
    const value = vars[varName];
    return value !== undefined ? String(value) : `{{${varName}}}`;
  });
}
