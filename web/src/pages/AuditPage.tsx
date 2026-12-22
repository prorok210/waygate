import { useCallback, useMemo, useState } from 'react';
import type { FormEvent } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { useLimitPlusOnePagination } from '@/common/hooks/useLimitPlusOnePagination';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import type { SearchParamUpdates } from '@/common/hooks/useSyncedSearchParams';
import { Button, DataTable, EmptyState, NavAudit, StatusBadge, SubHeaderStrip } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import {
  AuditDetailDrawer,
  AuditFiltersBar,
  auditQueries,
  classifyAuditActionTone,
  extractAuditApiError,
  parseAuditPageSize,
  parseInitialAuditPage,
  summarizeAuditMeta,
} from '@/modules/audit';
import type { AuditPageSize } from '@/modules/audit';

export function AuditPage() {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const [searchParams, updateParams] = useSyncedSearchParams();

  const appliedActor = searchParams.get('actor') ?? '';
  const appliedAction = (searchParams.get('action') ?? '').trim();
  const appliedTargetKind = (searchParams.get('target_kind') ?? '').trim();
  const appliedTargetId = searchParams.get('target_id') ?? '';
  const pageSize = parseAuditPageSize(searchParams.get('limit'));
  const urlPage = parseInitialAuditPage(searchParams.get('offset'), pageSize);

  const [prevApplied, setPrevApplied] = useState({
    actor: appliedActor,
    action: appliedAction,
    targetKind: appliedTargetKind,
    targetId: appliedTargetId,
  });
  const [draftActor, setDraftActor] = useState(appliedActor);
  const [draftAction, setDraftAction] = useState(appliedAction);
  const [draftTargetKind, setDraftTargetKind] = useState(appliedTargetKind);
  const [draftTargetId, setDraftTargetId] = useState(appliedTargetId);

  if (
    appliedActor !== prevApplied.actor ||
    appliedAction !== prevApplied.action ||
    appliedTargetKind !== prevApplied.targetKind ||
    appliedTargetId !== prevApplied.targetId
  ) {
    setPrevApplied({
      actor: appliedActor,
      action: appliedAction,
      targetKind: appliedTargetKind,
      targetId: appliedTargetId,
    });
    setDraftActor(appliedActor);
    setDraftAction(appliedAction);
    setDraftTargetKind(appliedTargetKind);
    setDraftTargetId(appliedTargetId);
  }

  const [inspectedEntry, setInspectedEntry] = useState<Schemas['AuditDTO'] | null>(null);

  const pagination = useLimitPlusOnePagination({ pageSize, initialPage: urlPage });
  const [prevUrlPage, setPrevUrlPage] = useState(urlPage);
  if (urlPage !== prevUrlPage) {
    setPrevUrlPage(urlPage);
    pagination.setPage(urlPage);
  }

  const queryParams = useMemo(
    () => ({
      actor: appliedActor || undefined,
      action: appliedAction || undefined,
      target_kind: appliedTargetKind || undefined,
      target_id: appliedTargetId || undefined,
      limit: pagination.requestLimit,
      offset: pagination.offset,
    }),
    [
      appliedActor,
      appliedAction,
      appliedTargetKind,
      appliedTargetId,
      pagination.requestLimit,
      pagination.offset,
    ],
  );

  const auditQuery = useQuery(auditQueries.list(queryParams));

  const { visibleItems, hasNext, hasPrev } = useMemo(
    () => pagination.slicePage(auditQuery.data?.items ?? []),
    [pagination, auditQuery.data?.items],
  );
  const observedActions = useMemo(() => visibleItems.map((item) => item.action), [visibleItems]);
  const observedTargetKinds = useMemo(() => visibleItems.map((item) => item.target_kind), [visibleItems]);

  const syncUrlParams = useCallback(
    (updates: SearchParamUpdates) => {
      updateParams(updates, { replace: true });
    },
    [updateParams],
  );

  const handleApplyFilters = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    syncUrlParams({
      actor: draftActor.trim() || null,
      action: draftAction.trim() || null,
      target_kind: draftTargetKind.trim() || null,
      target_id: draftTargetId.trim() || null,
      offset: '0',
    });
  };

  const handleClearFilters = () => {
    setDraftActor('');
    setDraftAction('');
    setDraftTargetKind('');
    setDraftTargetId('');
    syncUrlParams({
      actor: null,
      action: null,
      target_kind: null,
      target_id: null,
      offset: '0',
    });
  };

  const handlePageSizeChange = (nextSize: AuditPageSize) => {
    syncUrlParams({ limit: String(nextSize), offset: '0' });
  };

  const handlePrevPage = () => {
    syncUrlParams({ offset: String(Math.max(0, (pagination.page - 1) * pagination.pageSize)) });
  };

  const handleNextPage = () => {
    syncUrlParams({ offset: String((pagination.page + 1) * pagination.pageSize) });
  };

  const isFiltered = Boolean(appliedActor || appliedAction || appliedTargetKind || appliedTargetId);
  const startEntry = visibleItems.length > 0 ? pagination.offset + 1 : 0;
  const endEntry = pagination.offset + visibleItems.length;

  const columns: DataTableColumn<Schemas['AuditDTO']>[] = [
    {
      key: 'created_at',
      header: t('audit.colTimestamp'),
      renderCell: (row) => <span className="type-mono-sm text-fg">{formatUtcTimestamp(row.created_at)}</span>,
    },
    {
      key: 'actor',
      header: t('audit.colActor'),
      renderCell: (row) => (
        <span translate="no" className="type-mono-sm text-accent-signal">
          {row.actor}
        </span>
      ),
    },
    {
      key: 'action',
      header: t('audit.colAction'),
      renderCell: (row) => (
        <StatusBadge tone={classifyAuditActionTone(row.action)} label={row.action} size="sm" />
      ),
    },
    {
      key: 'target',
      header: t('audit.colTarget'),
      renderCell: (row) => (
        <span translate="no" className="type-mono-sm text-fg">
          {row.target_kind}
          {row.target_id ? `:${row.target_id}` : ''}
        </span>
      ),
    },
    {
      key: 'meta',
      header: t('audit.colMeta'),
      renderCell: (row) => {
        const summary = summarizeAuditMeta(row.meta);
        return (
          <span
            translate="no"
            title={summary}
            className="type-mono-sm block max-w-[165px] truncate text-fg-secondary lg:max-w-[240px] xl:max-w-[380px]"
          >
            {summary}
          </span>
        );
      },
    },
    {
      key: 'inspect',
      header: t('audit.colInspect'),
      align: 'right',
      renderCell: (row) => (
        <Button
          variant="ghost"
          size="sm"
          onClick={(e) => {
            e.stopPropagation();
            setInspectedEntry(row);
          }}
        >
          {t('audit.inspect')}
        </Button>
      ),
    },
  ];

  const errorMessage = auditQuery.isError
    ? extractAuditApiError(auditQuery.error, t('audit.loadErrorFallback'))
    : null;

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        title={t('audit.title')}
        freshness={
          visibleItems.length > 0
            ? t('audit.freshnessRange', { start: startEntry, end: endEntry, page: pagination.page + 1 })
            : t('audit.freshnessEmpty', { page: pagination.page + 1 })
        }
      />

      <AuditFiltersBar
        draftActor={draftActor}
        draftAction={draftAction}
        draftTargetKind={draftTargetKind}
        draftTargetId={draftTargetId}
        pageSize={pageSize}
        isFiltered={isFiltered}
        observedActions={observedActions}
        observedTargetKinds={observedTargetKinds}
        onDraftActorChange={setDraftActor}
        onDraftActionChange={setDraftAction}
        onDraftTargetKindChange={setDraftTargetKind}
        onDraftTargetIdChange={setDraftTargetId}
        onPageSizeChange={handlePageSizeChange}
        onApply={handleApplyFilters}
        onClear={handleClearFilters}
      />

      <DataTable
        title={t('audit.tableTitle')}
        variant="dense"
        rows={visibleItems}
        columns={columns}
        getRowKey={(row) => row.id}
        labels={tableLabels}
        loading={auditQuery.isLoading}
        error={errorMessage}
        onRetry={() => void auditQuery.refetch()}
        isFiltered={isFiltered}
        onRowClick={setInspectedEntry}
        renderMobileCard={(row) => (
          <div className="flex flex-col gap-2">
            <div className="flex items-start justify-between gap-2">
              <StatusBadge tone={classifyAuditActionTone(row.action)} label={row.action} size="sm" />
              <span className="type-mono-sm text-fg-muted">{formatUtcTimestamp(row.created_at)}</span>
            </div>
            <div className="flex items-center justify-between gap-2">
              <span translate="no" className="type-mono-sm truncate text-accent-signal">
                {row.actor}
              </span>
              <span translate="no" className="type-mono-sm truncate text-fg">
                {row.target_kind}
                {row.target_id ? `:${row.target_id}` : ''}
              </span>
            </div>
            <div className="flex justify-end pt-1">
              <Button
                variant="ghost"
                size="sm"
                onClick={(e) => {
                  e.stopPropagation();
                  setInspectedEntry(row);
                }}
              >
                {t('audit.inspect')}
              </Button>
            </div>
          </div>
        )}
        emptyState={
          <EmptyState
            icon={<NavAudit size={20} />}
            title={t('audit.emptyTitle')}
            description={t('audit.emptyDesc')}
          />
        }
        filteredEmptyState={
          <EmptyState
            icon={<NavAudit size={20} />}
            title={t('audit.filteredEmptyTitle')}
            description={t('audit.filteredEmptyDesc')}
            primaryAction={{ label: t('audit.clearFiltersAction'), onClick: handleClearFilters }}
          />
        }
        pagination={{
          mode: 'limit-plus-one',
          page: pagination.page,
          hasPrev,
          hasNext,
          onPrev: handlePrevPage,
          onNext: handleNextPage,
        }}
      />

      <AuditDetailDrawer entry={inspectedEntry} onClose={() => setInspectedEntry(null)} />
    </div>
  );
}
