import { useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
  LiveDot,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesQueries } from '@/modules/nodes';
import { getTlsCertDaysRemaining, getTlsCertStatusTone, hasNodeManagedAcmeTls } from '../model/tlsCertsModel';

export interface NodeTlsCertsCompactRowProps {
  node: Schemas['NodeDTO'];
  onOpenDrawer: () => void;
}

const MAX_VISIBLE_CERTS = 2;

function toDotTone(status: Schemas['NodeTLSCertStatus']): 'ok' | 'warn' | 'crit' | 'info' {
  const tone = getTlsCertStatusTone(status);
  return tone === 'err' ? 'crit' : tone;
}

export function NodeTlsCertsCompactRow({ node, onOpenDrawer }: NodeTlsCertsCompactRowProps) {
  const { t } = useI18n();
  const acmeConfigured = hasNodeManagedAcmeTls(node);
  const certsQuery = useQuery({
    ...nodesQueries.tlsCerts(node.id),
    enabled: node.id > 0 && acmeConfigured,
  });

  const certs = certsQuery.data?.items ?? [];
  if (!acmeConfigured && certs.length === 0 && !certsQuery.isError) {
    return null;
  }

  const visibleCerts = certs.slice(0, MAX_VISIBLE_CERTS);
  const hiddenCerts = certs.slice(MAX_VISIBLE_CERTS);
  const hiddenHasIssue = hiddenCerts.some((c) => c.status === 'error' || c.status === 'expiring');

  return (
    <div
      data-testid="node-tls-certs-compact-row"
      className="flex min-h-10 w-full min-w-0 items-center justify-between gap-4 py-2 first:pt-0 last:pb-0"
    >
      <dt className="type-meta shrink-0 text-fg-muted">{t('nodes.coreTab.tlsCertsShortTitle')}</dt>

      <dd className="m-0 flex min-w-0 flex-wrap items-center justify-end gap-1.5">
        {certsQuery.isError ? (
          <button
            type="button"
            onClick={onOpenDrawer}
            className="type-meta inline-flex min-h-9 cursor-pointer items-center text-right text-crit hover:underline md:min-h-0"
          >
            {t('nodes.coreTab.tlsCertsLoadFailed')}
          </button>
        ) : certs.length === 0 ? (
          <button
            type="button"
            data-testid="node-tls-certs-open-btn"
            onClick={onOpenDrawer}
            className="inline-flex min-h-9 cursor-pointer items-center gap-1.5 rounded-md border border-line-hairline bg-elevated/70 px-2.5 py-1 text-[0.75rem] font-medium text-fg-secondary transition-colors hover:border-line-control-hover hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring md:min-h-0"
          >
            <LiveDot tone="info" live={false} size="sm" />
            <span>{t('nodes.coreTab.tlsCertsPendingSyncChip')}</span>
          </button>
        ) : (
          <>
            {visibleCerts.map((cert) => {
              const dotTone = toDotTone(cert.status);
              const daysLeft = getTlsCertDaysRemaining(cert.not_after);
              const hasIssue = cert.status === 'error' || cert.status === 'expiring';

              return (
                <button
                  key={cert.id}
                  type="button"
                  data-testid={`node-tls-cert-chip-${cert.id}`}
                  onClick={onOpenDrawer}
                  title={cert.last_error || cert.domain}
                  className={cn(
                    'inline-flex min-h-9 max-w-[18rem] min-w-0 cursor-pointer items-center gap-1.5 rounded-md border px-2.5 py-1 text-[0.75rem] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring md:min-h-0',
                    cert.status === 'error'
                      ? 'border-crit/40 bg-crit-tint/25 text-fg hover:border-crit/70'
                      : hasIssue
                        ? 'border-warn/35 bg-warn-tint/20 text-fg hover:border-warn/60'
                        : 'border-line-hairline bg-elevated/70 text-fg hover:border-line-control-hover hover:text-accent-signal',
                  )}
                >
                  <LiveDot tone={dotTone} live={dotTone === 'ok'} size="sm" />
                  <span translate="no" className="type-mono-sm truncate">
                    {cert.domain}
                  </span>
                  {cert.status === 'error' ? (
                    <span className="shrink-0 rounded-sm bg-crit-tint px-1 text-[0.625rem] font-medium text-crit">
                      {t('nodes.coreTab.tlsCertStatusError')}
                    </span>
                  ) : cert.status === 'pending' ? (
                    <span className="shrink-0 rounded-sm bg-info-tint px-1 text-[0.625rem] font-medium text-info">
                      {t('nodes.coreTab.tlsCertStatusPending')}
                    </span>
                  ) : daysLeft !== null ? (
                    <span
                      className={cn(
                        'shrink-0 rounded-sm px-1 text-[0.625rem] font-medium tabular-nums',
                        cert.status === 'expiring' ? 'bg-warn-tint text-warn' : 'bg-capsule text-fg-muted',
                      )}
                    >
                      {t('nodes.coreTab.tlsCertsDaysShort', { days: daysLeft })}
                    </span>
                  ) : null}
                </button>
              );
            })}

            {hiddenCerts.length > 0 ? (
              <DropdownMenuRoot>
                <DropdownMenuTrigger asChild>
                  <button
                    type="button"
                    data-testid="node-tls-certs-expand"
                    className={cn(
                      'inline-flex min-h-9 shrink-0 cursor-pointer items-center gap-1.5 rounded-md border px-2 py-1 text-[0.75rem] font-medium whitespace-nowrap transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring md:min-h-0',
                      hiddenHasIssue
                        ? 'border-warn/40 bg-warn-tint/20 text-warn hover:border-warn/60'
                        : 'border-line-hairline bg-capsule text-fg-secondary hover:border-line-control-hover hover:text-fg',
                    )}
                  >
                    {hiddenHasIssue ? <LiveDot tone="warn" live={false} size="sm" /> : null}
                    <span>{t('common.showMoreCount', { count: hiddenCerts.length })}</span>
                  </button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="max-h-64 min-w-[240px] overflow-y-auto">
                  {hiddenCerts.map((cert) => {
                    const dotTone = toDotTone(cert.status);
                    return (
                      <DropdownMenuItem
                        key={cert.id}
                        value={String(cert.id)}
                        icon={<LiveDot tone={dotTone} live={dotTone === 'ok'} size="sm" />}
                        onSelect={onOpenDrawer}
                      >
                        <span translate="no" className="type-mono-sm">
                          {cert.domain}
                        </span>
                      </DropdownMenuItem>
                    );
                  })}
                </DropdownMenuContent>
              </DropdownMenuRoot>
            ) : null}
          </>
        )}
      </dd>
    </div>
  );
}
