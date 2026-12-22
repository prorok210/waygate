import { SegmentedControl, type SegmentedOption } from '@/common/ui/SegmentedControl';
import { useI18n } from './context';
import type { Lang } from './translate';

const LANG_OPTIONS: readonly SegmentedOption<Lang>[] = [
  { value: 'en', label: 'EN', 'aria-label': 'English' },
  { value: 'ru', label: 'RU', 'aria-label': 'Русский' },
];

export interface LangSwitcherProps {
  lang?: Lang;
  onChange?: (lang: Lang) => void;
  size?: 'sm' | 'md';
  className?: string;
  'aria-label'?: string;
}

export function LangSwitcher({
  lang: controlledLang,
  onChange,
  size = 'sm',
  className,
  'aria-label': ariaLabel,
}: LangSwitcherProps) {
  const ctx = useI18n();
  const value = controlledLang ?? ctx.lang;
  const handleChange = onChange ?? ctx.setLang;

  return (
    <SegmentedControl
      value={value}
      onValueChange={handleChange}
      options={LANG_OPTIONS}
      size={size}
      aria-label={ariaLabel ?? ctx.t('common.langSwitcher')}
      className={className}
    />
  );
}
