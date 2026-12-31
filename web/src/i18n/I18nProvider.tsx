import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from 'react';
import { OverlayLabelsContext, type OverlayLabels } from '@/common/overlayLabels';
import { I18nContext, type I18nContextValue } from './context';
import {
  applyLang,
  areLocaleNamespacesLoaded,
  detectInitialLang,
  getLoadedLocale,
  getRequestedNamespaces,
  isAnyFullLocaleLoaded,
  isLocaleLoaded,
  loadCoreLocale,
  loadLocale,
  loadLocaleNamespaces,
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
    const requested = getRequestedNamespaces();
    if (needFull) {
      if (isLocaleLoaded(lang)) return;
      void loadLocale(lang).catch(() => undefined);
      return;
    }
    if (areLocaleNamespacesLoaded(lang, requested)) {
      return;
    }
    const loader = requested.length > 0 ? loadLocaleNamespaces(lang, requested) : loadCoreLocale(lang);
    void loader.catch(() => undefined);
  }, [lang]);

  const setLang = useCallback((nextLang: Lang) => {
    const needFull = isAnyFullLocaleLoaded();
    const requested = getRequestedNamespaces();
    const ready = needFull ? isLocaleLoaded(nextLang) : areLocaleNamespacesLoaded(nextLang, requested);
    if (ready) {
      requestSeqRef.current += 1;
      setLangState(nextLang);
      applyLang(nextLang);
      return;
    }
    const seq = ++requestSeqRef.current;
    const loader = needFull
      ? loadLocale(nextLang)
      : requested.length > 0
        ? loadLocaleNamespaces(nextLang, requested)
        : loadCoreLocale(nextLang);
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

  const overlayLabels = useMemo<OverlayLabels>(
    () => ({
      confirm: t('common.confirm'),
      cancel: t('common.cancel'),
      close: t('common.close'),
      edit: t('common.edit'),
      closeDialog: t('common.dialog.closeAria'),
      closeInspector: t('common.dialog.closeInspectorAria'),
      blockingItemsHeading: t('common.dialog.blockingDeletion'),
      dirtyMessage: t('common.unsavedChanges'),
      keepEditing: t('common.keepEditing'),
      discardChanges: t('common.discardChanges'),
      dismissNotification: t('common.toast.dismissAria'),
      optionalField: t('common.optional'),
      breadcrumbAria: t('common.breadcrumbAria'),
      copy: t('common.copy'),
      formatCopied: (label: string) => t('common.copied', { label }),
      copyFailed: t('common.copyFailed'),
    }),
    [t],
  );

  return (
    <I18nContext.Provider value={value}>
      <OverlayLabelsContext.Provider value={overlayLabels}>{children}</OverlayLabelsContext.Provider>
    </I18nContext.Provider>
  );
}
