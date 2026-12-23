import { Button, InlineAlertBanner, InsetMiniTile, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useSecurityDiagnostics } from '../hooks/useSecurityDiagnostics';
import { useSystemDatabase } from '../hooks/useSystemDatabase';
import { EncryptionHealthCard } from './EncryptionHealthCard';
import { ProxyTLSSelfCheckCard } from './ProxyTLSSelfCheckCard';

export function SystemTab() {
  const { t } = useI18n();
  const state = useSystemDatabase();
  const diagnostics = useSecurityDiagnostics();

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
      <section
        aria-labelledby="system-runtime-heading"
        className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6"
      >
        <div className="flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between">
          <div className="flex min-w-0 flex-col gap-1 sm:flex-1">
            <h2 id="system-runtime-heading" className="type-heading-display text-fg">
              {t('settings.system.runtimeHeading')}
            </h2>
            <p className="type-body text-fg-secondary">{t('settings.system.runtimeDescription')}</p>
          </div>
          {state.health ? (
            <div className="flex shrink-0 items-center">
              <StatusBadge
                variant={state.isHealthy ? 'up' : 'degraded'}
                label={state.isHealthy ? t('settings.system.healthyBadge') : state.health.status}
              />
            </div>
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
              value={state.health.commit || t('settings.system.unknownCommit')}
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
        aria-labelledby="system-database-heading"
        className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6"
      >
        <div className="flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between">
          <div className="flex min-w-0 flex-col gap-1 sm:flex-1">
            <h2 id="system-database-heading" className="type-heading-display text-fg">
              {t('settings.system.databaseHeading')}
            </h2>
            <p className="type-body text-fg-secondary">{t('settings.system.databaseDescription')}</p>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            {state.database ? (
              <StatusBadge
                variant={state.isDatabaseHealthy ? 'up' : 'degraded'}
                label={
                  state.isDatabaseHealthy
                    ? t('settings.system.databaseHealthyBadge')
                    : t('settings.system.databaseDegradedBadge')
                }
              />
            ) : null}
            <Button
              variant="secondary"
              size="sm"
              loading={state.isDatabaseRefreshing}
              onClick={state.refreshDatabase}
            >
              {t('settings.system.databaseRefreshButton')}
            </Button>
          </div>
        </div>

        {state.isDatabaseLoading ? (
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Skeleton variant="row" />
            <Skeleton variant="row" />
            <Skeleton variant="row" />
            <Skeleton variant="row" />
          </div>
        ) : state.databaseError && !state.database ? (
          <InlineAlertBanner
            severity="error"
            code={state.databaseError.code}
            message={state.databaseError.message}
            action={{ label: t('settings.retry'), onClick: state.refreshDatabase }}
          />
        ) : state.database ? (
          <div className="flex flex-col gap-4">
            {state.databaseError ? (
              <InlineAlertBanner
                severity="error"
                code={state.databaseError.code}
                message={state.databaseError.message}
                action={{ label: t('settings.retry'), onClick: state.refreshDatabase }}
              />
            ) : !state.isDatabaseHealthy ? (
              <InlineAlertBanner
                severity="warning"
                message={t('settings.system.databaseDegradedNotice')}
                action={{ label: t('settings.retry'), onClick: state.refreshDatabase }}
              />
            ) : null}

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <InsetMiniTile
                label={t('settings.system.tileEngine')}
                value={t('settings.system.enginePostgresql')}
                tone={state.isDatabaseHealthy ? 'ok' : 'warn'}
              />
              <InsetMiniTile
                label={t('settings.system.tileServerVersion')}
                value={state.database.server_version || '—'}
              />
              <InsetMiniTile
                label={t('settings.system.tileSchemaVersion')}
                value={state.database.schema_version > 0 ? `v${state.database.schema_version}` : '—'}
              />
              <InsetMiniTile
                label={t('settings.system.tilePoolConnections')}
                value={`${state.database.pool.acquired_conns} / ${state.database.pool.max_conns}`}
                secondary={t('settings.system.poolSecondary', {
                  idle: state.database.pool.idle_conns,
                  total: state.database.pool.total_conns,
                })}
                meter={
                  state.database.pool.max_conns > 0
                    ? { percent: state.poolUsagePercent, autoEscalate: true }
                    : undefined
                }
              />
            </div>
          </div>
        ) : null}

        <div className="mt-auto">
          <InlineAlertBanner severity="info" message={t('settings.system.databaseBackupNotice')} />
        </div>
      </section>

      {diagnostics.isOperator ? (
        <>
          <ProxyTLSSelfCheckCard
            data={diagnostics.proxyCheck}
            loading={diagnostics.isProxyCheckLoading}
            refreshing={diagnostics.isProxyCheckRefreshing}
            error={diagnostics.proxyCheckError}
            onRefresh={diagnostics.refreshProxyCheck}
          />
          <EncryptionHealthCard
            data={diagnostics.encryptionHealth}
            loading={diagnostics.isEncryptionLoading}
            refreshing={diagnostics.isEncryptionRefreshing}
            error={diagnostics.encryptionError}
            onRefresh={diagnostics.refreshEncryptionHealth}
          />
        </>
      ) : null}
    </div>
  );
}
