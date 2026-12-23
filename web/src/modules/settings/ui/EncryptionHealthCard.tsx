import type { Schemas } from '@/api/types';
import { Button, InlineAlertBanner, InsetMiniTile, Pill, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { SystemErrorState } from '../hooks/useSystemDatabase';

export interface EncryptionHealthCardProps {
  data?: Schemas['EncryptionHealthResponse'];
  loading: boolean;
  refreshing: boolean;
  error: SystemErrorState | null;
  onRefresh: () => void;
}

export function EncryptionHealthCard({
  data,
  loading,
  refreshing,
  error,
  onRefresh,
}: EncryptionHealthCardProps) {
  const { t } = useI18n();

  const translateWarning = (code: string): string => {
    switch (code) {
      case 'cipher_unavailable':
        return t('settings.system.encryptionHealth.warnings.cipher_unavailable');
      case 'legacy_v1_present':
        return t('settings.system.encryptionHealth.warnings.legacy_v1_present');
      case 'strict_v2_disabled':
        return t('settings.system.encryptionHealth.warnings.strict_v2_disabled');
      case 'multiple_keyring_keys':
        return t('settings.system.encryptionHealth.warnings.multiple_keyring_keys');
      default:
        return code;
    }
  };

  const isHealthy = data?.status === 'ok';
  const warnings = data?.warnings ?? [];
  const legacyEntries = data
    ? Object.entries(data.legacy_v1_by_column ?? {}).filter(([, count]) => count > 0)
    : [];

  return (
    <section
      aria-labelledby="system-encryption-health-heading"
      className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6"
    >
      <div className="flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="flex min-w-0 flex-col gap-1 sm:flex-1">
          <h2 id="system-encryption-health-heading" className="type-heading-display text-fg">
            {t('settings.system.encryptionHealth.heading')}
          </h2>
          <p className="type-body text-fg-secondary">{t('settings.system.encryptionHealth.description')}</p>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          {data ? (
            <StatusBadge
              variant={isHealthy ? 'up' : 'degraded'}
              label={
                isHealthy
                  ? t('settings.system.encryptionHealth.okBadge')
                  : t('settings.system.encryptionHealth.warningBadge')
              }
            />
          ) : null}
          <Button variant="secondary" size="sm" loading={refreshing} onClick={onRefresh}>
            {t('settings.system.databaseRefreshButton')}
          </Button>
        </div>
      </div>

      {loading ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Skeleton variant="row" />
          <Skeleton variant="row" />
          <Skeleton variant="row" />
          <Skeleton variant="row" />
        </div>
      ) : error && !data ? (
        <InlineAlertBanner
          severity="error"
          code={error.code}
          message={error.message}
          action={{ label: t('settings.retry'), onClick: onRefresh }}
        />
      ) : data ? (
        <div className="flex flex-col gap-4">
          {error ? (
            <InlineAlertBanner
              severity="error"
              code={error.code}
              message={error.message}
              action={{ label: t('settings.retry'), onClick: onRefresh }}
            />
          ) : null}

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <InsetMiniTile
              label={t('settings.system.encryptionHealth.tileActiveKey')}
              value={data.active_key_id || t('settings.system.encryptionHealth.unconfigured')}
              tone={data.configured ? 'ok' : 'warn'}
            />
            <InsetMiniTile
              label={t('settings.system.encryptionHealth.tileStrictV2')}
              value={
                data.strict_v2
                  ? t('settings.system.encryptionHealth.enabled')
                  : t('settings.system.encryptionHealth.disabled')
              }
              tone={data.strict_v2 ? 'ok' : 'warn'}
            />
            <InsetMiniTile
              label={t('settings.system.encryptionHealth.tileKeyringCount')}
              value={String(data.keyring_key_count)}
            />
            <InsetMiniTile
              label={t('settings.system.encryptionHealth.tileLegacyRows')}
              value={String(data.legacy_v1_rows)}
              tone={data.legacy_v1_rows > 0 ? 'warn' : 'ok'}
            />
          </div>

          {legacyEntries.length > 0 ? (
            <div className="flex flex-wrap items-center gap-1.5">
              {legacyEntries.map(([col, count]) => (
                <Pill key={col} size="sm" translate="no" className="mono bg-warn-tint text-warn">
                  {col}: {count}
                </Pill>
              ))}
            </div>
          ) : null}

          {warnings.length > 0 ? (
            <div className="flex flex-col gap-2">
              {warnings.map((code) => (
                <InlineAlertBanner
                  key={code}
                  severity="warning"
                  code={code}
                  message={translateWarning(code)}
                />
              ))}
            </div>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
