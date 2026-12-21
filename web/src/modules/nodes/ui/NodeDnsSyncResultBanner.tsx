import type { NodeDNSRecordChangeAction, NodeDNSSyncResponse } from '@/api/types';
import { Button, CloseIcon, InlineAlertBanner, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatDnsSyncTtlValue, isCloudflareDnsKind, summarizeDnsSyncChanges } from '../model/dnsSync';

export interface NodeDnsSyncResultBannerProps {
  result: NodeDNSSyncResponse | null;
  error: string | null;
  retrying?: boolean;
  onRetry?: () => void;
  onDismiss: () => void;
}

const ACTION_TONE: Record<NodeDNSRecordChangeAction, 'ok' | 'info' | 'muted'> = {
  created: 'ok',
  updated: 'info',
  unchanged: 'muted',
};

export function NodeDnsSyncResultBanner({
  result,
  error,
  retrying = false,
  onRetry,
  onDismiss,
}: NodeDnsSyncResultBannerProps) {
  const { t } = useI18n();

  if (error) {
    return (
      <div data-testid="node-dns-sync-result" className="relative flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <InlineAlertBanner
            severity="error"
            title={t('nodes.dnsSync.errorBannerTitle')}
            message={error}
            action={
              onRetry
                ? {
                    label: t('nodes.dnsSync.retryAction'),
                    onClick: onRetry,
                    loading: retrying,
                  }
                : undefined
            }
          />
        </div>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          aria-label={t('nodes.dnsSync.dismissResultAria')}
          onClick={onDismiss}
          className="mt-2 h-7 w-7 shrink-0 px-0"
        >
          <CloseIcon size={13} />
        </Button>
      </div>
    );
  }

  if (!result) return null;

  const counts = summarizeDnsSyncChanges(result.changes);
  const isCloudflare = isCloudflareDnsKind(result.provider_kind);

  return (
    <div
      data-testid="node-dns-sync-result"
      role="status"
      className="flex flex-col gap-2 rounded-md border border-line-hairline bg-canvas/55 px-3.5 py-2.5"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-2 text-[0.8125rem]">
          <span className="font-medium text-fg">{t('nodes.dnsSync.resultTitle')}</span>
          <span translate="no" className="type-mono-sm wrap-anywhere text-fg-secondary">
            {result.domain}
          </span>
          <span className="type-meta text-fg-muted">
            {t('nodes.dnsSync.summaryCounts', {
              created: counts.created,
              updated: counts.updated,
              unchanged: counts.unchanged,
            })}
          </span>
        </div>

        <Button
          type="button"
          variant="ghost"
          size="sm"
          aria-label={t('nodes.dnsSync.dismissResultAria')}
          onClick={onDismiss}
          className="h-7 w-7 shrink-0 px-0"
        >
          <CloseIcon size={13} />
        </Button>
      </div>

      {result.changes.length === 0 ? (
        <p className="type-meta m-0 text-fg-muted">{t('nodes.dnsSync.noChangesReturned')}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col divide-y divide-line-divider rounded-sm border border-line-hairline bg-input/40 p-0">
          {result.changes.map((ch) => {
            const ttlVal = formatDnsSyncTtlValue(ch.ttl);
            const ttlLabel = ttlVal === 'auto' ? t('nodes.dnsSync.ttlAuto') : ttlVal;
            const showDiff =
              ch.action === 'updated' && ch.previous_content && ch.previous_content !== ch.content;

            return (
              <li
                key={`${ch.type}-${ch.name}-${ch.record_id}`}
                data-testid={`node-dns-sync-change-${ch.type.toLowerCase()}`}
                className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5 px-3 py-2 text-[0.8125rem]"
              >
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                  <StatusBadge
                    tone={ACTION_TONE[ch.action]}
                    size="sm"
                    label={t(`nodes.dnsSync.actions.${ch.action}`)}
                  />
                  <span translate="no" className="type-mono-sm font-medium text-fg">
                    {ch.type}
                  </span>
                  <span translate="no" className="type-mono-sm wrap-anywhere text-fg-secondary">
                    {ch.name}
                  </span>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  <span translate="no" className="type-mono-sm wrap-anywhere text-fg">
                    {showDiff ? `${ch.previous_content} → ${ch.content}` : ch.content}
                  </span>
                  <span className="type-meta text-fg-muted">
                    {t('nodes.dnsSync.ttlInline', { ttl: ttlLabel })}
                  </span>
                  {isCloudflare ? (
                    <StatusBadge
                      tone={ch.proxied ? 'info' : 'muted'}
                      size="sm"
                      label={ch.proxied ? t('nodes.dnsSync.proxiedOn') : t('nodes.dnsSync.proxiedOff')}
                    />
                  ) : null}
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
