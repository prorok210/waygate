import { useCallback, useMemo, useState } from 'react';
import type { FormEvent } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { auditApi, queryKeys } from '../../api/queries';
import type { AuditDTO } from '../../api/types';
import { Copy, NavAudit } from '../../components/icons';
import {
  Button,
  DataTable,
  EmptyState,
  FormField,
  InsetMiniTile,
  Select,
  SlideOverInspector,
  SubHeaderStrip,
  TextInput,
  useToast,
} from '../../components/ui';
import type { DataTableColumn } from '../../components/ui';
import { useLimitPlusOnePagination } from '../../hooks/useLimitPlusOnePagination';
import { useSyncedSearchParams } from '../../hooks/useSyncedSearchParams';
import type { SearchParamUpdates } from '../../hooks/useSyncedSearchParams';

type AuditPageSize = 50 | 100 | 250;
const AUDIT_PAGE_SIZES: readonly AuditPageSize[] = [50, 100, 250];

function parseAuditPageSize(raw: string | null): AuditPageSize {
  const num = raw ? Number.parseInt(raw, 10) : 50;
  if (num === 50 || num === 100 || num === 250) return num;
  return 50;
}

function parseInitialPage(offsetRaw: string | null, pageSize: number): number {
  const offset = offsetRaw ? Number.parseInt(offsetRaw, 10) : 0;
  if (!Number.isFinite(offset) || offset <= 0) return 0;
  return Math.floor(offset / pageSize);
}

const UTC_FORMATTER = new Intl.DateTimeFormat('en-GB', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hour12: false,
  timeZone: 'UTC',
});

function formatUtcTimestamp(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  const parts = UTC_FORMATTER.formatToParts(date);
  const byType = new Map(parts.map((p) => [p.type, p.value]));
  return `${byType.get('year') ?? '0000'}-${byType.get('month') ?? '00'}-${byType.get('day') ?? '00'} ${byType.get('hour') ?? '00'}:${byType.get('minute') ?? '00'}:${byType.get('second') ?? '00'} UTC`;
}

function summarizeMeta(meta: Record<string, unknown> | null): string {
  if (!meta) return '{}';
  const raw = JSON.stringify(meta);
  if (raw.length <= 72) return raw;
  return `${raw.slice(0, 69)}…`;
}

export function AuditPage() {
  const [searchParams, updateParams] = useSyncedSearchParams();
  const { toast } = useToast();

  const appliedActor = searchParams.get('actor') ?? '';
  const appliedAction = searchParams.get('action') ?? '';
  const appliedTargetKind = searchParams.get('target_kind') ?? '';
  const appliedTargetId = searchParams.get('target_id') ?? '';
  const pageSize = parseAuditPageSize(searchParams.get('limit'));
  const urlPage = parseInitialPage(searchParams.get('offset'), pageSize);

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

  const [inspectedEntry, setInspectedEntry] = useState<AuditDTO | null>(null);
  const [copiedMeta, setCopiedMeta] = useState(false);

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

  const auditQuery = useQuery({
    queryKey: queryKeys.audit(queryParams),
    queryFn: () => auditApi.list(queryParams),
  });

  const { visibleItems, hasNext, hasPrev } = useMemo(
    () => pagination.slicePage(auditQuery.data?.items ?? []),
    [pagination, auditQuery.data?.items],
  );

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
    syncUrlParams({
      limit: String(nextSize),
      offset: '0',
    });
  };

  const handlePrevPage = () => {
    const nextOffset = Math.max(0, (pagination.page - 1) * pagination.pageSize);
    syncUrlParams({ offset: String(nextOffset) });
  };

  const handleNextPage = () => {
    const nextOffset = (pagination.page + 1) * pagination.pageSize;
    syncUrlParams({ offset: String(nextOffset) });
  };

  const handleCopyMeta = async (meta: Record<string, unknown> | null) => {
    try {
      await navigator.clipboard.writeText(JSON.stringify(meta ?? {}, null, 2));
      setCopiedMeta(true);
      toast({ severity: 'success', title: 'Audit metadata JSON copied' });
      setTimeout(() => setCopiedMeta(false), 2000);
    } catch {
      toast({
        severity: 'error',
        title: 'Clipboard unavailable',
        description: 'Copy the JSON directly from the metadata viewer.',
      });
    }
  };

  const isFiltered = Boolean(appliedActor || appliedAction || appliedTargetKind || appliedTargetId);
  const startEntry = visibleItems.length > 0 ? pagination.offset + 1 : 0;
  const endEntry = pagination.offset + visibleItems.length;

  const columns: DataTableColumn<AuditDTO>[] = [
    {
      key: 'created_at',
      header: 'Timestamp (UTC)',
      renderCell: (row) => (
        <span className="type-mono-sm text-[#F8FAFC]">{formatUtcTimestamp(row.created_at)}</span>
      ),
    },
    {
      key: 'actor',
      header: 'Actor',
      renderCell: (row) => (
        <span translate="no" className="type-mono-sm text-[#9D86FF]">
          {row.actor}
        </span>
      ),
    },
    {
      key: 'action',
      header: 'Action',
      renderCell: (row) => (
        <span translate="no" className="type-mono-sm text-[#4FD1C5]">
          {row.action}
        </span>
      ),
    },
    {
      key: 'target',
      header: 'Target',
      renderCell: (row) => (
        <span translate="no" className="type-mono-sm text-[#F8FAFC]">
          {row.target_kind}
          {row.target_id ? `:${row.target_id}` : ''}
        </span>
      ),
    },
    {
      key: 'meta',
      header: 'Metadata Summary',
      renderCell: (row) => {
        const summary = summarizeMeta(row.meta);
        return (
          <span
            translate="no"
            title={summary}
            className="type-mono-sm block max-w-[165px] truncate text-[#A0A4B8] lg:max-w-[240px] xl:max-w-[380px]"
          >
            {summary}
          </span>
        );
      },
    },
    {
      key: 'inspect',
      header: 'Inspect',
      align: 'right',
      renderCell: (row) => (
        <Button
          variant="secondary"
          size="sm"
          onClick={(e) => {
            e.stopPropagation();
            setCopiedMeta(false);
            setInspectedEntry(row);
          }}
        >
          Inspect
        </Button>
      ),
    },
  ];

  const errorMessage = auditQuery.isError
    ? auditQuery.error instanceof ApiError
      ? auditQuery.error.error
      : auditQuery.error instanceof Error
        ? auditQuery.error.message
        : 'Failed to load audit log'
    : null;

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[{ label: 'Operations' }, { label: 'Audit Log' }]}
        title="Audit Log"
        freshness={
          visibleItems.length > 0
            ? `Showing entries ${startEntry}–${endEntry} (Page ${pagination.page + 1})`
            : `Page ${pagination.page + 1} · Immutable control-plane audit ledger`
        }
      />

      {/* Server Filter Bento Bar */}
      <form
        onSubmit={handleApplyFilters}
        aria-label="Audit log server filters"
        className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-4"
      >
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
          <FormField id="audit-filter-actor" label="Actor">
            <TextInput
              id="audit-filter-actor"
              name="actor"
              type="text"
              monospace
              spellCheck={false}
              autoComplete="off"
              value={draftActor}
              onChange={(e) => setDraftActor(e.target.value)}
              placeholder="ops-admin…"
            />
          </FormField>

          <FormField id="audit-filter-action" label="Action">
            <TextInput
              id="audit-filter-action"
              name="action"
              type="text"
              monospace
              spellCheck={false}
              autoComplete="off"
              value={draftAction}
              onChange={(e) => setDraftAction(e.target.value)}
              placeholder="ip_rotation.cutover…"
            />
          </FormField>

          <FormField id="audit-filter-target-kind" label="Target Kind">
            <TextInput
              id="audit-filter-target-kind"
              name="target_kind"
              type="text"
              monospace
              spellCheck={false}
              autoComplete="off"
              value={draftTargetKind}
              onChange={(e) => setDraftTargetKind(e.target.value)}
              placeholder="node, alert_mute…"
            />
          </FormField>

          <FormField id="audit-filter-target-id" label="Target ID">
            <TextInput
              id="audit-filter-target-id"
              name="target_id"
              type="text"
              monospace
              spellCheck={false}
              autoComplete="off"
              value={draftTargetId}
              onChange={(e) => setDraftTargetId(e.target.value)}
              placeholder="14…"
            />
          </FormField>

          <FormField id="audit-filter-page-size" label="Page Size">
            <Select
              id="audit-filter-page-size"
              name="page_size"
              value={String(pageSize)}
              onChange={(e) => handlePageSizeChange(parseAuditPageSize(e.target.value))}
            >
              {AUDIT_PAGE_SIZES.map((size) => (
                <option key={size} value={String(size)}>
                  {size} per page
                </option>
              ))}
            </Select>
          </FormField>
        </div>

        <div className="flex flex-wrap items-center justify-end gap-2">
          <Button variant="ghost" type="button" onClick={handleClearFilters}>
            Clear
          </Button>
          <Button variant="primary" type="submit">
            Apply Filters
          </Button>
        </div>
      </form>

      {/* Audit Ledger Table */}
      <DataTable
        title="Audit Entries"
        variant="dense"
        rows={visibleItems}
        columns={columns}
        getRowKey={(row) => row.id}
        loading={auditQuery.isLoading}
        error={errorMessage}
        onRetry={() => void auditQuery.refetch()}
        isFiltered={isFiltered}
        onRowClick={(row) => {
          setCopiedMeta(false);
          setInspectedEntry(row);
        }}
        emptyState={
          <EmptyState
            icon={<NavAudit size={20} />}
            title="No audit events recorded"
            description="Administrative mutations and security events will appear here automatically."
          />
        }
        filteredEmptyState={
          <EmptyState
            icon={<NavAudit size={20} />}
            title="No matching audit entries"
            description="Adjust or clear your actor, action, or target filters."
            primaryAction={{
              label: 'Clear Filters',
              onClick: handleClearFilters,
            }}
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

      {/* 480px Meta Inspector Drawer */}
      <SlideOverInspector
        open={Boolean(inspectedEntry)}
        onOpenChange={(next) => {
          if (!next) setInspectedEntry(null);
        }}
        width={480}
        title={inspectedEntry ? `Audit Entry #${inspectedEntry.id}` : 'Audit Entry'}
        subtitle={inspectedEntry ? inspectedEntry.action : undefined}
        footer={
          inspectedEntry ? (
            <>
              <Button
                variant="secondary"
                leftIcon={<Copy size={14} />}
                onClick={() => {
                  void handleCopyMeta(inspectedEntry.meta);
                }}
              >
                {copiedMeta ? 'Copied' : 'Copy Meta JSON'}
              </Button>
              <Button variant="primary" onClick={() => setInspectedEntry(null)}>
                Close
              </Button>
            </>
          ) : undefined
        }
      >
        {inspectedEntry ? (
          <div className="flex flex-col gap-4">
            <div className="grid grid-cols-2 gap-3">
              <InsetMiniTile label="Actor" value={inspectedEntry.actor} />
              <InsetMiniTile label="Action" value={inspectedEntry.action} />
              <InsetMiniTile
                label="Target"
                value={`${inspectedEntry.target_kind}${inspectedEntry.target_id ? `:${inspectedEntry.target_id}` : ''}`}
              />
              <InsetMiniTile label="Timestamp" value={formatUtcTimestamp(inspectedEntry.created_at)} />
            </div>

            <div className="flex flex-col gap-2">
              <span className="type-header text-[#A0A4B8]">Metadata Payload (JSON)</span>
              <pre
                translate="no"
                className="type-mono overflow-x-auto rounded-[12px] border border-white/8 bg-[#0D0D14] p-4 text-[#A5B4FC]"
              >
                <code>{JSON.stringify(inspectedEntry.meta ?? {}, null, 2)}</code>
              </pre>
            </div>
          </div>
        ) : null}
      </SlideOverInspector>
    </div>
  );
}
