import { Button, InlineAlertBanner, InsetMiniTile, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useSystemBackup } from '../hooks/useSystemBackup';
import { formatBackupSize } from '../model/settingsUtils';

export function SystemBackupTab() {
  const { t } = useI18n();
  const state = useSystemBackup();

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
      <section
        aria-labelledby="system-runtime-heading"
        className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6"
      >
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-line-divider pb-4">
          <div className="flex flex-col gap-1">
            <h2 id="system-runtime-heading" className="type-heading-display text-fg">
              {t('settings.system.runtimeHeading')}
            </h2>
            <p className="type-body text-fg-secondary">{t('settings.system.runtimeDescription')}</p>
          </div>
          {state.health ? (
            <StatusBadge
              variant={state.isHealthy ? 'up' : 'degraded'}
              label={state.isHealthy ? t('settings.system.healthyBadge') : state.health.status}
            />
          ) : null}
        </div>

        {state.isHealthLoading ? (
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Skeleton variant="row" />
            <Skeleton variant="row" />
            <Skeleton variant="row" />
            <Skeleton variant="row" />
          </div>
        ) : state.healthError ? (
          <InlineAlertBanner
            severity="error"
            code={state.healthError.code}
            message={state.healthError.message}
            action={{ label: t('settings.retry'), onClick: state.retryHealth }}
          />
        ) : state.health ? (
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <InsetMiniTile
              label={t('settings.system.tileStatus')}
              value={state.isHealthy ? t('settings.system.healthyBadge') : state.health.status}
              tone={state.isHealthy ? 'ok' : 'warn'}
            />
            <InsetMiniTile label={t('settings.system.tileVersion')} value={state.health.version || 'dev'} />
            <InsetMiniTile
              label={t('settings.system.tileBuildCommit')}
              value={state.health.commit || 'unknown'}
            />
            <InsetMiniTile
              label={t('settings.system.tileEmbeddedWeb')}
              value={
                state.health.web_embedded
                  ? t('settings.system.embeddedValue')
                  : t('settings.system.externalValue')
              }
            />
          </div>
        ) : null}
      </section>

      <section
        aria-labelledby="system-backup-heading"
        className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6"
      >
        <div className="flex flex-col gap-1 border-b border-line-divider pb-4">
          <h2 id="system-backup-heading" className="type-heading-display text-fg">
            {t('settings.system.backupHeading')}
          </h2>
          <p className="type-body text-fg-secondary">
            {t('settings.system.backupDescriptionPrefix')} <code className="type-mono-sm">VACUUM INTO</code>{' '}
            {t('settings.system.backupDescriptionSuffix')}
          </p>
        </div>

        <InlineAlertBanner severity="info" message={t('settings.system.backupSecurityNotice')} />

        {state.backupError ? (
          <InlineAlertBanner
            severity="error"
            code={state.backupError.code}
            message={state.backupError.message}
            retryAfterSec={state.backupError.retryAfterSec}
          />
        ) : null}

        {state.lastBackupInfo ? (
          <div className="flex items-center justify-between gap-3 rounded-md bg-capsule/60 px-3.5 py-2.5">
            <span className="type-meta text-fg-secondary">{t('settings.system.lastSnapshotLabel')}</span>
            <span translate="no" className="type-mono-sm text-ok">
              {state.lastBackupInfo.filename} ({formatBackupSize(state.lastBackupInfo.bytes)})
            </span>
          </div>
        ) : null}

        <div className="mt-auto flex items-center justify-end pt-2">
          <Button variant="primary" size="md" loading={state.isDownloading} onClick={state.downloadBackup}>
            {state.isDownloading
              ? t('settings.system.downloadingButton')
              : t('settings.system.downloadButton')}
          </Button>
        </div>
      </section>
    </div>
  );
}
