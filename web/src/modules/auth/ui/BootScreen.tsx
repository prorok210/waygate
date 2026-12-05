import { useState } from 'react';
import type { HealthResponse } from '@/api/types';
import { cn } from '@/common/cn';
import { useReducedMotion } from '@/common/hooks/useReducedMotion';
import { BrandLockupHorizontal, BrandMark, Button, Refresh, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useAuth } from '../hooks/AuthContext';

export interface BootScreenProps {
  status?: 'booting' | 'unreachable';
  health?: HealthResponse | null;
  bootError?: string | null;
  onRetry?: () => void | Promise<void>;
}

function formatVersion(version: string): string {
  const trimmed = version.trim();
  if (!trimmed) return 'dev';
  return /^\d/.test(trimmed) ? `v${trimmed}` : trimmed;
}

function BootScreenContent({
  status,
  health,
  bootError,
  onRetry,
}: Required<Pick<BootScreenProps, 'status'>> & Omit<BootScreenProps, 'status'>) {
  const { t } = useI18n();
  const reducedMotion = useReducedMotion();
  const [retrying, setRetrying] = useState(false);
  const [showWgHint, setShowWgHint] = useState(false);

  const handleRetry = async () => {
    if (!onRetry || retrying) return;
    setRetrying(true);
    try {
      await onRetry();
    } finally {
      setRetrying(false);
    }
  };

  if (status === 'unreachable') {
    return (
      <main
        id="main-content"
        tabIndex={-1}
        className="flex min-h-screen flex-col items-center justify-center px-3 py-8 sm:px-4"
      >
        <section
          aria-labelledby="boot-error-title"
          className="waygate-card flex w-full max-w-[460px] flex-col gap-5 rounded-xl border border-crit/30 bg-surface p-6 sm:p-8"
        >
          <div className="flex items-center justify-between gap-3">
            <BrandLockupHorizontal markSize={22} />
            <StatusBadge variant="unreachable" label={t('auth.bootProbeFailedBadge')} />
          </div>

          <div className="flex flex-col gap-1.5">
            <h1 id="boot-error-title" className="type-display text-fg">
              {t('auth.bootUnreachableTitle')}
            </h1>
            <p className="type-body text-fg-secondary">
              {t('auth.bootUnreachableDescPrefix')}{' '}
              <code translate="no" className="mono text-fg">
                admin_listen
              </code>
              . {t('auth.bootUnreachableDescSuffix')}
            </p>
          </div>

          <div
            role="alert"
            className="type-mono-sm rounded-md border border-line-hairline bg-input px-3.5 py-2.5 break-words text-crit"
          >
            {t('auth.bootErrorPrefix')}: {bootError || t('auth.bootUnreachableTitle')}
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <Button
              variant="primary"
              size="md"
              loading={retrying}
              leftIcon={<Refresh size={16} />}
              onClick={() => void handleRetry()}
              className="min-h-11"
            >
              {retrying ? t('auth.bootRetrying') : t('auth.bootRetry')}
            </Button>

            <Button
              variant="secondary"
              size="md"
              aria-expanded={showWgHint}
              aria-controls="boot-wg-checklist"
              onClick={() => setShowWgHint((prev) => !prev)}
              className="min-h-11"
            >
              {t('auth.bootCheckWg0')}
            </Button>
          </div>

          {showWgHint ? (
            <div
              id="boot-wg-checklist"
              className="flex flex-col gap-2 rounded-md border border-line-hairline bg-input p-3.5"
            >
              <p className="type-meta font-semibold text-fg">{t('auth.bootChecklistTitle')}</p>
              <ul className="flex flex-col gap-1.5 text-[0.75rem] text-fg-secondary">
                <li>
                  <code translate="no" className="mono text-series-teal">
                    wg show wg0
                  </code>{' '}
                  — {t('auth.bootChecklistWg')}
                </li>
                <li>
                  <code translate="no" className="mono text-series-teal">
                    systemctl status waygated
                  </code>{' '}
                  — {t('auth.bootChecklistService')}
                </li>
                <li>
                  <code translate="no" className="mono text-series-teal">
                    ssh -N -L 8090:127.0.0.1:8090 host
                  </code>{' '}
                  — {t('auth.bootChecklistSsh')}
                </li>
              </ul>
            </div>
          ) : null}
        </section>
      </main>
    );
  }

  const phaseText = health ? t('auth.bootVerifying') : t('auth.bootConnecting');
  const stepDetail = health ? t('auth.bootStepSession') : t('auth.bootStepHealth');
  const progressPct = health ? 80 : 40;

  return (
    <main
      id="main-content"
      tabIndex={-1}
      className="flex min-h-screen flex-col items-center justify-between px-4 py-10"
    >
      <div aria-hidden="true" className="h-9" />

      <div className="flex w-full max-w-[360px] flex-col items-center gap-5 text-center">
        <div className="flex flex-col items-center gap-3.5">
          <span className="grid size-16 place-items-center rounded-xl border border-line-rim bg-surface shadow-glow-cta">
            <BrandMark size={36} variant="gradient" />
          </span>
          <span
            translate="no"
            className="font-display text-[1.75rem] font-bold leading-none tracking-[-0.03em] text-fg"
          >
            waygate
          </span>
        </div>

        <div
          role="progressbar"
          aria-label={t('auth.bootProgressAriaLabel')}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={progressPct}
          className="h-[3px] w-[220px] max-w-full overflow-hidden rounded-full bg-elevated"
        >
          <div
            className={cn(
              'h-full rounded-full',
              !reducedMotion && 'transition-[width] duration-300 ease-out',
            )}
            style={{ width: `${progressPct}%`, backgroundImage: 'var(--brand-gradient)' }}
          />
        </div>

        <div className="flex flex-col items-center gap-3">
          <p className="type-body text-fg-secondary" aria-live="polite">
            {phaseText}
          </p>
          <span className="waygate-pill inline-flex h-7 items-center rounded-full border border-line-hairline bg-input px-4 text-[0.75rem] leading-none font-medium text-fg-muted">
            <span className="waygate-pill-label">{stepDetail}</span>
          </span>
        </div>
      </div>

      <div className="flex h-9 items-center justify-center">
        {health ? (
          <div
            role="status"
            className="waygate-pill mono inline-flex h-7 items-center gap-2 rounded-full border border-ok/35 bg-ok-tint px-4 text-[0.75rem] leading-none font-medium text-ok"
          >
            <span className="size-1.5 shrink-0 rounded-full bg-ok" aria-hidden="true" />
            <span className="waygate-pill-label">
              {t('auth.bootHealthStatus', {
                version: formatVersion(health.version),
                mode: health.web_embedded ? t('auth.bootModeEmbedded') : t('auth.bootModeStandalone'),
              })}
            </span>
          </div>
        ) : null}
      </div>
    </main>
  );
}

function BootScreenWithAuth({ health, bootError, onRetry }: Omit<BootScreenProps, 'status'>) {
  const auth = useAuth();
  return (
    <BootScreenContent
      status={auth.status === 'unreachable' ? 'unreachable' : 'booting'}
      health={health !== undefined ? health : auth.health}
      bootError={bootError !== undefined ? bootError : auth.bootError}
      onRetry={onRetry ?? auth.retryBoot}
    />
  );
}

export function BootScreen(props: BootScreenProps = {}) {
  if (props.status !== undefined) {
    return (
      <BootScreenContent
        status={props.status}
        health={props.health ?? null}
        bootError={props.bootError ?? null}
        onRetry={props.onRetry}
      />
    );
  }
  return <BootScreenWithAuth health={props.health} bootError={props.bootError} onRetry={props.onRetry} />;
}
