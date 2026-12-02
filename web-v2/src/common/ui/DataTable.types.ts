import type { ReactNode } from 'react';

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
  selectedRowKey?: string | number | null;
  renderMobileCard?: (row: T, context: { isSelected: boolean; isExpanded: boolean }) => ReactNode;
  labels?: DataTableLabels;
  className?: string;
}
