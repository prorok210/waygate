import { cn } from '@/common/cn';
import { LIST_PAGE_SIZE_OPTIONS } from '@/common/listPaginationParams';
import { PillLabel, Select, TextInput } from '@/common/ui';
import type { SelectOption } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { SubscriptionStatusFilter } from '../hooks/useSubscriptionsPage';

export interface SubscriptionsToolbarProps {
  searchText: string;
  selectedUserId?: number;
  userFilterOptions: SelectOption[];
  validStatus: SubscriptionStatusFilter;
  pageSize: number;
  onSearchChange: (val: string) => void;
  onUserFilterChange: (val: string) => void;
  onStatusFilterChange: (val: SubscriptionStatusFilter) => void;
  onPageSizeChange: (nextSize: number) => void;
}

export function SubscriptionsToolbar({
  searchText,
  selectedUserId,
  userFilterOptions,
  validStatus,
  pageSize,
  onSearchChange,
  onUserFilterChange,
  onStatusFilterChange,
  onPageSizeChange,
}: SubscriptionsToolbarProps) {
  const { t } = useI18n();

  const statusFilters: ReadonlyArray<{ value: SubscriptionStatusFilter; label: string }> = [
    { value: '', label: t('subscriptions.statuses.all') },
    { value: 'active', label: t('subscriptions.statuses.active') },
    { value: 'disabled', label: t('subscriptions.statuses.disabled') },
    { value: 'expired', label: t('subscriptions.statuses.expired') },
    { value: 'limited', label: t('subscriptions.statuses.limited') },
  ];

  const pageSizeOptions: SelectOption[] = LIST_PAGE_SIZE_OPTIONS.map((size) => ({
    value: String(size),
    label: t('subscriptions.pageSizeOption', { count: size }),
  }));

  return (
    <div className="flex w-full flex-wrap items-center justify-between gap-2.5">
      <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
        <TextInput
          aria-label={t('subscriptions.searchLabel')}
          name="subscription-search"
          spellCheck={false}
          value={searchText}
          placeholder={t('subscriptions.searchPlaceholder')}
          className="h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-56"
          onChange={(e) => onSearchChange(e.target.value)}
        />
        <Select
          size="sm"
          aria-label={t('subscriptions.userFilterLabel')}
          name="user_id"
          value={selectedUserId ? String(selectedUserId) : ''}
          options={userFilterOptions}
          className="w-full sm:w-44"
          onValueChange={(next) => onUserFilterChange(next)}
        />
        <Select
          size="sm"
          aria-label={t('subscriptions.pageSizeLabel')}
          name="subscriptions-page-size"
          value={String(pageSize)}
          options={pageSizeOptions}
          className="w-full sm:w-32"
          onValueChange={(next) => {
            const parsed = Number.parseInt(next, 10);
            if (Number.isFinite(parsed) && parsed > 0) onPageSizeChange(parsed);
          }}
        />
      </div>

      <div
        role="group"
        aria-label={t('subscriptions.statusFilterLabel')}
        className="inline-flex max-w-full flex-wrap items-center gap-1 rounded-md border border-line-hairline bg-input p-1"
      >
        {statusFilters.map((f) => {
          const active = validStatus === f.value;
          return (
            <button
              key={f.value || 'all'}
              type="button"
              aria-pressed={active}
              onClick={() => onStatusFilterChange(f.value)}
              className={cn(
                'waygate-touch-target waygate-pill inline-flex h-9 items-center justify-center rounded-sm border px-2.5 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out md:h-7',
                active
                  ? 'waygate-pill-active border-accent-signal/35 text-fg'
                  : 'border-transparent text-fg-secondary hover:text-fg',
              )}
            >
              <PillLabel>{f.label}</PillLabel>
            </button>
          );
        })}
      </div>
    </div>
  );
}
