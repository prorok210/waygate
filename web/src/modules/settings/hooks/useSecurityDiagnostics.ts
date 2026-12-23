import { useQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { settingsQueries } from '../api/settings.queries';
import type { SystemErrorState } from './useSystemDatabase';

export function useSecurityDiagnostics() {
  const { isOperator } = useOptionalAuth();
  const { t } = useI18n();

  const proxyCheckQuery = useQuery({
    ...settingsQueries.proxyCheck(),
    enabled: isOperator,
  });

  const encryptionQuery = useQuery({
    ...settingsQueries.encryptionHealth(),
    enabled: isOperator,
  });

  const proxyCheckError: SystemErrorState | null = proxyCheckQuery.error
    ? {
        code: proxyCheckQuery.error instanceof ApiError ? proxyCheckQuery.error.code : undefined,
        message:
          proxyCheckQuery.error instanceof ApiError
            ? proxyCheckQuery.error.error
            : t('settings.system.proxyCheck.loadError'),
      }
    : null;

  const encryptionError: SystemErrorState | null = encryptionQuery.error
    ? {
        code: encryptionQuery.error instanceof ApiError ? encryptionQuery.error.code : undefined,
        message:
          encryptionQuery.error instanceof ApiError
            ? encryptionQuery.error.error
            : t('settings.system.encryptionHealth.loadError'),
      }
    : null;

  return {
    isOperator,
    proxyCheck: proxyCheckQuery.data,
    isProxyCheckLoading: proxyCheckQuery.isLoading && !proxyCheckQuery.data,
    isProxyCheckRefreshing: proxyCheckQuery.isFetching && Boolean(proxyCheckQuery.data),
    proxyCheckError,
    refreshProxyCheck: () => void proxyCheckQuery.refetch(),
    encryptionHealth: encryptionQuery.data,
    isEncryptionLoading: encryptionQuery.isLoading && !encryptionQuery.data,
    isEncryptionRefreshing: encryptionQuery.isFetching && Boolean(encryptionQuery.data),
    encryptionError,
    refreshEncryptionHealth: () => void encryptionQuery.refetch(),
  };
}
