import type { FormEvent } from 'react';
import { Button, Select, TextInput } from '@/common/ui';
import type { SelectOption } from '@/common/ui';
import { useI18n } from '@/i18n';
import { AUDIT_PAGE_SIZES, parseAuditPageSize } from '../model/auditFormat';
import type { AuditPageSize } from '../model/auditFormat';

export interface AuditFiltersBarProps {
  draftActor: string;
  draftAction: string;
  draftTargetKind: string;
  draftTargetId: string;
  pageSize: AuditPageSize;
  isFiltered?: boolean;
  onDraftActorChange: (value: string) => void;
  onDraftActionChange: (value: string) => void;
  onDraftTargetKindChange: (value: string) => void;
  onDraftTargetIdChange: (value: string) => void;
  onPageSizeChange: (nextSize: AuditPageSize) => void;
  onApply: (event: FormEvent<HTMLFormElement>) => void;
  onClear: () => void;
}

export function AuditFiltersBar({
  draftActor,
  draftAction,
  draftTargetKind,
  draftTargetId,
  pageSize,
  isFiltered = false,
  onDraftActorChange,
  onDraftActionChange,
  onDraftTargetKindChange,
  onDraftTargetIdChange,
  onPageSizeChange,
  onApply,
  onClear,
}: AuditFiltersBarProps) {
  const { t } = useI18n();

  const hasFilters =
    isFiltered ||
    Boolean(draftActor.trim() || draftAction.trim() || draftTargetKind.trim() || draftTargetId.trim());

  const pageSizeOptions: SelectOption[] = AUDIT_PAGE_SIZES.map((size) => ({
    value: String(size),
    label: t('audit.perPageOption', { size }),
  }));

  return (
    <form
      onSubmit={onApply}
      aria-label={t('audit.filtersAriaLabel')}
      className="waygate-card flex flex-wrap items-center gap-2 rounded-lg border border-line-hairline bg-surface px-5 py-3"
    >
      <div className="min-w-[140px] flex-1">
        <label htmlFor="audit-filter-actor" className="sr-only">
          {t('audit.filterActor')}
        </label>
        <TextInput
          id="audit-filter-actor"
          name="actor"
          type="text"
          monospace
          spellCheck={false}
          autoComplete="off"
          value={draftActor}
          onChange={(e) => onDraftActorChange(e.target.value)}
          placeholder={t('audit.placeholderActor')}
          className="h-9 text-[0.8125rem] md:h-9 md:text-[0.8125rem]"
        />
      </div>

      <div className="min-w-[155px] flex-1">
        <label htmlFor="audit-filter-action" className="sr-only">
          {t('audit.filterAction')}
        </label>
        <TextInput
          id="audit-filter-action"
          name="action"
          type="text"
          monospace
          spellCheck={false}
          autoComplete="off"
          value={draftAction}
          onChange={(e) => onDraftActionChange(e.target.value)}
          placeholder={t('audit.placeholderAction')}
          className="h-9 text-[0.8125rem] md:h-9 md:text-[0.8125rem]"
        />
      </div>

      <div className="min-w-[140px] flex-1">
        <label htmlFor="audit-filter-target-kind" className="sr-only">
          {t('audit.filterTargetKind')}
        </label>
        <TextInput
          id="audit-filter-target-kind"
          name="target_kind"
          type="text"
          monospace
          spellCheck={false}
          autoComplete="off"
          value={draftTargetKind}
          onChange={(e) => onDraftTargetKindChange(e.target.value)}
          placeholder={t('audit.placeholderTargetKind')}
          className="h-9 text-[0.8125rem] md:h-9 md:text-[0.8125rem]"
        />
      </div>

      <div className="w-full sm:w-28">
        <label htmlFor="audit-filter-target-id" className="sr-only">
          {t('audit.filterTargetId')}
        </label>
        <TextInput
          id="audit-filter-target-id"
          name="target_id"
          type="text"
          monospace
          spellCheck={false}
          autoComplete="off"
          value={draftTargetId}
          onChange={(e) => onDraftTargetIdChange(e.target.value)}
          placeholder={t('audit.placeholderTargetId')}
          className="h-9 text-[0.8125rem] md:h-9 md:text-[0.8125rem]"
        />
      </div>

      <div className="w-full sm:w-36">
        <label htmlFor="audit-filter-page-size" className="sr-only">
          {t('audit.filterPageSize')}
        </label>
        <Select
          id="audit-filter-page-size"
          size="sm"
          name="page_size"
          aria-label={t('audit.filterPageSize')}
          value={String(pageSize)}
          options={pageSizeOptions}
          onValueChange={(next) => onPageSizeChange(parseAuditPageSize(next))}
        />
      </div>

      <div className="flex items-center gap-1.5 sm:ml-auto">
        {hasFilters ? (
          <Button variant="ghost" size="sm" type="button" onClick={onClear}>
            {t('audit.clearFilters')}
          </Button>
        ) : null}
        <Button variant="secondary" size="sm" type="submit">
          {t('audit.applyFilters')}
        </Button>
      </div>
    </form>
  );
}
