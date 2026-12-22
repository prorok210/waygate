import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { Button, Copy, Drawer, InsetMiniTile, StatusBadge, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { classifyAuditActionTone } from '../model/auditFormat';

export interface AuditDetailDrawerProps {
  entry: Schemas['AuditDTO'] | null;
  onClose: () => void;
}

export function AuditDetailDrawer({ entry, onClose }: AuditDetailDrawerProps) {
  const { toast } = useToast();
  const { t } = useI18n();
  const [copiedMeta, setCopiedMeta] = useState(false);

  const handleCopyMeta = async (meta: Record<string, unknown> | null) => {
    try {
      await navigator.clipboard.writeText(JSON.stringify(meta ?? {}, null, 2));
      setCopiedMeta(true);
      toast({ severity: 'success', title: t('audit.drawer.toastCopiedTitle') });
      setTimeout(() => setCopiedMeta(false), 2000);
    } catch {
      toast({
        severity: 'error',
        title: t('audit.drawer.toastClipboardTitle'),
        description: t('audit.drawer.toastClipboardDesc'),
      });
    }
  };

  return (
    <Drawer
      open={Boolean(entry)}
      onOpenChange={(next) => {
        if (!next) {
          setCopiedMeta(false);
          onClose();
        }
      }}
      side="right"
      width={480}
      title={entry ? t('audit.drawer.title', { id: entry.id }) : t('audit.drawer.titleFallback')}
      subtitle={entry ? entry.action : undefined}
      closeLabel={t('audit.drawer.closeLabel')}
      footer={
        entry ? (
          <>
            <Button
              variant="secondary"
              leftIcon={<Copy size={14} />}
              onClick={() => {
                void handleCopyMeta(entry.meta);
              }}
            >
              {copiedMeta ? t('audit.drawer.copied') : t('audit.drawer.copyMeta')}
            </Button>
            <Button
              variant="primary"
              onClick={() => {
                setCopiedMeta(false);
                onClose();
              }}
            >
              {t('audit.drawer.close')}
            </Button>
          </>
        ) : undefined
      }
    >
      {entry ? (
        <div className="flex flex-col gap-4">
          <div className="flex items-center gap-2">
            <StatusBadge tone={classifyAuditActionTone(entry.action)} label={entry.action} />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <InsetMiniTile label={t('audit.drawer.tileActor')} value={entry.actor} />
            <InsetMiniTile label={t('audit.drawer.tileAction')} value={entry.action} />
            <InsetMiniTile
              label={t('audit.drawer.tileTarget')}
              value={`${entry.target_kind}${entry.target_id ? `:${entry.target_id}` : ''}`}
            />
            <InsetMiniTile
              label={t('audit.drawer.tileTimestamp')}
              value={formatUtcTimestamp(entry.created_at)}
            />
          </div>

          <div className="flex flex-col gap-2">
            <span className="type-header text-fg-secondary">{t('audit.drawer.metaPayloadHeading')}</span>
            <pre
              translate="no"
              className="type-mono overflow-x-auto rounded-md border border-line-hairline bg-input p-4 text-fg-code"
            >
              <code>{JSON.stringify(entry.meta ?? {}, null, 2)}</code>
            </pre>
          </div>
        </div>
      ) : null}
    </Drawer>
  );
}
