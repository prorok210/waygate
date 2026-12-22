import { useCallback } from 'react';
import { useI18n } from './context';
import type { Lang } from './translate';

export interface PluralForms {
  one: string;
  few?: string;
  many?: string;
  other: string;
}

const pluralRulesCache = new Map<Lang, Intl.PluralRules>();

function getPluralRules(lang: Lang): Intl.PluralRules {
  let rules = pluralRulesCache.get(lang);
  if (!rules) {
    rules = new Intl.PluralRules(lang);
    pluralRulesCache.set(lang, rules);
  }
  return rules;
}

/**
 * Selects the grammatically correct plural category for `count` using `Intl.PluralRules`.
 * Russian: `one` (1, 21…), `few` (2–4, 22–24…), `many` (0, 5–20, 25–30…), fallback `other`.
 * English: `one` (1), `other` (0, 2, 3…).
 */
export function selectPluralForm(lang: Lang, count: number, forms: PluralForms): string {
  const category = getPluralRules(lang).select(Math.abs(count));
  if (category === 'one') return forms.one;
  if (category === 'few') return forms.few ?? forms.other;
  if (category === 'many') return forms.many ?? forms.other;
  return forms.other;
}

/**
 * Selects a pluralized template string and interpolates `{{count}}` plus any extra vars.
 */
export function formatPlural(
  lang: Lang,
  count: number,
  forms: PluralForms,
  vars?: Record<string, string | number>,
): string {
  const template = selectPluralForm(lang, count, forms);
  const merged: Record<string, string | number> = { count, ...vars };
  return template.replace(/\{\{(\w+)\}\}/g, (_, k: string) =>
    merged[k] === undefined ? `{{${k}}}` : String(merged[k]),
  );
}

export function usePlural() {
  const { lang } = useI18n();
  return useCallback(
    (count: number, forms: PluralForms, vars?: Record<string, string | number>) =>
      formatPlural(lang, count, forms, vars),
    [lang],
  );
}
