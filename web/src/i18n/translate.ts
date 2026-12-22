import type { I18nMessages } from './locales/en';

export type Lang = 'en' | 'ru';

export const LANG_STORAGE_KEY = 'waygate.lang';

type PartialLocaleDict = Partial<I18nMessages>;

const loadedCoreDictionaries: Partial<Record<Lang, PartialLocaleDict>> = {};
const loadedFullDictionaries: Partial<Record<Lang, I18nMessages>> = {};
const pendingCoreLoads: Partial<Record<Lang, Promise<PartialLocaleDict>>> = {};
const pendingFullLoads: Partial<Record<Lang, Promise<I18nMessages>>> = {};
const localeListeners = new Set<() => void>();
let currentLang: Lang | null = null;

export function getActiveLang(): Lang {
  return currentLang ?? detectInitialLang();
}

function notifyLocaleLoaded(): void {
  for (const listener of localeListeners) {
    listener();
  }
}

export function subscribeLocaleLoaded(listener: () => void): () => void {
  localeListeners.add(listener);
  return () => {
    localeListeners.delete(listener);
  };
}

export function registerLocaleMessages(lang: Lang, messages: I18nMessages): void {
  loadedFullDictionaries[lang] = messages;
  loadedCoreDictionaries[lang] = messages;
  notifyLocaleLoaded();
}

export function getLoadedLocale(lang: Lang): PartialLocaleDict | undefined {
  return loadedFullDictionaries[lang] ?? loadedCoreDictionaries[lang];
}

export function isLocaleLoaded(lang: Lang): boolean {
  return Boolean(loadedFullDictionaries[lang]);
}

export function isAnyFullLocaleLoaded(): boolean {
  return Boolean(loadedFullDictionaries.en || loadedFullDictionaries.ru);
}

export async function loadCoreLocale(lang: Lang): Promise<PartialLocaleDict> {
  const existing = loadedFullDictionaries[lang] ?? loadedCoreDictionaries[lang];
  if (existing) {
    return existing;
  }
  const pending = pendingCoreLoads[lang];
  if (pending) {
    return pending;
  }
  const promise = (
    lang === 'ru'
      ? import('./locales/ru/core').then((mod) => mod.ruCore)
      : import('./locales/en/core').then((mod) => mod.enCore)
  )
    .then((messages) => {
      loadedCoreDictionaries[lang] = messages;
      notifyLocaleLoaded();
      return messages;
    })
    .finally(() => {
      delete pendingCoreLoads[lang];
    });
  pendingCoreLoads[lang] = promise;
  return promise;
}

export async function loadLocale(lang: Lang): Promise<I18nMessages> {
  const existing = loadedFullDictionaries[lang];
  if (existing) {
    return existing;
  }
  const pending = pendingFullLoads[lang];
  if (pending) {
    return pending;
  }
  const promise = (
    lang === 'ru'
      ? import('./locales/ru').then((mod) => mod.ru)
      : import('./locales/en').then((mod) => mod.en)
  )
    .then((messages) => {
      loadedFullDictionaries[lang] = messages;
      loadedCoreDictionaries[lang] = messages;
      notifyLocaleLoaded();
      return messages;
    })
    .finally(() => {
      delete pendingFullLoads[lang];
    });
  pendingFullLoads[lang] = promise;
  return promise;
}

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
  currentLang = lang;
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

function lookupRawMessage(dict: PartialLocaleDict | undefined, key: string): string | null {
  if (!dict) {
    return null;
  }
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

export function translateWithDictionary(
  lang: Lang,
  dict: PartialLocaleDict | undefined,
  key: I18nKey,
  vars?: Record<string, string | number>,
): string {
  const fallbackEn = loadedFullDictionaries.en ?? loadedCoreDictionaries.en;
  const resolved =
    lookupRawMessage(dict ?? fallbackEn, key) ??
    (lang !== 'en' ? lookupRawMessage(fallbackEn, key) : null) ??
    key;
  if (!vars) {
    return resolved;
  }
  return resolved.replace(/\{\{(\w+)\}\}/g, (_match, varName: string) => {
    const value = vars[varName];
    return value !== undefined ? String(value) : `{{${varName}}}`;
  });
}

export function translate(lang: Lang, key: I18nKey, vars?: Record<string, string | number>): string {
  return translateWithDictionary(lang, getLoadedLocale(lang), key, vars);
}
