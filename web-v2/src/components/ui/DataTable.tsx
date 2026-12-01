import { Fragment } from 'react';
import type { ReactNode } from 'react';
import { cn } from '../../lib/cn';
import { Chevron } from '../icons';
import { Button } from './Button';
import { InlineAlertBanner } from './InlineAlertBanner';
import { Skeleton } from './Skeleton';

export interface DataTableColumn<T> {
  key: string;
  header: string;
  sortable?: boolean;
  align?: 'left' | 'right';
  stickyFirst?: boolean;
  stickyLast?: boolean;
  renderCell: (row: T) => ReactNode;
  className?: string;
}

export interface DataTableSort {
  key: string;
  direction: 'asc' | 'desc';
}

export type DataTablePagination =
  | {
      mode: 'client';
      page: number;
      pageSize: number;
      totalItems: number;
      onPageChange: (nextPage: number) => void;
    }
  | {
      mode: 'window-cap';
      showingCount: number;
      cap: number;
      label?: string;
    }
  | {
      mode: 'limit-plus-one';
      page: number;
      hasPrev: boolean;
      hasNext: boolean;
      onPrev: () => void;
      onNext: () => void;
    };

export interface DataTableProps<T> {
  title?: string;
  columns: DataTableColumn<T>[];
  rows: T[];
  getRowKey: (row: T) => string | number;
  variant?: 'dense' | 'pill-list';
  loading?: boolean;
  toolbar?: ReactNode;
  emptyState?: ReactNode;
  filteredEmptyState?: ReactNode;
  isFiltered?: boolean;
  error?: string | null;
  onRetry?: () => void;
  sort?: DataTableSort;
  onSort?: (next: DataTableSort) => void;
  pagination?: DataTablePagination;
  expandable?: {
    expandedKeys: Set<string | number>;
    onToggle: (key: string | number, row: T) => void;
    renderExpanded: (row: T) => ReactNode;
  };
  onRowClick?: (row: T) => void;
  className?: string;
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
  className,
}: DataTableProps<T>) {
  const handleSortClick = (key: string) => {
    if (!onSort) return;
    if (sort?.key === key) {
      onSort({ key, direction: sort.direction === 'asc' ? 'desc' : 'asc' });
    } else {
      onSort({ key, direction: 'asc' });
    }
  };

  const renderFooter = () => {
    if (!pagination) return null;

    if (pagination.mode === 'window-cap') {
      return (
        <div className="flex min-h-11 items-center justify-between border-t border-white/6 px-4 py-2 text-[0.75rem] text-[#8B8FA3]">
          <span className="type-mono-sm">
            Showing {pagination.showingCount} {pagination.label ?? 'records'} (window capped at{' '}
            {pagination.cap})
          </span>
        </div>
      );
    }

    if (pagination.mode === 'limit-plus-one') {
      return (
        <div className="flex min-h-11 items-center justify-between border-t border-white/6 px-4 py-2">
          <span className="type-mono-sm text-[#8B8FA3]">Page {pagination.page + 1}</span>
          <div className="flex items-center gap-2">
            <Button variant="secondary" size="sm" disabled={!pagination.hasPrev} onClick={pagination.onPrev}>
              Previous
            </Button>
            <Button variant="secondary" size="sm" disabled={!pagination.hasNext} onClick={pagination.onNext}>
              Next
            </Button>
          </div>
        </div>
      );
    }

    const totalPages = Math.max(1, Math.ceil(pagination.totalItems / pagination.pageSize));
    const startIdx = pagination.totalItems === 0 ? 0 : pagination.page * pagination.pageSize + 1;
    const endIdx = Math.min(pagination.totalItems, (pagination.page + 1) * pagination.pageSize);

    return (
      <div className="flex min-h-11 items-center justify-between border-t border-white/6 px-4 py-2">
        <span className="type-mono-sm text-[#8B8FA3]">
          Showing {startIdx}–{endIdx} of {pagination.totalItems}
        </span>
        <div className="flex items-center gap-2">
          <Button
            variant="secondary"
            size="sm"
            disabled={pagination.page <= 0}
            onClick={() => pagination.onPageChange(pagination.page - 1)}
          >
            Previous
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={pagination.page + 1 >= totalPages}
            onClick={() => pagination.onPageChange(pagination.page + 1)}
          >
            Next
          </Button>
        </div>
      </div>
    );
  };

  return (
    <div
      className={cn(
        'waygate-card overflow-hidden rounded-[16px] border border-white/8 bg-[#111118]',
        className,
      )}
    >
      {title || toolbar ? (
        <div className="flex min-h-12 flex-wrap items-center justify-between gap-3 border-b border-white/6 px-4 py-3">
          {title ? <h2 className="type-heading text-[#F8FAFC]">{title}</h2> : <span />}
          {toolbar ? <div className="flex flex-wrap items-center gap-2">{toolbar}</div> : null}
        </div>
      ) : null}

      {error ? (
        <div className="p-4">
          <InlineAlertBanner
            severity="error"
            message={error}
            action={onRetry ? { label: 'Retry', onClick: onRetry } : undefined}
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
                <tr className="h-10 bg-[#171721]">
                  {expandable ? <th className="w-9 px-2" aria-label="Expand row" /> : null}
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
                          'type-header px-2 whitespace-nowrap text-[#A0A4B8] xl:px-3',
                          col.align === 'right' ? 'text-right' : 'text-left',
                          col.stickyFirst ? 'sticky left-0 z-10 bg-[#171721]' : undefined,
                          col.stickyLast ? 'sticky right-0 z-10 bg-[#171721]' : undefined,
                          col.className,
                        )}
                      >
                        {col.sortable && onSort ? (
                          <button
                            type="button"
                            onClick={() => handleSortClick(col.key)}
                            className="inline-flex items-center gap-1 hover:text-[#F8FAFC]"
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
                  const rowBg = variant === 'pill-list' ? 'bg-[#171721]' : 'bg-transparent';

                  return (
                    <Fragment key={key}>
                      <tr
                        onClick={onRowClick ? () => onRowClick(row) : undefined}
                        className={cn(
                          'transition-[background-color] duration-150 ease-out',
                          rowBg,
                          variant === 'dense' ? 'h-10 border-t border-white/6' : '',
                          onRowClick ? 'cursor-pointer hover:bg-[#1F1F2D]' : '',
                        )}
                      >
                        {expandable ? (
                          <td
                            className={cn(
                              'px-2 py-2.5',
                              variant === 'pill-list' ? 'rounded-l-[12px]' : undefined,
                            )}
                          >
                            <button
                              type="button"
                              aria-expanded={isExpanded}
                              aria-label={isExpanded ? 'Collapse details' : 'Expand details'}
                              onClick={(e) => {
                                e.stopPropagation();
                                expandable.onToggle(key, row);
                              }}
                              className="grid size-7 place-items-center rounded-[8px] text-[#A0A4B8] hover:bg-white/6 hover:text-[#F8FAFC]"
                            >
                              <Chevron size={14} direction={isExpanded ? 'down' : 'right'} />
                            </button>
                          </td>
                        ) : null}

                        {columns.map((col, idx) => {
                          const stickyBg = variant === 'dense' ? 'bg-[#111118]' : 'bg-[#171721]';
                          return (
                            <td
                              key={col.key}
                              className={cn(
                                'type-table px-2 py-2.5 text-[#F8FAFC] xl:px-3',
                                col.align === 'right' ? 'text-right' : 'text-left',
                                variant === 'pill-list' && idx === 0 && !expandable
                                  ? 'rounded-l-[12px]'
                                  : undefined,
                                variant === 'pill-list' && idx === columns.length - 1
                                  ? 'rounded-r-[12px]'
                                  : undefined,
                                col.stickyFirst ? `sticky left-0 z-10 ${stickyBg}` : undefined,
                                col.stickyLast ? `sticky right-0 z-10 ${stickyBg}` : undefined,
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
                            className="rounded-b-[12px] border border-white/6 bg-[#0D0D14] p-4"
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

          {/* Mobile stacked 12px cards */}
          <div className="flex flex-col gap-2 p-3 md:hidden">
            {rows.map((row) => {
              const key = getRowKey(row);
              const isExpanded = expandable?.expandedKeys.has(key) ?? false;
              return (
                <div
                  key={key}
                  className="flex flex-col gap-2.5 rounded-[12px] border border-white/8 bg-[#171721] p-3.5"
                >
                  {columns.map((col) => (
                    <div key={col.key} className="flex items-start justify-between gap-3">
                      <span className="type-header shrink-0 pt-0.5 text-[#8B8FA3]">{col.header}</span>
                      <div className="min-w-0 text-right">{col.renderCell(row)}</div>
                    </div>
                  ))}
                  {expandable ? (
                    <div className="border-t border-white/6 pt-2">
                      <Button
                        variant="ghost"
                        size="sm"
                        aria-expanded={isExpanded}
                        onClick={() => expandable.onToggle(key, row)}
                      >
                        {isExpanded ? 'Hide Details' : 'Show Details'}
                      </Button>
                      {isExpanded ? (
                        <div className="mt-2 rounded-[12px] bg-[#0D0D14] p-3">
                          {expandable.renderExpanded(row)}
                        </div>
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
