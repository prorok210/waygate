import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from 'react';
import { I18nContext, type I18nContextValue } from './context';
import {
  applyLang,
  detectInitialLang,
  getLoadedLocale,
  isAnyFullLocaleLoaded,
  isLocaleLoaded,
  loadCoreLocale,
  loadLocale,
  subscribeLocaleLoaded,
  translateWithDictionary,
  type Lang,
  type TranslateFn,
} from './translate';

export interface I18nProviderProps {
  initialLang?: Lang;
  children: ReactNode;
}

export function I18nProvider({ initialLang, children }: I18nProviderProps) {
  const [lang, setLangState] = useState<Lang>(() => initialLang ?? detectInitialLang());
  const activeDict = useSyncExternalStore(
    subscribeLocaleLoaded,
    () => getLoadedLocale(lang),
    () => getLoadedLocale(lang),
  );
  const requestSeqRef = useRef(0);

  useEffect(() => {
    applyLang(lang);
    const needFull = isAnyFullLocaleLoaded();
    if (needFull ? isLocaleLoaded(lang) : Boolean(getLoadedLocale(lang))) {
      return;
    }
    const loader = needFull ? loadLocale(lang) : loadCoreLocale(lang);
    void loader.catch(() => undefined);
  }, [lang]);

  const setLang = useCallback((nextLang: Lang) => {
    const needFull = isAnyFullLocaleLoaded();
    const ready = needFull ? isLocaleLoaded(nextLang) : Boolean(getLoadedLocale(nextLang));
    if (ready) {
      requestSeqRef.current += 1;
      setLangState(nextLang);
      applyLang(nextLang);
      return;
    }
    const seq = ++requestSeqRef.current;
    const loader = needFull ? loadLocale(nextLang) : loadCoreLocale(nextLang);
    void loader
      .then(() => {
        if (seq !== requestSeqRef.current) return;
        setLangState(nextLang);
        applyLang(nextLang);
      })
      .catch(() => undefined);
  }, []);

  const t = useCallback<TranslateFn>(
    (key, vars) => translateWithDictionary(lang, activeDict, key, vars),
    [lang, activeDict],
  );

  const value = useMemo<I18nContextValue>(() => ({ lang, setLang, t }), [lang, setLang, t]);

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}
