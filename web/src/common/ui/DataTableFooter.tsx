import { Button } from './Button';
import { resolvePaginationFooter, type DataTableLabels, type DataTablePagination } from './DataTable.types';

export function DataTableFooter({
  pagination,
  labels,
}: {
  pagination: DataTablePagination;
  labels: Required<DataTableLabels>;
}) {
  if (pagination.mode === 'window-cap') {
    return (
      <div className="flex min-h-11 items-center justify-between border-t border-line-divider px-5 py-2 text-[0.75rem] text-fg-muted">
        <span className="type-meta tabular-nums">
          {labels.showingWindowCap(
            pagination.showingCount,
            pagination.label ?? labels.records,
            pagination.cap,
          )}
        </span>
      </div>
    );
  }
  const footer = resolvePaginationFooter(pagination, labels);

  return (
    <div className="flex min-h-11 flex-wrap items-center justify-between gap-2 border-t border-line-divider px-5 py-2">
      <span className="type-meta tabular-nums text-fg-muted">{footer.summary}</span>
      <div className="flex items-center gap-2">
        <Button variant="secondary" size="sm" disabled={footer.disablePrev} onClick={footer.onPrev}>
          {labels.previous}
        </Button>
        <Button variant="secondary" size="sm" disabled={footer.disableNext} onClick={footer.onNext}>
          {labels.next}
        </Button>
      </div>
    </div>
  );
}
