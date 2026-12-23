import { useTheme } from '@/common/theme';
import { MoonIcon, SunIcon } from '@/common/ui';
import { LangSwitcher, useI18n } from '@/i18n';
import { SignInCard } from '@/modules/auth';

export function SignInPage() {
  const { t } = useI18n();
  const { theme, toggleTheme } = useTheme();
  const themeActionLabel = theme === 'light' ? t('nav.themeSwitchToDark') : t('nav.themeSwitchToLight');

  return (
    <main
      id="main-content"
      tabIndex={-1}
      className="flex min-h-screen items-center justify-center px-3 py-8 sm:px-4"
    >
      <div className="flex w-full max-w-[420px] flex-col gap-3">
        <div className="flex items-center justify-end gap-1.5">
          <LangSwitcher />
          <button
            type="button"
            data-testid="theme-toggle"
            onClick={toggleTheme}
            aria-label={themeActionLabel}
            title={themeActionLabel}
            className="waygate-touch-target grid size-9 shrink-0 place-items-center rounded-md border border-line-hairline bg-surface text-fg-secondary transition-[background-color,color] duration-150 ease-out hover:bg-elevated hover:text-fg"
          >
            {theme === 'light' ? <MoonIcon size={17} /> : <SunIcon size={17} />}
          </button>
        </div>
        <SignInCard />
      </div>
    </main>
  );
}
