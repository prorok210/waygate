import { Button, Dialog, InlineAlertBanner, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatDnsSyncTtlLabel, isCloudflareDnsKind, type NodeDnsSyncPreview } from '../model/dnsSync';

export interface NodeDnsSyncDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  providerName: string;
  providerKind: string;
  preview: NodeDnsSyncPreview;
  loading?: boolean;
  onConfirm: () => void;
}

export function NodeDnsSyncDialog({
  open,
  onOpenChange,
  providerName,
  providerKind,
  preview,
  loading = false,
  onConfirm,
}: NodeDnsSyncDialogProps) {
  const { t } = useI18n();
  const isCloudflare = isCloudflareDnsKind(providerKind);
  const ttlLabel = formatDnsSyncTtlLabel(preview.ttl, t, { isCloudflare, proxied: preview.proxied });

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!loading) onOpenChange(next);
      }}
      size="sm"
      title={t('nodes.dnsSync.dialogTitle')}
      description={t('nodes.dnsSync.dialogDescription', { provider: providerName })}
      closeLabel={t('common.dialog.closeAria')}
      footer={
        <div className="flex w-full items-center justify-end gap-2">
          <Button type="button" variant="ghost" disabled={loading} onClick={() => onOpenChange(false)}>
            {t('nodes.dialogs.cancel')}
          </Button>
          <Button
            type="button"
            variant="primary"
            loading={loading}
            disabled={!preview.ready}
            data-testid="node-sync-dns-confirm-btn"
            onClick={onConfirm}
          >
            {t('nodes.dnsSync.confirmAction')}
          </Button>
        </div>
      }
    >
      <div className="flex flex-col gap-3.5">
        <div className="rounded-md border border-line-hairline bg-input/60 px-3.5 py-2.5">
          <dl className="m-0 flex flex-col gap-2 text-[0.8125rem]">
            <div className="flex items-baseline justify-between gap-3">
              <dt className="type-meta text-fg-muted">{t('nodes.dnsSync.targetDomainLabel')}</dt>
              <dd translate="no" className="type-mono-sm m-0 wrap-anywhere font-medium text-fg">
                {preview.domain || '—'}
              </dd>
            </div>
            <div className="flex items-baseline justify-between gap-3">
              <dt className="type-meta text-fg-muted">{t('nodes.dnsSync.ttlLabel')}</dt>
              <dd className="type-mono-sm m-0 text-fg">{ttlLabel}</dd>
            </div>
            {isCloudflare ? (
              <div className="flex items-center justify-between gap-3">
                <dt className="type-meta text-fg-muted">{t('nodes.dnsSync.proxiedLabel')}</dt>
                <dd className="m-0">
                  <StatusBadge
                    tone={preview.proxied ? 'info' : undefined}
                    variant={preview.proxied ? undefined : 'neutral'}
                    size="sm"
                    label={preview.proxied ? t('nodes.dnsSync.proxiedOn') : t('nodes.dnsSync.proxiedOff')}
                  />
                </dd>
              </div>
            ) : null}
          </dl>
        </div>

        <div className="flex flex-col gap-1.5">
          <span className="type-meta text-fg-muted">{t('nodes.dnsSync.recordsPreviewLabel')}</span>
          <ul className="m-0 flex list-none flex-col divide-y divide-line-divider rounded-md border border-line-hairline bg-canvas/45 p-0">
            {preview.records.map((rec) => (
              <li
                key={`${rec.type}-${rec.name}`}
                className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-[0.8125rem]"
              >
                <div className="flex min-w-0 items-center gap-2">
                  <StatusBadge variant="neutral" size="sm" label={rec.type} />
                  <span translate="no" className="type-mono-sm wrap-anywhere text-fg-secondary">
                    {rec.name}
                  </span>
                </div>
                <span translate="no" className="type-mono-sm wrap-anywhere font-medium text-fg">
                  {rec.content}
                </span>
              </li>
            ))}
          </ul>
        </div>

        {preview.ipv6Skipped ? (
          <InlineAlertBanner severity="info" message={t('nodes.dnsSync.ipv6SkippedNotice')} />
        ) : null}
      </div>
    </Dialog>
  );
}
