import { RouterRedirect } from '@/common/ui';
import { TotpChallengeCard, useTotpChallenge } from '@/modules/auth';

export function TotpChallengePage() {
  const {
    totpChallenge,
    loginHref,
    mode,
    code,
    fieldError,
    formError,
    challengeExhausted,
    submitting,
    cooldownSec,
    codeInputRef,
    handleToggleMode,
    handleCodeChange,
    handleBackToSignIn,
    handleSubmit,
  } = useTotpChallenge();

  if (!totpChallenge) {
    return <RouterRedirect to={loginHref} replace />;
  }

  return (
    <main
      id="main-content"
      tabIndex={-1}
      className="flex min-h-screen items-center justify-center px-3 py-8 sm:px-4"
    >
      <TotpChallengeCard
        username={totpChallenge.username}
        mode={mode}
        code={code}
        fieldError={fieldError}
        formError={formError}
        challengeExhausted={challengeExhausted}
        submitting={submitting}
        cooldownSec={cooldownSec}
        codeInputRef={codeInputRef}
        onCodeChange={handleCodeChange}
        onToggleMode={handleToggleMode}
        onBackToSignIn={handleBackToSignIn}
        onSubmit={handleSubmit}
      />
    </main>
  );
}
