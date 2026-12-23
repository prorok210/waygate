import { useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { nodesKeys } from '@/api/queryKeys';
import { cn } from '@/common/cn';
import { computeLineDiff, extractCompactDiffLines } from '@/common/lineDiff';
import { InlineAlertBanner, Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import { clusterApi } from '../api/cluster.api';

export interface PendingNodeDiffPreviewProps {
  nodeId: number;
  onNavigate?: () => void;
}

export function PendingNodeDiffPreview({ nodeId, onNavigate }: PendingNodeDiffPreviewProps) {
  const { t } = useI18n();
  const configQuery = useQuery({
    queryKey: nodesKeys.config(nodeId, false),
    queryFn: ({ signal }) => clusterApi.getNodeConfig(nodeId, { signal }),
    staleTime: 10_000,
    retry: false,
  });

  const compact = useMemo(() => {
    if (!configQuery.data) return { lines: [], truncated: false };
    const full = computeLineDiff(configQuery.data.rendered_config, configQuery.data.deployed_config);
    return extractCompactDiffLines(full, 2, 60);
  }, [configQuery.data]);

  if (configQuery.isLoading) {
    return (
      <div
        data-testid={`apply-diff-loading-${nodeId}`}
        aria-busy="true"
        className="mt-2 ml-7 flex flex-col gap-1.5"
      >
        <span className="type-meta text-fg-muted">{t('cluster.applyModal.diffLoading')}</span>
        <Skeleton variant="text" className="h-4 w-full" />
        <Skeleton variant="text" className="h-4 w-4/5" />
      </div>
    );
  }

  if (configQuery.isError) {
    return (
      <div data-testid={`apply-diff-error-${nodeId}`} className="mt-2 ml-7">
        <InlineAlertBanner
          severity="warning"
          message={
            configQuery.error instanceof Error ? configQuery.error.message : t('cluster.applyModal.diffError')
          }
        />
      </div>
    );
  }

  const snapshot = configQuery.data;
  if (!snapshot) return null;

  return (
    <div
      data-testid={`apply-diff-panel-${nodeId}`}
      className="mt-2 ml-0 flex flex-col gap-2 rounded-md border border-line-hairline bg-input p-2.5 sm:ml-7"
    >
      {snapshot.deployed_fetch_error ? (
        <InlineAlertBanner severity="warning" message={snapshot.deployed_fetch_error} />
      ) : null}

      {compact.lines.length === 0 ? (
        <p className="type-meta text-fg-secondary">{t('cluster.applyModal.diffNoChanges')}</p>
      ) : (
        <div className="max-h-56 overflow-auto font-mono text-[0.75rem] leading-5">
          {compact.lines.map((line, idx) => (
            <div
              key={`${nodeId}-d-${idx}`}
              data-diff-type={line.type}
              className={cn(
                'flex min-w-max items-baseline border-l-2 px-2',
                line.type === 'add'
                  ? 'border-ok bg-diff-add'
                  : line.type === 'del'
                    ? 'border-crit bg-diff-del'
                    : 'border-transparent',
              )}
            >
              <span
                className={cn(
                  'w-4 shrink-0 select-none',
                  line.type === 'add' ? 'text-ok' : line.type === 'del' ? 'text-crit' : 'text-transparent',
                )}
              >
                {line.type === 'add' ? '+' : line.type === 'del' ? '-' : ' '}
              </span>
              <pre translate="no" className="m-0 whitespace-pre text-fg">
                {line.text}
              </pre>
            </div>
          ))}
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-2">
        {compact.truncated ? (
          <span className="type-meta text-fg-muted">{t('cluster.applyModal.diffTruncated')}</span>
        ) : (
          <span className="type-mono-sm text-fg-muted">
            {(snapshot.deployed_hash || 'none').slice(0, 8)} →{' '}
            {(snapshot.rendered_hash || 'pending').slice(0, 8)}
          </span>
        )}
        <Link
          to="/nodes/$id/core/edit"
          params={{ id: String(nodeId) }}
          onClick={onNavigate}
          className="type-meta font-medium text-accent-signal hover:underline"
        >
          {t('cluster.applyModal.diffOpenEditor')}
        </Link>
      </div>
    </div>
  );
}
