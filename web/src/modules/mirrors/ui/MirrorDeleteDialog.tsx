import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { ConfirmDialog } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface MirrorDeleteDialogProps {
  mirror: Schemas['MirrorDTO'] | null;
  onOpenChange: (open: boolean) => void;
  loading: boolean;
  onConfirm: (mirror: Schemas['MirrorDTO'], cleanupDns: boolean) => Promise<void>;
}

export function MirrorDeleteDialog({ mirror, onOpenChange, loading, onConfirm }: MirrorDeleteDialogProps) {
  return (
    <MirrorDeleteDialogInner
      key={mirror ? `delete-mirror-${mirror.id}` : 'delete-mirror-closed'}
      mirror={mirror}
      onOpenChange={onOpenChange}
      loading={loading}
      onConfirm={onConfirm}
    />
  );
}

function MirrorDeleteDialogInner({ mirror, onOpenChange, loading, onConfirm }: MirrorDeleteDialogProps) {
  const { t } = useI18n();
  const canCleanupDns = Boolean(mirror?.auto_dns && mirror?.dns_provider_id);
  const [cleanupDns, setCleanupDns] = useState(canCleanupDns);

  return (
    <ConfirmDialog
      open={Boolean(mirror)}
      onOpenChange={onOpenChange}
      variant="destructive"
      title={mirror ? t('mirrors.dialogs.deleteTitle', { domain: mirror.domain }) : ''}
      description={t('mirrors.dialogs.deleteDescription')}
      confirmLabel={t('mirrors.dialogs.deleteConfirm')}
      cancelLabel={t('mirrors.dialogs.cancel')}
      closeLabel={t('common.dialog.closeAria')}
      loading={loading}
      onConfirm={async () => {
        if (!mirror) return;
        await onConfirm(mirror, canCleanupDns && cleanupDns);
      }}
    >
      {canCleanupDns ? (
        <label className="flex cursor-pointer items-start gap-2.5 rounded-md border border-line-hairline bg-input px-3 py-2.5">
          <input
            type="checkbox"
            checked={cleanupDns}
            onChange={(e) => setCleanupDns(e.target.checked)}
            className="mt-0.5 size-4 accent-accent"
            data-testid="mirror-delete-cleanup-dns"
          />
          <span className="flex flex-col gap-0.5">
            <span className="type-table text-fg">{t('mirrors.dialogs.cleanupDnsLabel')}</span>
            <span className="type-meta text-fg-secondary">{t('mirrors.dialogs.cleanupDnsHelper')}</span>
          </span>
        </label>
      ) : null}
    </ConfirmDialog>
  );
}
