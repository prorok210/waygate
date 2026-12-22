import type { FormEvent } from 'react';
import { Button, Select, TextInput } from '@/common/ui';
import type { SelectOption } from '@/common/ui';
import { type I18nKey, useI18n } from '@/i18n';
import {
  AUDIT_ACTION_GROUPS,
  AUDIT_PAGE_SIZES,
  AUDIT_TARGET_KINDS,
  KNOWN_AUDIT_ACTIONS,
  KNOWN_AUDIT_TARGET_KINDS,
  collectExtraAuditValues,
  parseAuditPageSize,
} from '../model/auditFormat';
import type { AuditActionGroupKey, AuditPageSize } from '../model/auditFormat';

const ACTION_GROUP_LABEL_KEY: Record<AuditActionGroupKey, I18nKey> = {
  nodes: 'audit.actionGroups.nodes',
  routing: 'audit.actionGroups.routing',
  users: 'audit.actionGroups.users',
  alerts: 'audit.actionGroups.alerts',
  dnsSettings: 'audit.actionGroups.dnsSettings',
  authAdmins: 'audit.actionGroups.authAdmins',
};

export interface AuditFiltersBarProps {
  draftActor: string;
  draftAction: string;
  draftTargetKind: string;
  draftTargetId: string;
  pageSize: AuditPageSize;
  isFiltered?: boolean;
  observedActions?: readonly string[];
  observedTargetKinds?: readonly string[];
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
  observedActions = [],
  observedTargetKinds = [],
  onDraftActorChange,
  onDraftActionChange,
  onDraftTargetKindChange,
  onDraftTargetIdChange,
  onPageSizeChange,
  onApply,
  onClear,
}: AuditFiltersBarProps) {
  const { t } = useI18n();

  const normalizedAction = draftAction.trim();
  const normalizedTargetKind = draftTargetKind.trim();

  const hasFilters =
    isFiltered ||
    Boolean(draftActor.trim() || normalizedAction || normalizedTargetKind || draftTargetId.trim());

  const extraActions = collectExtraAuditValues(KNOWN_AUDIT_ACTIONS, [normalizedAction, ...observedActions]);
  const extraTargetKinds = collectExtraAuditValues(KNOWN_AUDIT_TARGET_KINDS, [
    normalizedTargetKind,
    ...observedTargetKinds,
  ]);

  const targetKindOptions: SelectOption[] = [
    { value: '', label: t('audit.allTargetKinds') },
    ...AUDIT_TARGET_KINDS.map((kind) => ({ value: kind, label: kind })),
    ...extraTargetKinds.map((kind) => ({ value: kind, label: kind })),
  ];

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

      <div className="min-w-[175px] flex-1">
        <label htmlFor="audit-filter-action" className="sr-only">
          {t('audit.filterAction')}
        </label>
        <Select
          id="audit-filter-action"
          name="action"
          size="sm"
          aria-label={t('audit.filterAction')}
          value={normalizedAction}
          onValueChange={onDraftActionChange}
          className="h-9 text-[0.8125rem]"
        >
          <option value="">{t('audit.allActions')}</option>
          {AUDIT_ACTION_GROUPS.map((group) => (
            <optgroup key={group.key} label={t(ACTION_GROUP_LABEL_KEY[group.key])}>
              {group.actions.map((action) => (
                <option key={action} value={action}>
                  {action}
                </option>
              ))}
            </optgroup>
          ))}
          {extraActions.length > 0 ? (
            <optgroup label={t('audit.actionGroups.other')}>
              {extraActions.map((action) => (
                <option key={action} value={action}>
                  {action}
                </option>
              ))}
            </optgroup>
          ) : null}
        </Select>
      </div>

      <div className="min-w-[150px] flex-1">
        <label htmlFor="audit-filter-target-kind" className="sr-only">
          {t('audit.filterTargetKind')}
        </label>
        <Select
          id="audit-filter-target-kind"
          name="target_kind"
          size="sm"
          aria-label={t('audit.filterTargetKind')}
          value={normalizedTargetKind}
          options={targetKindOptions}
          onValueChange={onDraftTargetKindChange}
          className="h-9 text-[0.8125rem]"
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
          className="h-9 text-[0.8125rem]"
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
