import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { I18nContext, type I18nContextValue } from './context';
import { applyLang, detectInitialLang, translate, type Lang, type TranslateFn } from './translate';

export interface I18nProviderProps {
  initialLang?: Lang;
  children: ReactNode;
}

export function I18nProvider({ initialLang, children }: I18nProviderProps) {
  const [lang, setLangState] = useState<Lang>(() => initialLang ?? detectInitialLang());

  useEffect(() => {
    applyLang(lang);
  }, [lang]);

  const setLang = useCallback((nextLang: Lang) => {
    setLangState(nextLang);
    applyLang(nextLang);
  }, []);

  const t = useCallback<TranslateFn>((key, vars) => translate(lang, key, vars), [lang]);

  const value = useMemo<I18nContextValue>(() => ({ lang, setLang, t }), [lang, setLang, t]);

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}
