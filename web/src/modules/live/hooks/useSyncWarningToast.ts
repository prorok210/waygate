import { useEffect } from 'react';
import { registerSyncWarningHandler, type SyncWarningHandler } from '@/api/client';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';

export type SyncWarningSubscriber = (handler: SyncWarningHandler) => () => void;

export function useSyncWarningToast(subscribe: SyncWarningSubscriber = registerSyncWarningHandler): void {
  const { toast } = useToast();
  const { t } = useI18n();

  useEffect(() => {
    return subscribe((warning) => {
      toast({
        id: 'sync-warning',
        severity: 'warning',
        title: t('live.syncWarningTitle'),
        description: warning,
      });
    });
  }, [subscribe, t, toast]);
}
