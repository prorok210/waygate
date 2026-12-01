import { useState } from 'react';
import type { HealthResponse } from '../../api/types';
import { useAuth } from '../../app/AuthContext';
import { BrandLockupHorizontal, BrandMark, Refresh } from '../../components/icons';
import { Button, StatusBadge } from '../../components/ui';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import { cn } from '../../lib/cn';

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
          className="waygate-card flex w-full max-w-[460px] flex-col gap-5 rounded-[20px] border border-[#F87171]/32 bg-[#111118] p-6 sm:p-8"
        >
          <div className="flex items-center justify-between gap-3">
            <BrandLockupHorizontal markSize={22} />
            <StatusBadge variant="unreachable" label="Health Probe Failed" />
          </div>

          <div className="flex flex-col gap-1.5">
            <h1 id="boot-error-title" className="type-display text-[#F8FAFC]">
              Control plane unreachable
            </h1>
            <p className="type-body text-[#A0A4B8]">
              Unable to reach waygated on <code className="mono text-[#F8FAFC]">admin_listen</code>. Verify
              the service is running or check your WireGuard / SSH tunnel.
            </p>
          </div>

          <div
            role="alert"
            className="type-mono-sm rounded-[12px] border border-white/8 bg-[#0D0D14] px-3.5 py-2.5 break-words text-[#F87171]"
          >
            GET /api/v1/health → {bootError || 'Control plane unreachable'}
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
              {retrying ? 'Retrying…' : 'Retry Connection'}
            </Button>

            <Button
              variant="secondary"
              size="md"
              aria-expanded={showWgHint}
              aria-controls="boot-wg-checklist"
              onClick={() => setShowWgHint((prev) => !prev)}
              className="min-h-11"
            >
              Check wg0
            </Button>
          </div>

          {showWgHint ? (
            <div
              id="boot-wg-checklist"
              className="flex flex-col gap-2 rounded-[12px] border border-white/8 bg-[#0D0D14] p-3.5"
            >
              <p className="type-meta font-semibold text-[#F8FAFC]">Host connectivity checklist</p>
              <ul className="flex flex-col gap-1.5 text-[0.75rem] text-[#A0A4B8]">
                <li>
                  <code translate="no" className="mono text-[#4FD1C5]">
                    wg show wg0
                  </code>{' '}
                  — confirm WireGuard overlay handshake is active
                </li>
                <li>
                  <code translate="no" className="mono text-[#4FD1C5]">
                    systemctl status waygated
                  </code>{' '}
                  — verify control-plane daemon is running
                </li>
                <li>
                  <code translate="no" className="mono text-[#4FD1C5]">
                    ssh -N -L 8090:127.0.0.1:8090 host
                  </code>{' '}
                  — check local SSH tunnel when using loopback bind
                </li>
              </ul>
            </div>
          ) : null}
        </section>
      </main>
    );
  }

  const phaseText = health ? 'Verifying session…' : 'Connecting to control plane…';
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
          <span className="grid size-16 place-items-center rounded-[20px] border border-white/12 bg-[#111118] shadow-[0_0_40px_rgba(123,97,255,0.16)]">
            <BrandMark size={36} variant="gradient" />
          </span>
          <span
            translate="no"
            className="font-display text-[1.75rem] font-bold leading-none tracking-[-0.03em] text-[#F8FAFC]"
          >
            waygate
          </span>
        </div>

        <div
          role="progressbar"
          aria-label="Control plane boot progress"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={progressPct}
          className="h-[3px] w-[220px] max-w-full overflow-hidden rounded-full bg-[#171721]"
        >
          <div
            className={cn(
              'h-full rounded-full bg-[linear-gradient(90deg,#7B61FF_0%,#4FD1C5_100%)]',
              !reducedMotion && 'transition-[width] duration-300 ease-out',
            )}
            style={{ width: `${progressPct}%` }}
          />
        </div>

        <div className="flex flex-col items-center gap-3">
          <p className="type-body text-[#A0A4B8]" aria-live="polite">
            {phaseText}
          </p>
          <span
            translate="no"
            className="type-mono-sm rounded-full border border-white/10 bg-[#0D0D14] px-4 py-1.5 text-[#8B8FA3]"
          >
            GET /api/v1/health → GET /api/v1/auth/me
          </span>
        </div>
      </div>

      <div className="flex h-9 items-center justify-center">
        {health ? (
          <div
            role="status"
            className="type-mono-sm inline-flex items-center gap-2 rounded-full border border-[#34D399]/35 bg-[#102C26] px-4 py-1.5 text-[#34D399]"
          >
            <span className="size-1.5 shrink-0 rounded-full bg-[#34D399]" aria-hidden="true" />
            <span>
              Healthy · {formatVersion(health.version)} · {health.web_embedded ? 'embedded' : 'standalone'}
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
