import type { I18nMessages } from './locales/en';

export type Lang = 'en' | 'ru';

export const LANG_STORAGE_KEY = 'waygate.lang';

export type LocaleNamespace = Exclude<keyof I18nMessages, 'common' | 'auth' | 'nav'>;

const ALL_LOCALE_NAMESPACES: readonly LocaleNamespace[] = [
  'cluster',
  'live',
  'overview',
  'nodes',
  'cores',
  'gateways',
  'providers',
  'chains',
  'users',
  'subscriptions',
  'transitInbounds',
  'alerts',
  'ip',
  'audit',
  'settings',
  'mirrors',
  'admins',
  'apiTokens',
  'webhooks',
  'account',
  'routingProfiles',
];

type NamespaceLoaderMap = {
  [K in LocaleNamespace]: () => Promise<I18nMessages[K]>;
};

const EN_NAMESPACE_LOADERS: NamespaceLoaderMap = {
  cluster: () => import('./locales/en/cluster').then((m) => m.clusterEn),
  live: () => import('./locales/en/live').then((m) => m.liveEn),
  overview: () => import('./locales/en/overview').then((m) => m.overviewEn),
  nodes: () => import('./locales/en/nodes').then((m) => m.nodesEn),
  cores: () => import('./locales/en/cores').then((m) => m.coresEn),
  gateways: () => import('./locales/en/gateways').then((m) => m.gatewaysEn),
  providers: () => import('./locales/en/providers').then((m) => m.providersEn),
  chains: () => import('./locales/en/chains').then((m) => m.chainsEn),
  users: () => import('./locales/en/users').then((m) => m.usersEn),
  subscriptions: () => import('./locales/en/subscriptions').then((m) => m.subscriptionsEn),
  transitInbounds: () => import('./locales/en/transitInbounds').then((m) => m.transitInboundsEn),
  alerts: () => import('./locales/en/alerts').then((m) => m.alertsEn),
  ip: () => import('./locales/en/ip').then((m) => m.ipEn),
  audit: () => import('./locales/en/audit').then((m) => m.auditEn),
  settings: () => import('./locales/en/settings').then((m) => m.settingsEn),
  mirrors: () => import('./locales/en/mirrors').then((m) => m.mirrorsEn),
  admins: () => import('./locales/en/admins').then((m) => m.adminsEn),
  apiTokens: () => import('./locales/en/apiTokens').then((m) => m.apiTokensEn),
  webhooks: () => import('./locales/en/webhooks').then((m) => m.webhooksEn),
  account: () => import('./locales/en/account').then((m) => m.accountEn),
  routingProfiles: () => import('./locales/en/routingProfiles').then((m) => m.routingProfilesEn),
};

const RU_NAMESPACE_LOADERS: NamespaceLoaderMap = {
  cluster: () => import('./locales/ru/cluster').then((m) => m.clusterRu),
  live: () => import('./locales/ru/live').then((m) => m.liveRu),
  overview: () => import('./locales/ru/overview').then((m) => m.overviewRu),
  nodes: () => import('./locales/ru/nodes').then((m) => m.nodesRu),
  cores: () => import('./locales/ru/cores').then((m) => m.coresRu),
  gateways: () => import('./locales/ru/gateways').then((m) => m.gatewaysRu),
  providers: () => import('./locales/ru/providers').then((m) => m.providersRu),
  chains: () => import('./locales/ru/chains').then((m) => m.chainsRu),
  users: () => import('./locales/ru/users').then((m) => m.usersRu),
  subscriptions: () => import('./locales/ru/subscriptions').then((m) => m.subscriptionsRu),
  transitInbounds: () => import('./locales/ru/transitInbounds').then((m) => m.transitInboundsRu),
  alerts: () => import('./locales/ru/alerts').then((m) => m.alertsRu),
  ip: () => import('./locales/ru/ip').then((m) => m.ipRu),
  audit: () => import('./locales/ru/audit').then((m) => m.auditRu),
  settings: () => import('./locales/ru/settings').then((m) => m.settingsRu),
  mirrors: () => import('./locales/ru/mirrors').then((m) => m.mirrorsRu),
  admins: () => import('./locales/ru/admins').then((m) => m.adminsRu),
  apiTokens: () => import('./locales/ru/apiTokens').then((m) => m.apiTokensRu),
  webhooks: () => import('./locales/ru/webhooks').then((m) => m.webhooksRu),
  account: () => import('./locales/ru/account').then((m) => m.accountRu),
  routingProfiles: () => import('./locales/ru/routingProfiles').then((m) => m.routingProfilesRu),
};

type PartialLocaleDict = Partial<I18nMessages>;

const loadedDictionaries: Partial<Record<Lang, PartialLocaleDict>> = {};
const loadedFullLanguages = new Set<Lang>();
const requestedNamespaces = new Set<LocaleNamespace>();
const pendingCoreLoads: Partial<Record<Lang, Promise<PartialLocaleDict>>> = {};
const pendingNamespaceLoads = new Map<string, Promise<void>>();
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

function mergeLocalePatch(lang: Lang, patch: PartialLocaleDict): PartialLocaleDict {
  const merged: PartialLocaleDict = {
    ...(loadedDictionaries[lang] ?? {}),
    ...patch,
  };
  loadedDictionaries[lang] = merged;
  return merged;
}

export function registerLocaleMessages(lang: Lang, messages: I18nMessages): void {
  loadedDictionaries[lang] = messages;
  loadedFullLanguages.add(lang);
  notifyLocaleLoaded();
}

export function getLoadedLocale(lang: Lang): PartialLocaleDict | undefined {
  return loadedDictionaries[lang];
}

export function isLocaleLoaded(lang: Lang): boolean {
  return loadedFullLanguages.has(lang);
}

export function isAnyFullLocaleLoaded(): boolean {
  return loadedFullLanguages.size > 0;
}

export function getRequestedNamespaces(): readonly LocaleNamespace[] {
  return Array.from(requestedNamespaces);
}

function isCoreLoaded(lang: Lang): boolean {
  const dict = loadedDictionaries[lang];
  return Boolean(dict?.common && dict?.auth && dict?.nav);
}

export function areLocaleNamespacesLoaded(lang: Lang, namespaces: readonly LocaleNamespace[]): boolean {
  if (!isCoreLoaded(lang)) return false;
  const dict = loadedDictionaries[lang];
  if (!dict) return false;
  return namespaces.every((ns) => Boolean(dict[ns]));
}

export async function loadCoreLocale(lang: Lang): Promise<PartialLocaleDict> {
  if (isCoreLoaded(lang)) {
    return loadedDictionaries[lang]!;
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
      const merged = mergeLocalePatch(lang, messages);
      notifyLocaleLoaded();
      return merged;
    })
    .finally(() => {
      delete pendingCoreLoads[lang];
    });
  pendingCoreLoads[lang] = promise;
  return promise;
}

export async function loadLocaleNamespaces(
  lang: Lang,
  namespaces: readonly LocaleNamespace[],
): Promise<PartialLocaleDict> {
  for (const ns of namespaces) {
    requestedNamespaces.add(ns);
  }

  const tasks: Array<Promise<unknown>> = [];
  if (!isCoreLoaded(lang)) {
    tasks.push(loadCoreLocale(lang));
  }

  const loaders = lang === 'ru' ? RU_NAMESPACE_LOADERS : EN_NAMESPACE_LOADERS;

  for (const ns of namespaces) {
    if (loadedDictionaries[lang]?.[ns]) continue;
    const key = `${lang}:${ns}`;
    let task = pendingNamespaceLoads.get(key);
    if (!task) {
      task = loaders[ns]()
        .then((mod) => {
          mergeLocalePatch(lang, { [ns]: mod } as PartialLocaleDict);
          notifyLocaleLoaded();
        })
        .finally(() => {
          pendingNamespaceLoads.delete(key);
        });
      pendingNamespaceLoads.set(key, task);
    }
    tasks.push(task);
  }

  if (tasks.length > 0) {
    await Promise.all(tasks);
  }

  return loadedDictionaries[lang] ?? {};
}

export async function loadLocale(lang: Lang): Promise<I18nMessages> {
  if (loadedFullLanguages.has(lang) && loadedDictionaries[lang]) {
    return loadedDictionaries[lang] as I18nMessages;
  }
  const loaded = await loadLocaleNamespaces(lang, ALL_LOCALE_NAMESPACES);
  loadedFullLanguages.add(lang);
  notifyLocaleLoaded();
  return loaded as I18nMessages;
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
  const fallbackEn = loadedDictionaries.en;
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
