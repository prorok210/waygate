import { Fragment, useCallback, useMemo, useState } from 'react';
import type { KeyboardEvent } from 'react';
import { cn } from '@/common/cn';
import { useMediaQuery } from '@/common/hooks/useMediaQuery';
import { Button } from './Button';
import { DataTableFooter } from './DataTableFooter';
import {
  DEFAULT_DATA_TABLE_LABELS,
  compareSortValues,
  getAriaSortValue,
  getColumnSortValue,
  getDataCellClassParts,
  getHeaderClassParts,
  getMobileCardClassParts,
  getRowClassParts,
  isInteractiveDescendant,
  updateTableScrollEdges,
} from './DataTable.types';
import type {
  DataTableColumn,
  DataTableLabels,
  DataTablePagination,
  DataTableProps,
  DataTableSort,
} from './DataTable.types';
import { InlineAlertBanner } from './InlineAlertBanner';
import { Select } from './Select';
import { Skeleton } from './Skeleton';
import { ArrowUpDown, Chevron } from './icons';

export type { DataTableColumn, DataTableLabels, DataTablePagination, DataTableProps, DataTableSort };

export function DataTable<T>({
  title,
  columns,
  rows,
  getRowKey,
  getRowTestId,
  variant = 'dense',
  tableLayout = 'auto',
  tableClassName,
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
  mobileSkeletonHeight,
  mobileSkeletonCount = 4,
  labels,
  className,
}: DataTableProps<T>) {
  const resolvedLabels = useMemo<Required<DataTableLabels>>(
    () => ({ ...DEFAULT_DATA_TABLE_LABELS, ...labels }),
    [labels],
  );
  const isMobile = useMediaQuery('(max-width: 767px)');
  const sortableColumns = useMemo(() => columns.filter((col) => Boolean(col.sortable)), [columns]);
  const [internalSort, setInternalSort] = useState<DataTableSort | null>(null);
  const isControlledSort = Boolean(onSort);
  const activeSort = isControlledSort ? (sort ?? null) : internalSort;

  const handleToggleSort = useCallback(
    (colKey: string) => {
      const next: DataTableSort =
        activeSort?.key === colKey
          ? { key: colKey, direction: activeSort.direction === 'asc' ? 'desc' : 'asc' }
          : { key: colKey, direction: 'asc' };
      if (onSort) {
        onSort(next);
        return;
      }
      setInternalSort(next);
    },
    [activeSort, onSort],
  );

  const sortedRows = useMemo(() => {
    if (isControlledSort || !activeSort) return rows;
    const sortColumn = columns.find((col) => col.key === activeSort.key && col.sortable);
    if (!sortColumn) return rows;
    const factor = activeSort.direction === 'desc' ? -1 : 1;
    return rows.toSorted(
      (a, b) =>
        compareSortValues(getColumnSortValue(a, sortColumn), getColumnSortValue(b, sortColumn)) * factor,
    );
  }, [activeSort, columns, isControlledSort, rows]);

  const hasExpandable = Boolean(expandable);
  const totalColumnCount = columns.length + (hasExpandable ? 1 : 0);
  const isPillList = variant === 'pill-list';
  const hasRowClick = Boolean(onRowClick);
  const expandHoverClasses = hasRowClick
    ? 'transition-[background-color] duration-150 ease-out group-hover:bg-elevated-hover group-focus-visible:bg-elevated-hover'
    : undefined;

  const scrollContainerRef = useCallback((el: HTMLDivElement | null) => {
    if (!el) return;
    updateTableScrollEdges(el);
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(() => updateTableScrollEdges(el));
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  const handleRowKeyDown = (event: KeyboardEvent<HTMLElement>, row: T) => {
    if (!onRowClick || (event.key !== 'Enter' && event.key !== ' ')) return;
    if (isInteractiveDescendant(event.target, event.currentTarget)) return;
    event.preventDefault();
    onRowClick(row);
  };

  return (
    <div
      className={cn(
        'waygate-card overflow-hidden rounded-lg border border-line-hairline bg-surface',
        className,
      )}
    >
      {title || toolbar ? (
        <div className="flex min-h-12 flex-wrap items-center justify-between gap-3 border-b border-line-divider px-5 py-3">
          {title ? <h2 className="type-heading text-fg">{title}</h2> : null}
          {toolbar ? (
            <div
              className={cn(
                'flex flex-wrap items-center gap-2',
                title ? 'w-full sm:w-auto sm:justify-end' : 'w-full',
              )}
            >
              {toolbar}
            </div>
          ) : null}
        </div>
      ) : null}

      {error ? (
        <div className="px-5 py-4">
          <InlineAlertBanner
            severity="error"
            message={error}
            action={onRetry ? { label: resolvedLabels.retry, onClick: onRetry } : undefined}
          />
        </div>
      ) : loading ? (
        isMobile ? (
          <div
            key="datatable-mobile-skeleton"
            className="flex flex-col gap-2 p-3"
            data-testid="datatable-mobile-skeleton"
          >
            {Array.from({ length: mobileSkeletonCount }, (_, idx) => (
              <div
                key={`mobile-skeleton-${idx}`}
                style={mobileSkeletonHeight ? { minHeight: mobileSkeletonHeight } : undefined}
                className="flex flex-col justify-between gap-2.5 rounded-lg border border-line-hairline bg-elevated p-3.5"
              >
                <div className="flex items-center justify-between gap-2">
                  <Skeleton variant="text" className="h-4 w-32" />
                  <Skeleton variant="text" className="h-5 w-16 rounded-full" />
                </div>
                <Skeleton variant="text" className="h-3.5 w-44" />
                <div className="flex items-center justify-between gap-2 pt-1">
                  <Skeleton variant="text" className="h-3.5 w-24" />
                  <Skeleton variant="text" className="h-3.5 w-20" />
                </div>
              </div>
            ))}
          </div>
        ) : (
          <div key="datatable-desktop-skeleton" className="flex flex-col gap-2 px-5 py-4">
            {Array.from({ length: 6 }, (_, idx) => (
              <Skeleton key={`desktop-skeleton-${idx}`} variant="row" />
            ))}
          </div>
        )
      ) : sortedRows.length === 0 ? (
        <div className="px-5 py-4 [&>div]:border-0 [&>div]:bg-transparent [&>div]:shadow-none">
          {isFiltered && filteredEmptyState ? filteredEmptyState : emptyState}
        </div>
      ) : isMobile ? (
        <div
          key="datatable-mobile-cards"
          className="flex flex-col gap-2 p-3"
          data-testid="datatable-mobile-cards"
        >
          {sortableColumns.length > 0 ? (
            <div className="flex items-center gap-2 pb-1">
              <div className="min-w-0 flex-1">
                <Select
                  aria-label={resolvedLabels.sortBy}
                  value={activeSort?.key ?? ''}
                  onValueChange={(nextKey) => {
                    if (!nextKey) {
                      if (!onSort) setInternalSort(null);
                      return;
                    }
                    const next: DataTableSort = {
                      key: nextKey,
                      direction: activeSort?.key === nextKey ? activeSort.direction : 'asc',
                    };
                    if (onSort) onSort(next);
                    else setInternalSort(next);
                  }}
                  options={[
                    ...(!onSort || !activeSort
                      ? [{ value: '', label: resolvedLabels.sortOrderPlaceholder }]
                      : []),
                    ...sortableColumns.map((col) => ({
                      value: col.key,
                      label: col.sortLabel ?? (typeof col.header === 'string' ? col.header : col.key),
                    })),
                  ]}
                />
              </div>
              {activeSort ? (
                <Button
                  type="button"
                  variant="icon-only"
                  size="md"
                  aria-label={
                    activeSort.direction === 'asc'
                      ? resolvedLabels.sortDescending
                      : resolvedLabels.sortAscending
                  }
                  onClick={() => handleToggleSort(activeSort.key)}
                >
                  <Chevron size={14} direction={activeSort.direction === 'asc' ? 'up' : 'down'} />
                </Button>
              ) : null}
            </div>
          ) : null}
          {sortedRows.map((row) => {
            const key = getRowKey(row);
            const isExpanded = expandable?.expandedKeys.has(key) ?? false;
            const isSelected =
              selectedRowKey !== undefined && selectedRowKey !== null && selectedRowKey === key;

            return (
              <div
                key={key}
                data-testid={getRowTestId ? getRowTestId(row) : undefined}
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
                className={cn(...getMobileCardClassParts(isSelected, hasRowClick))}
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
      ) : (
        <div
          key="datatable-desktop-rows"
          ref={scrollContainerRef}
          onScroll={(event) => updateTableScrollEdges(event.currentTarget)}
          className="waygate-table-scroll overflow-x-auto"
        >
          <table
            className={cn(
              'w-full text-left',
              tableLayout === 'fixed' && 'table-fixed',
              isPillList ? 'border-separate border-spacing-y-2 px-5 pb-2' : 'border-collapse',
              tableClassName,
            )}
          >
            <thead>
              <tr className="h-10 border-b border-line-hairline bg-capsule">
                {hasExpandable ? (
                  <th className={cn('w-11 pr-2', isPillList ? 'pl-2' : 'first:pl-5')}>
                    <span className="sr-only">{resolvedLabels.expandRow}</span>
                  </th>
                ) : null}
                {columns.map((col) => {
                  const canSort = Boolean(col.sortable);
                  const sortDir: false | 'asc' | 'desc' =
                    canSort && activeSort?.key === col.key ? activeSort.direction : false;

                  return (
                    <th
                      key={col.key}
                      scope="col"
                      aria-sort={getAriaSortValue(canSort, sortDir)}
                      className={cn(...getHeaderClassParts(col, isPillList))}
                    >
                      {canSort ? (
                        <button
                          type="button"
                          onClick={() => handleToggleSort(col.key)}
                          className="waygate-touch-target group/sort inline-flex items-center gap-1 uppercase hover:text-fg"
                        >
                          <span>{col.header}</span>
                          {sortDir ? (
                            <Chevron size={12} direction={sortDir === 'asc' ? 'up' : 'down'} />
                          ) : (
                            <ArrowUpDown
                              size={12}
                              className="text-fg-muted/70 transition-colors group-hover/sort:text-fg-secondary"
                            />
                          )}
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
              {sortedRows.map((row) => {
                const key = getRowKey(row);
                const isExpanded = expandable?.expandedKeys.has(key) ?? false;
                const isSelected =
                  selectedRowKey !== undefined && selectedRowKey !== null && selectedRowKey === key;

                return (
                  <Fragment key={key}>
                    <tr
                      data-testid={getRowTestId ? getRowTestId(row) : undefined}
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
                      className={cn(...getRowClassParts(isPillList, isSelected, hasRowClick))}
                    >
                      {expandable ? (
                        <td
                          className={cn(
                            'py-2.5 pr-2 transition-[background-color] duration-150 ease-out',
                            isPillList
                              ? cn('rounded-l-md pl-2', isSelected ? 'bg-accent-tint' : 'bg-elevated')
                              : cn('first:pl-5', isSelected ? 'bg-accent-tint' : 'bg-surface'),
                            expandHoverClasses,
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
                            className="waygate-touch-target grid size-9 place-items-center rounded-sm text-fg-secondary hover:bg-elevated hover:text-fg md:size-7"
                          >
                            <Chevron size={14} direction={isExpanded ? 'down' : 'right'} />
                          </button>
                        </td>
                      ) : null}
                      {columns.map((col, colIdx) => (
                        <td
                          key={col.key}
                          className={cn(
                            ...getDataCellClassParts({
                              col,
                              cellIdx: colIdx + (hasExpandable ? 1 : 0),
                              cellCount: totalColumnCount,
                              isPillList,
                              isSelected,
                              hasRowClick,
                            }),
                          )}
                        >
                          {col.renderCell(row)}
                        </td>
                      ))}
                    </tr>
                    {expandable && isExpanded ? (
                      <tr>
                        <td
                          colSpan={totalColumnCount}
                          className="border-t border-line-divider bg-input px-5 py-4"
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
      )}

      {pagination ? <DataTableFooter pagination={pagination} labels={resolvedLabels} /> : null}
    </div>
  );
}
