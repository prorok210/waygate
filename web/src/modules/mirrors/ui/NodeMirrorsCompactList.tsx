import { useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
  LiveDot,
  Plus,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { type MirrorRecordDTO, mirrorsQueries } from '../api/mirrors.queries';
import { getMirrorCertExpiryStatus } from '../model/mirrorValidation';

export interface NodeMirrorsCompactListProps {
  node: Schemas['NodeDTO'];
  onAddMirror: () => void;
  onEditMirror: (mirror: MirrorRecordDTO) => void;
  canMutate?: boolean;
}

function mirrorDotTone(status: string): 'ok' | 'warn' | 'crit' | 'info' | 'muted' {
  switch (status) {
    case 'active':
      return 'ok';
    case 'provisioning':
      return 'info';
    case 'degraded':
      return 'warn';
    case 'error':
      return 'crit';
    default:
      return 'muted';
  }
}

const MAX_COLLAPSED_MIRRORS_WHEN_OVERFLOW = 1;
const MIRROR_OVERFLOW_THRESHOLD = 2;

export function NodeMirrorsCompactList({
  node,
  onAddMirror,
  onEditMirror,
  canMutate = true,
}: NodeMirrorsCompactListProps) {
  const { t } = useI18n();
  const isReverse = node.connection_mode === 'reverse';
  const mirrorsQuery = useQuery({
    ...mirrorsQueries.list(node.id),
    enabled: isReverse,
  });

  const mirrors = isReverse ? (mirrorsQuery.data?.items ?? []) : [];
  const hasOverflow = mirrors.length > MIRROR_OVERFLOW_THRESHOLD;
  const visibleMirrors = hasOverflow ? mirrors.slice(0, MAX_COLLAPSED_MIRRORS_WHEN_OVERFLOW) : mirrors;
  const hiddenMirrors = hasOverflow ? mirrors.slice(visibleMirrors.length) : [];
  const hiddenHasIssue = hiddenMirrors.some(
    (m) => m.status === 'error' || m.status === 'degraded' || Boolean(m.acme_last_error || m.last_error),
  );

  return (
    <div
      data-testid="node-mirrors-card"
      className="flex min-h-10 w-full min-w-0 items-center justify-between gap-4 py-2 first:pt-0 last:pb-0"
    >
      <dt className="type-meta shrink-0 text-fg-muted">{t('mirrors.nodeCard.shortHeading')}</dt>

      <dd className="m-0 flex min-w-0 flex-wrap items-center justify-end gap-1.5">
        {!isReverse ? (
          <span className="type-meta text-right text-fg-muted">{t('mirrors.nodeCard.requiresReverse')}</span>
        ) : mirrorsQuery.isError ? (
          <span className="type-meta text-right text-crit">
            {mirrorsQuery.error instanceof Error ? mirrorsQuery.error.message : t('mirrors.loadError')}
          </span>
        ) : mirrors.length === 0 ? (
          canMutate ? (
            <button
              type="button"
              data-testid="node-make-mirror-button"
              aria-label={t('mirrors.addMirror')}
              title={t('mirrors.addMirror')}
              onClick={onAddMirror}
              className="inline-flex cursor-pointer items-center gap-1 rounded-md border border-dashed border-line-control px-2.5 py-1 text-[0.75rem] font-medium whitespace-nowrap text-fg-secondary transition-colors hover:border-accent-signal hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
            >
              <Plus size={12} aria-hidden="true" />
              <span>{t('mirrors.addMirror')}</span>
            </button>
          ) : (
            <span className="type-meta text-fg-muted">—</span>
          )
        ) : (
          <>
            {visibleMirrors.map((mirror) => {
              const expiry = getMirrorCertExpiryStatus(mirror.cert_not_after);
              const dotTone = mirrorDotTone(mirror.status);
              const hasWarning =
                Boolean(mirror.acme_last_error || mirror.last_error) ||
                expiry.level === 'expired' ||
                expiry.level === 'expiring';

              const chipClasses = cn(
                'inline-flex max-w-[13rem] min-w-0 items-center gap-1.5 rounded-md border px-2.5 py-1 text-[0.75rem] font-medium transition-colors',
                canMutate &&
                  'cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring',
                hasWarning
                  ? cn('border-warn/35 bg-warn-tint/20 text-fg', canMutate && 'hover:border-warn/60')
                  : cn(
                      'border-line-hairline bg-elevated/70 text-fg',
                      canMutate && 'hover:border-line-control-hover hover:text-accent-signal',
                    ),
              );
              const chipContent = (
                <>
                  <LiveDot tone={dotTone} live={dotTone === 'ok' || dotTone === 'info'} size="sm" />
                  <span translate="no" className="type-mono-sm truncate">
                    {mirror.domain || mirror.url}
                  </span>
                  {expiry.level === 'expired' ? (
                    <span className="shrink-0 rounded-sm bg-crit-tint px-1 text-[0.625rem] font-medium text-crit">
                      {t('mirrors.cert.expired')}
                    </span>
                  ) : expiry.level === 'expiring' ? (
                    <span className="shrink-0 rounded-sm bg-warn-tint px-1 text-[0.625rem] font-medium text-warn">
                      {t('mirrors.cert.daysShort', { days: expiry.daysLeft ?? 0 })}
                    </span>
                  ) : null}
                </>
              );

              return canMutate ? (
                <button
                  key={mirror.id}
                  type="button"
                  data-testid={`node-mirror-row-${mirror.id}`}
                  onClick={() => onEditMirror(mirror)}
                  title={mirror.acme_last_error || mirror.last_error || mirror.url}
                  className={chipClasses}
                >
                  {chipContent}
                </button>
              ) : (
                <div
                  key={mirror.id}
                  data-testid={`node-mirror-row-${mirror.id}`}
                  title={mirror.acme_last_error || mirror.last_error || mirror.url}
                  className={chipClasses}
                >
                  {chipContent}
                </div>
              );
            })}

            {hiddenMirrors.length > 0 ? (
              <DropdownMenuRoot>
                <DropdownMenuTrigger asChild>
                  <button
                    type="button"
                    data-testid="node-mirrors-expand"
                    className={cn(
                      'inline-flex shrink-0 cursor-pointer items-center gap-1.5 rounded-md border px-2 py-1 text-[0.75rem] font-medium whitespace-nowrap transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring',
                      hiddenHasIssue
                        ? 'border-warn/40 bg-warn-tint/20 text-warn hover:border-warn/60'
                        : 'border-line-hairline bg-capsule text-fg-secondary hover:border-line-control-hover hover:text-fg',
                    )}
                  >
                    {hiddenHasIssue ? <LiveDot tone="warn" live={false} size="sm" /> : null}
                    <span>{t('common.showMoreCount', { count: hiddenMirrors.length })}</span>
                  </button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="max-h-64 min-w-[240px] overflow-y-auto">
                  {hiddenMirrors.map((mirror) => {
                    const dotTone = mirrorDotTone(mirror.status);
                    return (
                      <DropdownMenuItem
                        key={mirror.id}
                        value={String(mirror.id)}
                        disabled={!canMutate}
                        icon={
                          <LiveDot tone={dotTone} live={dotTone === 'ok' || dotTone === 'info'} size="sm" />
                        }
                        onSelect={canMutate ? () => onEditMirror(mirror) : undefined}
                      >
                        <span translate="no" className="type-mono-sm">
                          {mirror.domain || mirror.url}
                        </span>
                      </DropdownMenuItem>
                    );
                  })}
                </DropdownMenuContent>
              </DropdownMenuRoot>
            ) : null}

            {canMutate ? (
              <button
                type="button"
                data-testid="node-make-mirror-button"
                aria-label={t('mirrors.addMirror')}
                title={t('mirrors.addMirror')}
                onClick={onAddMirror}
                className="inline-flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-md border border-dashed border-line-control bg-transparent text-fg-secondary transition-colors hover:border-accent-signal hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
              >
                <Plus size={12} aria-hidden="true" />
              </button>
            ) : null}
          </>
        )}
      </dd>
    </div>
  );
}
