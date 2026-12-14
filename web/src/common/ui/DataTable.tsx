import { flexRender, getCoreRowModel, getSortedRowModel, useReactTable } from '@tanstack/react-table';
import type { CellContext, ColumnDef, HeaderContext, SortingState, Updater } from '@tanstack/react-table';
import { Fragment, useCallback, useMemo, useState } from 'react';
import type { KeyboardEvent } from 'react';
import { cn } from '@/common/cn';
import { Button } from './Button';
import {
  DEFAULT_DATA_TABLE_LABELS,
  getAriaSortValue,
  getColumnSortValue,
  getDataCellClassParts,
  getHeaderClassParts,
  getMobileCardClassParts,
  getRowClassParts,
  isInteractiveDescendant,
  resolvePaginationFooter,
} from './DataTable.types';
import type {
  DataTableColumn,
  DataTableColumnMeta,
  DataTableLabels,
  DataTablePagination,
  DataTableProps,
  DataTableSort,
  DataTableTableMeta,
} from './DataTable.types';
import { InlineAlertBanner } from './InlineAlertBanner';
import { Skeleton } from './Skeleton';
import { Chevron } from './icons';

export type { DataTableColumn, DataTableLabels, DataTablePagination, DataTableProps, DataTableSort };

function DataTableHeaderCell<T>({ column }: HeaderContext<T, unknown>) {
  const meta = column.columnDef.meta as DataTableColumnMeta<T> | undefined;
  return <>{meta?.column?.header ?? null}</>;
}

function DataTableBodyCell<T>({ cell }: CellContext<T, unknown>) {
  const meta = cell.column.columnDef.meta as DataTableColumnMeta<T> | undefined;
  return <>{meta?.column ? meta.column.renderCell(cell.row.original) : null}</>;
}

function DataTableExpandCell<T>({ row, table }: CellContext<T, unknown>) {
  const meta = table.options.meta as DataTableTableMeta<T> | undefined;
  if (!meta?.expandable) return null;
  const rowKey = meta.getRowKey(row.original);
  const isExpanded = meta.expandable.expandedKeys.has(rowKey);
  return (
    <button
      type="button"
      aria-expanded={isExpanded}
      aria-label={isExpanded ? meta.labels.collapseDetails : meta.labels.expandDetails}
      onClick={(e) => {
        e.stopPropagation();
        meta.expandable?.onToggle(rowKey, row.original);
      }}
      className="waygate-touch-target grid size-7 place-items-center rounded-sm text-fg-secondary hover:bg-white/6 hover:text-fg"
    >
      <Chevron size={14} direction={isExpanded ? 'down' : 'right'} />
    </button>
  );
}

function DataTableFooter({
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
    <div className="flex min-h-11 items-center justify-between border-t border-line-divider px-5 py-2">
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

export function DataTable<T>({
  title,
  columns,
  rows,
  getRowKey,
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
  labels,
  className,
}: DataTableProps<T>) {
  const resolvedLabels = useMemo<Required<DataTableLabels>>(
    () => ({ ...DEFAULT_DATA_TABLE_LABELS, ...labels }),
    [labels],
  );
  const [internalSorting, setInternalSorting] = useState<SortingState>([]);
  const isControlledSort = Boolean(onSort);

  const sorting = useMemo<SortingState>(
    () =>
      isControlledSort ? (sort ? [{ id: sort.key, desc: sort.direction === 'desc' }] : []) : internalSorting,
    [internalSorting, isControlledSort, sort],
  );

  const handleSortingChange = useCallback(
    (updater: Updater<SortingState>) => {
      const next = typeof updater === 'function' ? updater(sorting) : updater;
      if (onSort) {
        const primary = next[0];
        if (primary) onSort({ key: primary.id, direction: primary.desc ? 'desc' : 'asc' });
        return;
      }
      setInternalSorting(next);
    },
    [onSort, sorting],
  );

  const hasExpandable = Boolean(expandable);
  const columnDefs = useMemo<ColumnDef<T, unknown>[]>(() => {
    const defs: ColumnDef<T, unknown>[] = [];
    if (hasExpandable) {
      defs.push({
        id: '__expand__',
        enableSorting: false,
        header: '',
        cell: DataTableExpandCell,
        meta: { isExpand: true } satisfies DataTableColumnMeta<T>,
      });
    }
    for (const col of columns) {
      defs.push({
        id: col.key,
        accessorFn: (row) => getColumnSortValue(row, col),
        header: DataTableHeaderCell,
        enableSorting: Boolean(col.sortable),
        sortDescFirst: false,
        cell: DataTableBodyCell,
        meta: { column: col } satisfies DataTableColumnMeta<T>,
      });
    }
    return defs;
  }, [columns, hasExpandable]);

  const tableMeta = useMemo<DataTableTableMeta<T>>(
    () => ({ getRowKey, expandable, labels: resolvedLabels }),
    [expandable, getRowKey, resolvedLabels],
  );

  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Table v8 returns a non-memoizable table instance
  const table = useReactTable({
    data: rows,
    columns: columnDefs,
    meta: tableMeta,
    state: { sorting },
    onSortingChange: handleSortingChange,
    manualSorting: isControlledSort,
    enableSortingRemoval: false,
    getRowId: (row) => String(getRowKey(row)),
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
  });

  const tableRows = table.getRowModel().rows;
  const isPillList = variant === 'pill-list';
  const hasRowClick = Boolean(onRowClick);
  const expandHoverClasses = hasRowClick
    ? 'transition-[background-color] duration-150 ease-out group-hover:bg-elevated-hover'
    : undefined;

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
            <div className={cn('flex flex-wrap items-center gap-2', !title && 'w-full')}>{toolbar}</div>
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
        <div className="flex flex-col gap-2 px-5 py-4">
          {Array.from({ length: 6 }, (_, idx) => (
            <Skeleton key={idx} variant="row" />
          ))}
        </div>
      ) : tableRows.length === 0 ? (
        <div className="px-5 py-4">{isFiltered && filteredEmptyState ? filteredEmptyState : emptyState}</div>
      ) : (
        <>
          <div className="hidden overflow-x-auto md:block">
            <table
              className={cn(
                'w-full text-left',
                tableLayout === 'fixed' && 'table-fixed',
                isPillList ? 'border-separate border-spacing-y-2 px-5 pb-2' : 'border-collapse',
                tableClassName,
              )}
            >
              <thead>
                {table.getHeaderGroups().map((headerGroup) => (
                  <tr key={headerGroup.id} className="h-10 border-b border-line-hairline bg-capsule">
                    {headerGroup.headers.map((header) => {
                      const meta = header.column.columnDef.meta as DataTableColumnMeta<T> | undefined;
                      if (meta?.isExpand) {
                        return (
                          <th key={header.id} className={cn('w-11 pr-2', isPillList ? 'pl-2' : 'first:pl-5')}>
                            <span className="sr-only">{resolvedLabels.expandRow}</span>
                          </th>
                        );
                      }
                      const col = meta?.column;
                      if (!col) return null;
                      const canSort = header.column.getCanSort();
                      const sortDir = header.column.getIsSorted();
                      const headerContent = flexRender(header.column.columnDef.header, header.getContext());

                      return (
                        <th
                          key={header.id}
                          scope="col"
                          aria-sort={getAriaSortValue(canSort, sortDir)}
                          className={cn(...getHeaderClassParts(col, isPillList))}
                        >
                          {canSort ? (
                            <button
                              type="button"
                              onClick={header.column.getToggleSortingHandler()}
                              className="waygate-touch-target inline-flex items-center gap-1 hover:text-fg"
                            >
                              <span>{headerContent}</span>
                              {sortDir ? (
                                <Chevron size={12} direction={sortDir === 'asc' ? 'up' : 'down'} />
                              ) : null}
                            </button>
                          ) : (
                            headerContent
                          )}
                        </th>
                      );
                    })}
                  </tr>
                ))}
              </thead>

              <tbody>
                {tableRows.map((tableRow) => {
                  const row = tableRow.original;
                  const key = getRowKey(row);
                  const isExpanded = expandable?.expandedKeys.has(key) ?? false;
                  const isSelected =
                    selectedRowKey !== undefined && selectedRowKey !== null && selectedRowKey === key;
                  const visibleCells = tableRow.getVisibleCells();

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
                        className={cn(...getRowClassParts(isPillList, isSelected, hasRowClick))}
                      >
                        {visibleCells.map((cell, cellIdx) => {
                          const meta = cell.column.columnDef.meta as DataTableColumnMeta<T> | undefined;
                          if (meta?.isExpand) {
                            return (
                              <td
                                key={cell.id}
                                className={cn(
                                  'py-2.5 pr-2 transition-[background-color] duration-150 ease-out',
                                  isPillList
                                    ? cn('rounded-l-md pl-2', isSelected ? 'bg-accent-tint' : 'bg-elevated')
                                    : cn('first:pl-5', isSelected ? 'bg-accent-tint' : 'bg-surface'),
                                  expandHoverClasses,
                                )}
                              >
                                {flexRender(cell.column.columnDef.cell, cell.getContext())}
                              </td>
                            );
                          }
                          const col = meta?.column;
                          if (!col) return null;
                          return (
                            <td
                              key={cell.id}
                              className={cn(
                                ...getDataCellClassParts({
                                  col,
                                  cellIdx,
                                  cellCount: visibleCells.length,
                                  isPillList,
                                  isSelected,
                                  hasRowClick,
                                }),
                              )}
                            >
                              {flexRender(cell.column.columnDef.cell, cell.getContext())}
                            </td>
                          );
                        })}
                      </tr>
                      {expandable && isExpanded ? (
                        <tr>
                          <td
                            colSpan={visibleCells.length}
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

          <div className="flex flex-col gap-2 p-3 md:hidden" data-testid="datatable-mobile-cards">
            {tableRows.map((tableRow) => {
              const row = tableRow.original;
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
        </>
      )}

      {pagination ? <DataTableFooter pagination={pagination} labels={resolvedLabels} /> : null}
    </div>
  );
}
