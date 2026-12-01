import { createContext, useContext } from 'react';
import { translate, type Lang, type TranslateFn } from './translate';

export interface I18nContextValue {
  lang: Lang;
  setLang: (lang: Lang) => void;
  t: TranslateFn;
}

const DEFAULT_CONTEXT: I18nContextValue = {
  lang: 'en',
  setLang: () => undefined,
  t: (key, vars) => translate('en', key, vars),
};

export const I18nContext = createContext<I18nContextValue>(DEFAULT_CONTEXT);

export function useI18n(): I18nContextValue {
  return useContext(I18nContext);
}
