import { LangSwitcher } from '@/i18n';
import { SignInCard } from '@/modules/auth';

export function SignInPage() {
  return (
    <main
      id="main-content"
      tabIndex={-1}
      className="flex min-h-screen items-center justify-center px-3 py-8 sm:px-4"
    >
      <div className="flex w-full max-w-[420px] flex-col gap-3">
        <div className="flex justify-end">
          <LangSwitcher />
        </div>
        <SignInCard />
      </div>
    </main>
  );
}
