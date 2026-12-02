import { Fragment } from 'react';
import type { KeyboardEvent } from 'react';
import { cn } from '@/common/cn';
import { Button } from './Button';
import { DEFAULT_DATA_TABLE_LABELS } from './DataTable.types';
import type {
  DataTableColumn,
  DataTableLabels,
  DataTablePagination,
  DataTableProps,
  DataTableSort,
} from './DataTable.types';
import { InlineAlertBanner } from './InlineAlertBanner';
import { Skeleton } from './Skeleton';
import { Chevron } from './icons';

export type { DataTableColumn, DataTableLabels, DataTablePagination, DataTableProps, DataTableSort };

const INTERACTIVE_SELECTOR = 'button, a, input, select, textarea, [role="button"], [role="menuitem"]';

function isInteractiveDescendant(target: EventTarget | null, currentTarget: EventTarget): boolean {
  if (!(target instanceof Element) || target === currentTarget) return false;
  const closest = target.closest(INTERACTIVE_SELECTOR);
  return closest !== null && closest !== currentTarget;
}

export function DataTable<T>({
  title,
  columns,
  rows,
  getRowKey,
  variant = 'pill-list',
  loading = false,
  toolbar,
  emptyState,
  filteredEmptyState,
  isFiltered = false,
  error,
  onRetry,
  sort,
  onSort,
  pagination,
  expandable,
  onRowClick,
  selectedRowKey,
  renderMobileCard,
  labels,
  className,
}: DataTableProps<T>) {
  const resolvedLabels: Required<DataTableLabels> = {
    ...DEFAULT_DATA_TABLE_LABELS,
    ...labels,
  };
  const handleSortClick = (key: string) => {
    if (!onSort) return;
    if (sort?.key === key) {
      onSort({ key, direction: sort.direction === 'asc' ? 'desc' : 'asc' });
    } else {
      onSort({ key, direction: 'asc' });
    }
  };

  const handleRowKeyDown = (event: KeyboardEvent<HTMLElement>, row: T) => {
    if (!onRowClick) return;
    if (event.key !== 'Enter' && event.key !== ' ') return;
    if (isInteractiveDescendant(event.target, event.currentTarget)) return;
    event.preventDefault();
    onRowClick(row);
  };

  const renderFooter = () => {
    if (!pagination) return null;

    if (pagination.mode === 'window-cap') {
      return (
        <div className="flex min-h-11 items-center justify-between border-t border-line-divider px-4 py-2 text-[0.75rem] text-fg-muted">
          <span className="type-mono-sm">
            {resolvedLabels.showingWindowCap(
              pagination.showingCount,
              pagination.label ?? resolvedLabels.records,
              pagination.cap,
            )}
          </span>
        </div>
      );
    }

    if (pagination.mode === 'limit-plus-one') {
      return (
        <div className="flex min-h-11 items-center justify-between border-t border-line-divider px-4 py-2">
          <span className="type-mono-sm text-fg-muted">{resolvedLabels.page(pagination.page + 1)}</span>
          <div className="flex items-center gap-2">
            <Button variant="secondary" size="sm" disabled={!pagination.hasPrev} onClick={pagination.onPrev}>
              {resolvedLabels.previous}
            </Button>
            <Button variant="secondary" size="sm" disabled={!pagination.hasNext} onClick={pagination.onNext}>
              {resolvedLabels.next}
            </Button>
          </div>
        </div>
      );
    }

    const totalPages = Math.max(1, Math.ceil(pagination.totalItems / pagination.pageSize));
    const startIdx = pagination.totalItems === 0 ? 0 : pagination.page * pagination.pageSize + 1;
    const endIdx = Math.min(pagination.totalItems, (pagination.page + 1) * pagination.pageSize);

    return (
      <div className="flex min-h-11 items-center justify-between border-t border-line-divider px-4 py-2">
        <span className="type-mono-sm text-fg-muted">
          {resolvedLabels.showingRange(startIdx, endIdx, pagination.totalItems)}
        </span>
        <div className="flex items-center gap-2">
          <Button
            variant="secondary"
            size="sm"
            disabled={pagination.page <= 0}
            onClick={() => pagination.onPageChange(pagination.page - 1)}
          >
            {resolvedLabels.previous}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={pagination.page + 1 >= totalPages}
            onClick={() => pagination.onPageChange(pagination.page + 1)}
          >
            {resolvedLabels.next}
          </Button>
        </div>
      </div>
    );
  };

  return (
    <div
      className={cn(
        'waygate-card overflow-hidden rounded-lg border border-line-hairline bg-surface',
        className,
      )}
    >
      {title || toolbar ? (
        <div className="flex min-h-12 flex-wrap items-center justify-between gap-3 border-b border-line-divider px-4 py-3">
          {title ? <h2 className="type-heading text-fg">{title}</h2> : <span />}
          {toolbar ? <div className="flex flex-wrap items-center gap-2">{toolbar}</div> : null}
        </div>
      ) : null}

      {error ? (
        <div className="p-4">
          <InlineAlertBanner
            severity="error"
            message={error}
            action={onRetry ? { label: resolvedLabels.retry, onClick: onRetry } : undefined}
          />
        </div>
      ) : loading ? (
        <div className="flex flex-col gap-2 p-4">
          {Array.from({ length: 6 }, (_, idx) => (
            <Skeleton key={idx} variant="row" />
          ))}
        </div>
      ) : rows.length === 0 ? (
        <div className="p-4">{isFiltered && filteredEmptyState ? filteredEmptyState : emptyState}</div>
      ) : (
        <>
          {/* Desktop / Tablet horizontal-safe table */}
          <div className="hidden overflow-x-auto md:block">
            <table
              className={cn(
                'w-full text-left',
                variant === 'pill-list'
                  ? 'border-separate border-spacing-y-2 px-2 pb-2 xl:px-3'
                  : 'border-collapse',
              )}
            >
              <thead>
                <tr className="h-10 bg-elevated">
                  {expandable ? <th className="w-9 px-2" aria-label={resolvedLabels.expandRow} /> : null}
                  {columns.map((col) => {
                    const isSorted = sort?.key === col.key;
                    const ariaSort = col.sortable
                      ? isSorted
                        ? sort?.direction === 'asc'
                          ? 'ascending'
                          : 'descending'
                        : 'none'
                      : undefined;

                    return (
                      <th
                        key={col.key}
                        scope="col"
                        aria-sort={ariaSort}
                        className={cn(
                          'type-header px-2 whitespace-nowrap text-fg-secondary xl:px-3',
                          col.align === 'right' ? 'text-right' : 'text-left',
                          col.stickyFirst ? 'sticky left-0 z-10 bg-elevated' : undefined,
                          col.stickyLast ? 'sticky right-0 z-10 bg-elevated' : undefined,
                          col.className,
                        )}
                      >
                        {col.sortable && onSort ? (
                          <button
                            type="button"
                            onClick={() => handleSortClick(col.key)}
                            className="waygate-touch-target inline-flex items-center gap-1 hover:text-fg"
                          >
                            <span>{col.header}</span>
                            {isSorted ? (
                              <Chevron size={12} direction={sort?.direction === 'asc' ? 'up' : 'down'} />
                            ) : null}
                          </button>
                        ) : (
                          col.header
                        )}
                      </th>
                    );
                  })}
                </tr>
              </thead>

              <tbody>
                {rows.map((row) => {
                  const key = getRowKey(row);
                  const isExpanded = expandable?.expandedKeys.has(key) ?? false;
                  const isSelected =
                    selectedRowKey !== undefined && selectedRowKey !== null && selectedRowKey === key;
                  const isPillList = variant === 'pill-list';
                  const rowBg = isPillList
                    ? 'bg-transparent'
                    : isSelected
                      ? 'bg-accent-tint'
                      : 'bg-transparent';
                  const cellHoverClasses = onRowClick
                    ? 'transition-[background-color] duration-150 ease-out group-hover:bg-elevated-hover'
                    : undefined;

                  return (
                    <Fragment key={key}>
                      <tr
                        tabIndex={onRowClick ? 0 : undefined}
                        data-selected={isSelected ? 'true' : undefined}
                        aria-selected={selectedRowKey !== undefined ? isSelected : undefined}
                        onClick={
                          onRowClick
                            ? (event) => {
                                if (isInteractiveDescendant(event.target, event.currentTarget)) return;
                                onRowClick(row);
                              }
                            : undefined
                        }
                        onKeyDown={onRowClick ? (event) => handleRowKeyDown(event, row) : undefined}
                        className={cn(
                          'group transition-[background-color] duration-150 ease-out',
                          rowBg,
                          variant === 'dense' ? 'h-10 border-t border-line-divider' : '',
                          onRowClick
                            ? cn(
                                'cursor-pointer focus-visible:outline-2 focus-visible:outline-focus-ring focus-visible:outline-offset-[-2px]',
                                !isPillList ? 'hover:bg-elevated-hover' : undefined,
                              )
                            : '',
                        )}
                      >
                        {expandable ? (
                          <td
                            className={cn(
                              'px-2 py-2.5',
                              isPillList
                                ? cn('rounded-l-md', isSelected ? 'bg-accent-tint' : 'bg-elevated')
                                : undefined,
                              cellHoverClasses,
                            )}
                          >
                            <button
                              type="button"
                              aria-expanded={isExpanded}
                              aria-label={
                                isExpanded ? resolvedLabels.collapseDetails : resolvedLabels.expandDetails
                              }
                              onClick={(e) => {
                                e.stopPropagation();
                                expandable.onToggle(key, row);
                              }}
                              className="waygate-touch-target grid size-7 place-items-center rounded-sm text-fg-secondary hover:bg-white/6 hover:text-fg"
                            >
                              <Chevron size={14} direction={isExpanded ? 'down' : 'right'} />
                            </button>
                          </td>
                        ) : null}

                        {columns.map((col, idx) => {
                          const stickyBg = variant === 'dense' ? 'bg-surface' : 'bg-elevated';
                          const isSticky = Boolean(col.stickyFirst || col.stickyLast);
                          const cellBg = isPillList
                            ? isSelected
                              ? 'bg-accent-tint'
                              : 'bg-elevated'
                            : isSticky
                              ? isSelected
                                ? 'bg-accent-tint'
                                : stickyBg
                              : undefined;
                          return (
                            <td
                              key={col.key}
                              className={cn(
                                'type-table px-2 py-2.5 text-fg xl:px-3',
                                col.align === 'right' ? 'text-right' : 'text-left',
                                isPillList && idx === 0 && !expandable ? 'rounded-l-md' : undefined,
                                isPillList && idx === columns.length - 1 ? 'rounded-r-md' : undefined,
                                col.stickyFirst ? 'sticky left-0 z-10' : undefined,
                                col.stickyLast ? 'sticky right-0 z-10' : undefined,
                                cellBg,
                                isSticky && !onRowClick
                                  ? 'transition-[background-color] duration-150 ease-out'
                                  : undefined,
                                cellHoverClasses,
                                col.className,
                              )}
                            >
                              {col.renderCell(row)}
                            </td>
                          );
                        })}
                      </tr>
                      {expandable && isExpanded ? (
                        <tr>
                          <td
                            colSpan={columns.length + 1}
                            className="rounded-b-md border border-line-divider bg-input p-4"
                          >
                            {expandable.renderExpanded(row)}
                          </td>
                        </tr>
                      ) : null}
                    </Fragment>
                  );
                })}
              </tbody>
            </table>
          </div>

          {/* Mobile cards: custom summary-card slot when provided, else responsive key-value stack */}
          <div className="flex flex-col gap-2 p-3 md:hidden" data-testid="datatable-mobile-cards">
            {rows.map((row) => {
              const key = getRowKey(row);
              const isExpanded = expandable?.expandedKeys.has(key) ?? false;
              const isSelected =
                selectedRowKey !== undefined && selectedRowKey !== null && selectedRowKey === key;

              return (
                <div
                  key={key}
                  tabIndex={onRowClick ? 0 : undefined}
                  data-selected={isSelected ? 'true' : undefined}
                  onClick={
                    onRowClick
                      ? (event) => {
                          if (isInteractiveDescendant(event.target, event.currentTarget)) return;
                          onRowClick(row);
                        }
                      : undefined
                  }
                  onKeyDown={onRowClick ? (event) => handleRowKeyDown(event, row) : undefined}
                  className={cn(
                    'flex flex-col gap-2.5 rounded-md border p-3.5 transition-[background-color,border-color] duration-150 ease-out',
                    isSelected
                      ? 'border-accent-signal/40 bg-accent-tint'
                      : 'border-line-hairline bg-elevated',
                    onRowClick ? 'cursor-pointer hover:bg-elevated-hover' : '',
                  )}
                >
                  {renderMobileCard
                    ? renderMobileCard(row, { isSelected, isExpanded })
                    : columns.map((col) => (
                        <div key={col.key} className="flex items-start justify-between gap-3">
                          <span className="type-header shrink-0 pt-0.5 text-fg-muted">{col.header}</span>
                          <div className="min-w-0 text-right">{col.renderCell(row)}</div>
                        </div>
                      ))}
                  {expandable ? (
                    <div
                      className="border-t border-line-divider pt-2"
                      onClick={(event) => event.stopPropagation()}
                    >
                      <Button
                        variant="ghost"
                        size="sm"
                        aria-expanded={isExpanded}
                        onClick={() => expandable.onToggle(key, row)}
                      >
                        {isExpanded ? resolvedLabels.hideDetails : resolvedLabels.showDetails}
                      </Button>
                      {isExpanded ? (
                        <div className="mt-2 rounded-md bg-input p-3">{expandable.renderExpanded(row)}</div>
                      ) : null}
                    </div>
                  ) : null}
                </div>
              );
            })}
          </div>
        </>
      )}

      {renderFooter()}
    </div>
  );
}
