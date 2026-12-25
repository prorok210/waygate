import type { Schemas } from '@/api/types';
import { Button, InlineAlertBanner, Pill, PillLabel, Skeleton } from '@/common/ui';
import { formatDateTimeUTC } from '../model/formatters';

export interface IpHistoryListLabels {
  empty: string;
  retry: string;
  online: string;
  loadMore: string;
  formatNode?: (node: string) => string;
  formatSeenCount: (count: number) => string;
  formatTimestamps: (last: string, first: string) => string;
}

export interface IpHistoryListProps {
  items: readonly Schemas['SubscriptionIPHistoryEntryDTO'][];
  isLoading: boolean;
  errorMessage: string | null;
  retry: () => void;
  hasMore: boolean;
  loadingMore: boolean;
  onLoadMore: () => void;
  showSubscriptionName?: boolean;
  itemTestId: string;
  skeletonHeight?: string;
  labels: IpHistoryListLabels;
}

export function IpHistoryList({
  items,
  isLoading,
  errorMessage,
  retry,
  hasMore,
  loadingMore,
  onLoadMore,
  showSubscriptionName = false,
  itemTestId,
  skeletonHeight = '72px',
  labels,
}: IpHistoryListProps) {
  if (isLoading) {
    return <Skeleton variant="card" height={skeletonHeight} />;
  }
  if (errorMessage) {
    return (
      <InlineAlertBanner
        severity="error"
        message={errorMessage}
        action={{ label: labels.retry, onClick: retry }}
      />
    );
  }
  if (items.length === 0) {
    return <p className="type-meta text-fg-muted">{labels.empty}</p>;
  }

  return (
    <div className="flex flex-col gap-2">
      <ul className="flex flex-col gap-2">
        {items.map((entry) => (
          <li
            key={entry.id}
            data-testid={itemTestId}
            className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line-divider bg-input px-3 py-2.5"
          >
            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
              <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                <span translate="no" className="type-mono-sm break-all text-fg">
                  {entry.ip}
                </span>
                {entry.online ? (
                  <Pill
                    size="sm"
                    icon={<span className="size-1.5 rounded-full bg-series-teal" />}
                    className="bg-teal-tint px-2 text-series-teal"
                  >
                    <PillLabel>{labels.online}</PillLabel>
                  </Pill>
                ) : null}
                {showSubscriptionName ? (
                  <span translate="no" className="type-meta max-w-full truncate text-fg-secondary">
                    {entry.subscription_name}
                  </span>
                ) : null}
                {entry.last_node_name ? (
                  <span
                    translate="no"
                    className={
                      showSubscriptionName
                        ? 'type-meta max-w-full truncate text-fg-muted'
                        : 'type-meta max-w-full truncate text-fg-secondary'
                    }
                  >
                    {labels.formatNode
                      ? labels.formatNode(entry.last_node_name)
                      : `· ${entry.last_node_name}`}
                  </span>
                ) : null}
              </div>
              <span className="type-meta text-fg-muted">
                {labels.formatTimestamps(
                  formatDateTimeUTC(entry.last_seen_at),
                  formatDateTimeUTC(entry.first_seen_at),
                )}
              </span>
            </div>
            <span className="type-mono-sm shrink-0 text-fg-secondary">
              {labels.formatSeenCount(entry.seen_count)}
            </span>
          </li>
        ))}
      </ul>

      {hasMore ? (
        <div className="flex justify-center pt-1">
          <Button variant="secondary" size="sm" loading={loadingMore} onClick={onLoadMore}>
            {labels.loadMore}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
