import { useState } from 'react';
import type { Schemas } from '@/api/types';
import {
  Button,
  Copy,
  DetailCodeBlock,
  DetailMetricGrid,
  DetailSection,
  DetailTimestampTile,
  EntityDetailDrawer,
  InsetMiniTile,
  StatusBadge,
  useToast,
} from '@/common/ui';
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
    <EntityDetailDrawer
      open={Boolean(entry)}
      onOpenChange={(next) => {
        if (!next) {
          setCopiedMeta(false);
          onClose();
        }
      }}
      width={480}
      title={entry ? t('audit.drawer.title', { id: entry.id }) : t('audit.drawer.titleFallback')}
      closeLabel={t('audit.drawer.closeLabel')}
      closeButtonLabel={t('audit.drawer.close')}
      hideFooter={!entry}
      leadingActions={
        entry ? (
          <Button
            variant="secondary"
            size="md"
            leftIcon={<Copy size={14} />}
            onClick={() => {
              void handleCopyMeta(entry.meta);
            }}
          >
            {copiedMeta ? t('audit.drawer.copied') : t('audit.drawer.copyMeta')}
          </Button>
        ) : undefined
      }
      badges={
        entry ? <StatusBadge tone={classifyAuditActionTone(entry.action)} label={entry.action} /> : undefined
      }
    >
      {entry ? (
        <>
          <DetailMetricGrid>
            <InsetMiniTile label={t('audit.drawer.tileActor')} value={entry.actor} />
            <InsetMiniTile
              label={t('audit.drawer.tileTarget')}
              value={`${entry.target_kind}${entry.target_id ? `:${entry.target_id}` : ''}`}
            />
            <DetailTimestampTile
              label={t('audit.drawer.tileTimestamp')}
              iso={entry.created_at}
              className="col-span-2"
            />
          </DetailMetricGrid>

          <DetailSection title={t('audit.drawer.metaPayloadHeading')}>
            <DetailCodeBlock code={JSON.stringify(entry.meta ?? {}, null, 2)} />
          </DetailSection>
        </>
      ) : null}
    </EntityDetailDrawer>
  );
}
