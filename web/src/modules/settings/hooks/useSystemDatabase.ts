import { useQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useI18n } from '@/i18n';
import { authQueries, useAuth } from '@/modules/auth';
import { settingsQueries } from '../api/settings.queries';

export interface SystemErrorState {
  code?: string;
  message: string;
}

export function useSystemDatabase() {
  const { health: authHealth } = useAuth();
  const { t } = useI18n();

  const healthQuery = useQuery({
    ...authQueries.health(),
    initialData: authHealth ?? undefined,
  });

  const databaseQuery = useQuery({
    ...settingsQueries.database(),
  });

  const health = healthQuery.data;
  const healthError: SystemErrorState | null =
    healthQuery.error && !health
      ? {
          code: healthQuery.error instanceof ApiError ? healthQuery.error.code : undefined,
          message:
            healthQuery.error instanceof ApiError
              ? healthQuery.error.error
              : t('settings.system.healthLoadError'),
        }
      : null;

  const database = databaseQuery.data;
  const databaseError: SystemErrorState | null = databaseQuery.error
    ? {
        code: databaseQuery.error instanceof ApiError ? databaseQuery.error.code : undefined,
        message:
          databaseQuery.error instanceof ApiError
            ? databaseQuery.error.error
            : t('settings.system.databaseLoadError'),
      }
    : null;

  const poolUsagePercent =
    database && database.pool.max_conns > 0
      ? Math.min(100, Math.round((database.pool.acquired_conns / database.pool.max_conns) * 100))
      : 0;

  return {
    health,
    isHealthy: health?.status === 'ok',
    isHealthLoading: healthQuery.isLoading && !health,
    healthError,
    retryHealth: () => void healthQuery.refetch(),
    database,
    isDatabaseHealthy: database?.status === 'ok',
    isDatabaseLoading: databaseQuery.isLoading && !database,
    isDatabaseRefreshing: databaseQuery.isFetching && Boolean(database),
    databaseError,
    poolUsagePercent,
    refreshDatabase: () => void databaseQuery.refetch(),
  };
}
