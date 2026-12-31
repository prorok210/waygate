import type { ReactNode } from 'react';

export interface DataTableColumn<T> {
  key: string;
  header: ReactNode;
  sortLabel?: string;
  sortable?: boolean;
  sortAccessor?: (row: T) => string | number | boolean | null | undefined;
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

export interface DataTableLabels {
  showingRange?: (start: number, end: number, total: number) => string;
  showingWindowCap?: (count: number, label: string, cap: number) => string;
  records?: string;
  page?: (pageNumber: number) => string;
  previous?: string;
  next?: string;
  retry?: string;
  showDetails?: string;
  hideDetails?: string;
  expandRow?: string;
  expandDetails?: string;
  collapseDetails?: string;
  sortBy?: string;
  sortOrderPlaceholder?: string;
  sortAscending?: string;
  sortDescending?: string;
}

export const DEFAULT_DATA_TABLE_LABELS: Required<DataTableLabels> = {
  showingRange: (start, end, total) => `Showing ${start}–${end} of ${total}`,
  showingWindowCap: (count, label, cap) => `Showing ${count} ${label} (window capped at ${cap})`,
  records: 'records',
  page: (pageNumber) => `Page ${pageNumber}`,
  previous: 'Previous',
  next: 'Next',
  retry: 'Retry',
  showDetails: 'Show Details',
  hideDetails: 'Hide Details',
  expandRow: 'Expand row',
  expandDetails: 'Expand details',
  collapseDetails: 'Collapse details',
  sortBy: 'Sort by',
  sortOrderPlaceholder: 'Sort order…',
  sortAscending: 'Sort ascending',
  sortDescending: 'Sort descending',
};

export interface DataTableProps<T> {
  title?: string;
  columns: DataTableColumn<T>[];
  rows: T[];
  getRowKey: (row: T) => string | number;
  getRowTestId?: (row: T) => string;
  variant?: 'dense' | 'pill-list';
  tableLayout?: 'auto' | 'fixed';
  tableClassName?: string;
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
  selectedRowKey?: string | number | null;
  renderMobileCard?: (row: T, context: { isSelected: boolean; isExpanded: boolean }) => ReactNode;
  mobileSkeletonHeight?: number;
  mobileSkeletonCount?: number;
  labels?: DataTableLabels;
  className?: string;
}

export function compareSortValues(a: unknown, b: unknown): number {
  const aNil = a === null || a === undefined;
  const bNil = b === null || b === undefined;
  if (aNil && bNil) return 0;
  if (aNil) return 1;
  if (bNil) return -1;
  if (typeof a === 'number' && typeof b === 'number') {
    if (Number.isNaN(a) && Number.isNaN(b)) return 0;
    if (Number.isNaN(a)) return 1;
    if (Number.isNaN(b)) return -1;
    return a - b;
  }
  if (typeof a === 'boolean' && typeof b === 'boolean') {
    return Number(a) - Number(b);
  }
  return String(a).localeCompare(String(b), undefined, { numeric: true, sensitivity: 'base' });
}

const INTERACTIVE_SELECTOR = 'button, a, input, select, textarea, [role="button"], [role="menuitem"]';

export function isInteractiveDescendant(target: EventTarget | null, currentTarget: EventTarget): boolean {
  if (!(target instanceof Element) || target === currentTarget) return false;
  const closest = target.closest(INTERACTIVE_SELECTOR);
  return closest !== null && closest !== currentTarget;
}

export function getColumnSortValue<T>(row: T, col: DataTableColumn<T>): unknown {
  if (col.sortAccessor) return col.sortAccessor(row);
  if (typeof row === 'object' && row !== null && col.key in row) {
    return (row as Record<string, unknown>)[col.key];
  }
  return undefined;
}

export function getDataCellClassParts<T>({
  col,
  cellIdx,
  cellCount,
  isPillList,
  isSelected,
  hasRowClick,
}: {
  col: DataTableColumn<T>;
  cellIdx: number;
  cellCount: number;
  isPillList: boolean;
  isSelected: boolean;
  hasRowClick: boolean;
}) {
  const cellBg = isPillList
    ? isSelected
      ? 'bg-accent-tint'
      : 'bg-elevated'
    : isSelected
      ? 'bg-accent-tint'
      : 'bg-surface';
  return [
    'type-table px-2 py-2.5 text-fg xl:px-3',
    !isPillList && 'first:pl-5 last:pr-5',
    col.align === 'right' ? 'text-right' : 'text-left',
    isPillList && cellIdx === 0 && 'rounded-l-md',
    isPillList && cellIdx === cellCount - 1 && 'rounded-r-md',
    col.stickyFirst && 'waygate-sticky-first sticky left-0 z-10',
    col.stickyLast && 'waygate-sticky-last sticky right-0 z-10',
    cellBg,
    'transition-[background-color] duration-150 ease-out',
    hasRowClick && 'group-hover:bg-elevated-hover group-focus-visible:bg-accent-tint/60',
    col.className,
  ];
}

export function getAriaSortValue(
  canSort: boolean,
  sortDir: false | 'asc' | 'desc',
): 'ascending' | 'descending' | 'none' | undefined {
  if (!canSort) return undefined;
  return sortDir === 'asc' ? 'ascending' : sortDir === 'desc' ? 'descending' : 'none';
}

export function getRowClassParts(isPillList: boolean, _isSelected: boolean, hasRowClick: boolean) {
  return [
    'group bg-transparent',
    !isPillList && 'h-10 border-t border-line-divider',
    hasRowClick && 'cursor-pointer focus-visible:outline-none',
  ];
}

export function getHeaderClassParts<T>(col: DataTableColumn<T>, isPillList = false) {
  return [
    'type-header px-2 whitespace-nowrap text-fg-secondary xl:px-3',
    !isPillList && 'first:pl-5 last:pr-5',
    col.align === 'right' ? 'text-right' : 'text-left',
    col.stickyFirst && 'waygate-sticky-first sticky left-0 z-10 bg-capsule',
    col.stickyLast && 'waygate-sticky-last sticky right-0 z-10 bg-capsule',
    col.className,
  ];
}

export function getMobileCardClassParts(isSelected: boolean, hasRowClick: boolean) {
  return [
    'flex flex-col gap-2.5 rounded-lg border p-3.5 transition-[background-color,border-color] duration-150 ease-out',
    isSelected ? 'border-accent-signal/40 bg-accent-tint' : 'border-line-hairline bg-capsule',
    hasRowClick && 'cursor-pointer hover:bg-elevated-hover active:bg-elevated-hover',
  ];
}

export function updateTableScrollEdges(el: HTMLDivElement) {
  const canScrollLeft = el.scrollLeft > 1;
  const canScrollRight = el.scrollWidth - el.clientWidth - el.scrollLeft > 1;
  el.dataset.scrollLeft = canScrollLeft ? 'true' : 'false';
  el.dataset.scrollRight = canScrollRight ? 'true' : 'false';
}

export function resolvePaginationFooter(
  pagination: Exclude<DataTablePagination, { mode: 'window-cap' }>,
  labels: Required<DataTableLabels>,
) {
  if (pagination.mode === 'limit-plus-one') {
    return {
      summary: labels.page(pagination.page + 1),
      disablePrev: !pagination.hasPrev,
      disableNext: !pagination.hasNext,
      onPrev: pagination.onPrev,
      onNext: pagination.onNext,
    };
  }
  const totalPages = Math.max(1, Math.ceil(pagination.totalItems / pagination.pageSize));
  const rawStart = pagination.page * pagination.pageSize + 1;
  const outOfRange = pagination.totalItems === 0 || rawStart > pagination.totalItems;
  const startIdx = outOfRange ? 0 : rawStart;
  const endIdx = outOfRange
    ? 0
    : Math.min(pagination.totalItems, (pagination.page + 1) * pagination.pageSize);
  return {
    summary: labels.showingRange(startIdx, endIdx, pagination.totalItems),
    disablePrev: pagination.page <= 0,
    disableNext: pagination.page + 1 >= totalPages,
    onPrev: () => pagination.onPageChange(pagination.page - 1),
    onNext: () => pagination.onPageChange(pagination.page + 1),
  };
}
