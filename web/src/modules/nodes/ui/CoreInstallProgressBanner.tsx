import type { CoreInstallStatusDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Check, InlineAlertBanner, LiveDot } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  CORE_INSTALL_ACTIVE_STAGES,
  type CoreInstallActiveStage,
  getCoreInstallStageIndex,
  getInstallableCoreLabel,
  isCoreInstallActive,
  sanitizeInstallErrorMessage,
  versionsMatch,
} from '../model/coreInstall';

export interface CoreInstallProgressBannerProps {
  status: CoreInstallStatusDTO;
  onDismiss?: () => void;
  className?: string;
}

const STAGE_KEY_MAP: Record<
  CoreInstallActiveStage,
  | 'nodes.coreInstall.stages.downloading'
  | 'nodes.coreInstall.stages.verifying'
  | 'nodes.coreInstall.stages.testing'
  | 'nodes.coreInstall.stages.switching'
  | 'nodes.coreInstall.stages.restarting'
> = {
  downloading: 'nodes.coreInstall.stages.downloading',
  verifying: 'nodes.coreInstall.stages.verifying',
  testing: 'nodes.coreInstall.stages.testing',
  switching: 'nodes.coreInstall.stages.switching',
  restarting: 'nodes.coreInstall.stages.restarting',
};

export function CoreInstallProgressBanner({ status, onDismiss, className }: CoreInstallProgressBannerProps) {
  const { t } = useI18n();

  if (status.state === 'idle') {
    return null;
  }

  const dismissAction = onDismiss ? { label: t('nodes.dialogs.close'), onClick: onDismiss } : undefined;
  const targetVersion = status.version?.trim() || '';
  const previousVersion = status.previous_version?.trim() || '';
  const sanitizedError = sanitizeInstallErrorMessage(status.error);
  const core = getInstallableCoreLabel(status.core_type);

  if (isCoreInstallActive(status.state)) {
    const activeStageIdx = getCoreInstallStageIndex(status.state);
    const clampedPct = Math.max(0, Math.min(100, Math.round(status.progress_pct || 0)));

    const title = targetVersion
      ? status.reinstall
        ? t('nodes.coreInstall.progress.reinstallingTitle', { core, version: targetVersion })
        : t('nodes.coreInstall.progress.installingTitle', { core, version: targetVersion })
      : status.reinstall
        ? t('nodes.coreInstall.progress.reinstallingGeneric', { core })
        : t('nodes.coreInstall.progress.installingGeneric', { core });

    const showVersionTransition =
      Boolean(previousVersion) && Boolean(targetVersion) && !versionsMatch(previousVersion, targetVersion);

    return (
      <section
        data-testid="core-install-progress-banner"
        data-install-state={status.state}
        role="status"
        aria-live="polite"
        className={cn(
          'waygate-card flex flex-col gap-3 rounded-lg border border-info/35 bg-info-tint/50 px-5 py-3.5',
          className,
        )}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2.5">
            <LiveDot tone="info" live size="sm" />
            <span className="type-table font-semibold text-fg">{title}</span>
            {showVersionTransition ? (
              <span
                translate="no"
                className="type-mono-sm rounded-sm border border-line-hairline bg-surface px-2 py-0.5 text-fg-secondary"
              >
                {t('nodes.coreInstall.progress.versionTransition', {
                  previous: previousVersion,
                  target: targetVersion,
                })}
              </span>
            ) : null}
          </div>
          <span
            data-testid="core-install-progress-pct"
            className="type-mono-sm font-semibold text-info tabular-nums"
          >
            {clampedPct}%
          </span>
        </div>

        <div
          role="progressbar"
          aria-label={t('nodes.coreInstall.progress.progressBarAria', { core })}
          aria-valuenow={clampedPct}
          aria-valuemin={0}
          aria-valuemax={100}
          className="h-1.5 w-full overflow-hidden rounded-full bg-input"
        >
          <div
            className="h-full origin-left rounded-full bg-accent-signal transition-transform duration-300 ease-out"
            style={{ transform: `scaleX(${Math.max(0, Math.min(1, clampedPct / 100))})` }}
          />
        </div>

        <ol
          data-testid="core-install-stepper"
          className="flex flex-wrap items-center gap-x-2 gap-y-1.5 text-[0.75rem]"
        >
          {CORE_INSTALL_ACTIVE_STAGES.map((stage, idx) => {
            const isCompleted = idx < activeStageIdx;
            const isCurrent = idx === activeStageIdx;
            return (
              <li
                key={stage}
                data-testid={`core-install-stage-${stage}`}
                data-stage-status={isCompleted ? 'completed' : isCurrent ? 'current' : 'upcoming'}
                aria-current={isCurrent ? 'step' : undefined}
                className="inline-flex items-center gap-1.5"
              >
                <span
                  className={cn(
                    'inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full border text-[0.625rem] font-semibold tabular-nums',
                    isCompleted
                      ? 'border-ok/40 bg-ok-tint text-ok'
                      : isCurrent
                        ? 'border-accent-signal bg-accent-signal text-canvas'
                        : 'border-line-hairline bg-surface text-fg-muted',
                  )}
                >
                  {isCompleted ? <Check size={10} aria-hidden="true" /> : idx + 1}
                </span>
                <span
                  className={cn(
                    isCompleted ? 'text-ok' : isCurrent ? 'font-semibold text-fg' : 'text-fg-muted',
                  )}
                >
                  {t(STAGE_KEY_MAP[stage])}
                </span>
                {idx < CORE_INSTALL_ACTIVE_STAGES.length - 1 ? (
                  <span aria-hidden="true" className="text-fg-muted">
                    →
                  </span>
                ) : null}
              </li>
            );
          })}
        </ol>
      </section>
    );
  }

  if (status.state === 'succeeded') {
    const message =
      targetVersion && previousVersion && !versionsMatch(previousVersion, targetVersion)
        ? t('nodes.coreInstall.progress.succeededUpgradedMessage', {
            core,
            previous: previousVersion,
            version: targetVersion,
          })
        : targetVersion && status.reinstall
          ? t('nodes.coreInstall.progress.succeededReinstalledMessage', { core, version: targetVersion })
          : targetVersion
            ? t('nodes.coreInstall.progress.succeededInstalledMessage', { core, version: targetVersion })
            : t('nodes.coreInstall.progress.succeededFallbackMessage', { core });

    return (
      <div data-testid="core-install-progress-banner" data-install-state="succeeded" className={className}>
        <InlineAlertBanner
          severity="success"
          title={t('nodes.coreInstall.progress.succeededTitle', { core })}
          code={targetVersion || undefined}
          message={message}
          action={dismissAction}
        />
      </div>
    );
  }

  if (status.state === 'rolled_back') {
    const message = previousVersion
      ? t('nodes.coreInstall.progress.rolledBackVersionMessage', { previous: previousVersion })
      : t('nodes.coreInstall.progress.rolledBackGenericMessage');

    return (
      <div data-testid="core-install-progress-banner" data-install-state="rolled_back" className={className}>
        <InlineAlertBanner
          severity="warning"
          title={t('nodes.coreInstall.progress.rolledBackTitle')}
          code="rolled_back"
          message={message}
          details={sanitizedError ? [sanitizedError] : undefined}
          action={dismissAction}
        />
      </div>
    );
  }

  const errorDetail = sanitizedError || t('nodes.coreInstall.progress.failedNoDetail');
  const failedMessage = targetVersion
    ? t('nodes.coreInstall.progress.failedVersionMessage', {
        core,
        version: targetVersion,
        error: errorDetail,
      })
    : t('nodes.coreInstall.progress.failedGenericMessage', { core, error: errorDetail });

  return (
    <div data-testid="core-install-progress-banner" data-install-state="failed" className={className}>
      <InlineAlertBanner
        severity="error"
        title={t('nodes.coreInstall.progress.failedTitle', { core })}
        code="failed"
        message={failedMessage}
        action={dismissAction}
      />
    </div>
  );
}
