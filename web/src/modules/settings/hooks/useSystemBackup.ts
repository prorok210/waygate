import { useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { authQueries, useAuth } from '@/modules/auth';
import { settingsMutations } from '../api/settings.mutations';
import { formatBackupSize } from '../model/settingsUtils';

export interface BackupErrorState {
  code?: string;
  message: string;
  retryAfterSec?: number | null;
}

export function useSystemBackup() {
  const { health: authHealth } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();

  const [backupError, setBackupError] = useState<BackupErrorState | null>(null);
  const [lastBackupInfo, setLastBackupInfo] = useState<{ filename: string; bytes: number } | null>(null);

  const healthQuery = useQuery({
    ...authQueries.health(),
    initialData: authHealth ?? undefined,
  });

  const backupMutation = useMutation({
    ...settingsMutations.backup(),
    onSuccess: (result) => {
      setBackupError(null);
      const filename = result.filename || 'waygate-backup.db';
      const objectUrl = URL.createObjectURL(result.blob);
      try {
        const anchor = document.createElement('a');
        anchor.href = objectUrl;
        anchor.download = filename;
        anchor.style.display = 'none';
        document.body.appendChild(anchor);
        anchor.click();
        anchor.remove();
      } finally {
        URL.revokeObjectURL(objectUrl);
      }

      const byteSize = result.blob.size || result.contentLength || 0;
      setLastBackupInfo({ filename, bytes: byteSize });
      toast({
        severity: 'success',
        title: t('settings.system.backupToastTitle'),
        description: `${filename} (${formatBackupSize(byteSize)})`,
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setBackupError({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
        return;
      }
      setBackupError({
        message: err instanceof Error ? err.message : t('settings.system.backupError'),
      });
    },
  });

  const health = healthQuery.data;
  const healthError =
    healthQuery.error && !health
      ? {
          code: healthQuery.error instanceof ApiError ? healthQuery.error.code : undefined,
          message:
            healthQuery.error instanceof ApiError
              ? healthQuery.error.error
              : t('settings.system.healthLoadError'),
        }
      : null;

  return {
    health,
    isHealthy: health?.status === 'ok',
    isHealthLoading: healthQuery.isLoading && !health,
    healthError,
    retryHealth: () => void healthQuery.refetch(),
    backupError,
    lastBackupInfo,
    isDownloading: backupMutation.isPending,
    downloadBackup: () => backupMutation.mutate(),
  };
}
