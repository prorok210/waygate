import type { FormEvent } from 'react';
import { Button, FormField, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { AUDIT_PAGE_SIZES, parseAuditPageSize } from '../model/auditFormat';
import type { AuditPageSize } from '../model/auditFormat';

export interface AuditFiltersBarProps {
  draftActor: string;
  draftAction: string;
  draftTargetKind: string;
  draftTargetId: string;
  pageSize: AuditPageSize;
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
  onDraftActorChange,
  onDraftActionChange,
  onDraftTargetKindChange,
  onDraftTargetIdChange,
  onPageSizeChange,
  onApply,
  onClear,
}: AuditFiltersBarProps) {
  const { t } = useI18n();

  return (
    <form
      onSubmit={onApply}
      aria-label={t('audit.filtersAriaLabel')}
      className="waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-4"
    >
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
        <FormField id="audit-filter-actor" label={t('audit.filterActor')}>
          <TextInput
            id="audit-filter-actor"
            name="actor"
            type="text"
            monospace
            spellCheck={false}
            autoComplete="off"
            value={draftActor}
            onChange={(e) => onDraftActorChange(e.target.value)}
            placeholder="ops-admin…"
          />
        </FormField>

        <FormField id="audit-filter-action" label={t('audit.filterAction')}>
          <TextInput
            id="audit-filter-action"
            name="action"
            type="text"
            monospace
            spellCheck={false}
            autoComplete="off"
            value={draftAction}
            onChange={(e) => onDraftActionChange(e.target.value)}
            placeholder="ip_rotation.cutover…"
          />
        </FormField>

        <FormField id="audit-filter-target-kind" label={t('audit.filterTargetKind')}>
          <TextInput
            id="audit-filter-target-kind"
            name="target_kind"
            type="text"
            monospace
            spellCheck={false}
            autoComplete="off"
            value={draftTargetKind}
            onChange={(e) => onDraftTargetKindChange(e.target.value)}
            placeholder="node, alert_mute…"
          />
        </FormField>

        <FormField id="audit-filter-target-id" label={t('audit.filterTargetId')}>
          <TextInput
            id="audit-filter-target-id"
            name="target_id"
            type="text"
            monospace
            spellCheck={false}
            autoComplete="off"
            value={draftTargetId}
            onChange={(e) => onDraftTargetIdChange(e.target.value)}
            placeholder="14…"
          />
        </FormField>

        <FormField id="audit-filter-page-size" label={t('audit.filterPageSize')}>
          <Select
            id="audit-filter-page-size"
            name="page_size"
            value={String(pageSize)}
            onChange={(e) => onPageSizeChange(parseAuditPageSize(e.target.value))}
          >
            {AUDIT_PAGE_SIZES.map((size) => (
              <option key={size} value={String(size)}>
                {t('audit.perPageOption', { size })}
              </option>
            ))}
          </Select>
        </FormField>
      </div>

      <div className="flex flex-wrap items-center justify-end gap-2">
        <Button variant="ghost" type="button" onClick={onClear}>
          {t('audit.clearFilters')}
        </Button>
        <Button variant="secondary" type="submit">
          {t('audit.applyFilters')}
        </Button>
      </div>
    </form>
  );
}
