import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  DataTable,
  EmptyState,
  NavNodes,
  RowActionsGroup,
  StatusBadge,
  StatusOk,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn, StatusVariant } from '@/common/ui';
import { useDataTableLabels, useI18n, usePlural } from '@/i18n';
import type { AlertEventLimit } from '../model/alertMetadata';
import { findMatchingMute, formatMuteUntilShort } from '../model/alertMutes';
import { AlertEventsToolbar } from './AlertEventsToolbar';

export interface AlertEventsTabProps {
  events: Schemas['AlertEventDTO'][];
  activeMutes: readonly Schemas['AlertMuteDTO'][];
  nodes: readonly Schemas['NodeDTO'][];
  rules: readonly Schemas['AlertRuleDTO'][];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  stateFilter: 'all' | Schemas['AlertEventState'];
  severityFilter: 'all' | Schemas['AlertSeverity'];
  sourceFilter: 'all' | Schemas['AlertEventSource'];
  nodeFilter: string;
  ruleFilter: string;
  search: string;
  eventLimit: AlertEventLimit;
  onStateFilterChange: (next: 'all' | Schemas['AlertEventState']) => void;
  onSeverityFilterChange: (next: 'all' | Schemas['AlertSeverity']) => void;
  onSourceFilterChange: (next: 'all' | Schemas['AlertEventSource']) => void;
  onNodeFilterChange: (next: string) => void;
  onRuleFilterChange: (next: string) => void;
  onSearchChange: (next: string) => void;
  onLimitChange: (next: AlertEventLimit) => void;
  onClearFilters: () => void;
  onInspectEvent: (ev: Schemas['AlertEventDTO']) => void;
  onMuteEvent: (ev: Schemas['AlertEventDTO']) => void;
  canMutate?: boolean;
}

function severityVariant(severity: Schemas['AlertEventDTO']['severity']): StatusVariant {
  return severity;
}

export function AlertEventsTab({
  events,
  activeMutes,
  nodes,
  rules,
  loading,
  error,
  onRetry,
  stateFilter,
  severityFilter,
  sourceFilter,
  nodeFilter,
  ruleFilter,
  search,
  eventLimit,
  onStateFilterChange,
  onSeverityFilterChange,
  onSourceFilterChange,
  onNodeFilterChange,
  onRuleFilterChange,
  onSearchChange,
  onLimitChange,
  onClearFilters,
  onInspectEvent,
  onMuteEvent,
  canMutate = true,
}: AlertEventsTabProps) {
  const { t } = useI18n();
  const plural = usePlural();
  const tableLabels = useDataTableLabels();

  const isFiltered =
    stateFilter !== 'all' ||
    severityFilter !== 'all' ||
    sourceFilter !== 'all' ||
    nodeFilter !== '' ||
    ruleFilter !== '' ||
    search.trim() !== '';

  const getMutedLabel = (ev: Schemas['AlertEventDTO']): string | null => {
    if (ev.state !== 'firing') return null;
    const match = findMatchingMute(ev, activeMutes);
    if (!match) return null;
    const untilShort = formatMuteUntilShort(match);
    return untilShort
      ? t('alerts.events.mutedUntil', { time: untilShort })
      : t('alerts.events.mutedUntilResolved');
  };

  const getSeverityLabel = (severity: Schemas['AlertEventDTO']['severity']): string => {
    if (severity === 'critical') return t('alerts.events.severityCritical');
    if (severity === 'warning') return t('alerts.events.severityWarning');
    return t('alerts.events.severityInfo');
  };

  const columns: DataTableColumn<Schemas['AlertEventDTO']>[] = [
    {
      key: 'fired_at',
      header: t('alerts.events.colFiredAt'),
      renderCell: (ev) => (
        <div className="flex flex-col gap-0.5">
          <span className="type-mono-sm whitespace-nowrap text-fg">{formatUtcTimestamp(ev.fired_at)}</span>
          {ev.resolved_at ? (
            <span className="type-mono-sm whitespace-nowrap text-ok">
              {t('alerts.events.resolvedAt', { time: formatUtcTimestamp(ev.resolved_at) })}
            </span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'rule',
      header: t('alerts.events.colRuleMessage'),
      renderCell: (ev) => (
        <div
          onClick={(e) => {
            if ((e.target as HTMLElement).closest('a,button,input,select,textarea')) {
              e.stopPropagation();
            }
          }}
        >
          <TwoLineEntityCell
            title={
              ev.rule_name ||
              (ev.source === 'webhook'
                ? t('alerts.events.webhookEventFallback')
                : t('alerts.events.eventFallback', { id: ev.id }))
            }
            subtitle={ev.node_name ? `${ev.node_name} · ${ev.message}` : ev.message}
            subtitleMono={false}
            to={ev.node_id ? `/nodes/${ev.node_id}` : undefined}
            className="max-w-[200px] xl:max-w-[240px]"
          />
        </div>
      ),
    },
    {
      key: 'severity',
      header: t('alerts.events.colSeverity'),
      renderCell: (ev) => (
        <StatusBadge variant={severityVariant(ev.severity)} label={getSeverityLabel(ev.severity)} size="sm" />
      ),
    },
    {
      key: 'state',
      header: t('alerts.events.colState'),
      renderCell: (ev) => {
        const mutedLabel = getMutedLabel(ev);
        return (
          <StatusBadge
            variant={
              ev.state === 'firing' ? (mutedLabel ? 'muted' : severityVariant(ev.severity)) : 'resolved'
            }
            label={
              ev.state === 'firing'
                ? mutedLabel
                  ? t('alerts.events.stateMuted')
                  : t('alerts.events.stateFiring')
                : t('alerts.events.stateResolved')
            }
            size="sm"
          />
        );
      },
    },
    {
      key: 'value',
      header: t('alerts.events.colValue'),
      renderCell: (ev) => (
        <span className="type-mono-sm whitespace-nowrap tabular-nums text-fg">{ev.value}</span>
      ),
    },
    {
      key: 'actions',
      header: t('alerts.events.colActions'),
      align: 'right',
      stickyLast: true,
      className: 'w-[1%] whitespace-nowrap pl-2 last:pr-3',
      renderCell: (ev) => {
        const mutedLabel = getMutedLabel(ev);
        return (
          <RowActionsGroup className="gap-1.5">
            {ev.state === 'firing' ? (
              mutedLabel ? (
                <StatusBadge variant="muted" size="sm" label={mutedLabel} />
              ) : canMutate ? (
                <Button
                  variant="ghost"
                  size="sm"
                  className="whitespace-nowrap"
                  onClick={() => onMuteEvent(ev)}
                >
                  {t('alerts.events.actionMute')}
                </Button>
              ) : null
            ) : null}
            <Button
              variant="ghost"
              size="sm"
              className="whitespace-nowrap"
              onClick={() => onInspectEvent(ev)}
            >
              {t('alerts.events.actionDetails')}
            </Button>
            {ev.node_id ? (
              <Link
                to="/nodes/$id"
                params={{ id: String(ev.node_id) }}
                aria-label={t('alerts.events.actionInspectNode')}
                title={t('alerts.events.actionInspectNode')}
                className="waygate-touch-target grid size-9 shrink-0 place-items-center rounded-md border border-line-hairline bg-elevated/75 text-fg-secondary transition-[background-color,border-color,color] duration-150 ease-out hover:border-line-rim hover:bg-elevated-hover hover:text-fg md:size-7"
              >
                <NavNodes size={14} aria-hidden="true" />
              </Link>
            ) : null}
          </RowActionsGroup>
        );
      },
    },
  ];

  return (
    <DataTable
      title={t('alerts.events.tableTitle')}
      rows={events}
      columns={columns}
      getRowKey={(ev) => ev.id}
      labels={tableLabels}
      loading={loading}
      error={error}
      onRetry={onRetry}
      isFiltered={isFiltered}
      onRowClick={onInspectEvent}
      renderMobileCard={(ev) => {
        const mutedLabel = getMutedLabel(ev);
        const title =
          ev.rule_name ||
          (ev.source === 'webhook'
            ? t('alerts.events.webhookEventFallback')
            : t('alerts.events.eventFallback', { id: ev.id }));
        return (
          <div className="flex flex-col gap-2">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0 flex-1">
                <p translate="no" title={title} className="type-table truncate text-fg">
                  {title}
                </p>
                <p
                  title={`${ev.node_name ? `${ev.node_name} · ` : ''}${formatUtcTimestamp(ev.fired_at)}`}
                  className="type-mono-sm truncate text-fg-secondary"
                >
                  {ev.node_name ? `${ev.node_name} · ` : ''}
                  {formatUtcTimestamp(ev.fired_at)}
                </p>
              </div>
              <StatusBadge
                variant={
                  ev.state === 'firing' ? (mutedLabel ? 'muted' : severityVariant(ev.severity)) : 'resolved'
                }
                label={
                  ev.state === 'firing'
                    ? mutedLabel
                      ? t('alerts.events.stateMuted')
                      : t('alerts.events.stateFiring')
                    : t('alerts.events.stateResolved')
                }
                size="sm"
              />
            </div>
            <p className="type-meta line-clamp-2 text-fg-secondary">{ev.message}</p>
            <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
              <StatusBadge
                variant={severityVariant(ev.severity)}
                label={getSeverityLabel(ev.severity)}
                size="sm"
              />
              <div className="flex flex-wrap items-center gap-1.5">
                {ev.state === 'firing' ? (
                  mutedLabel ? (
                    <StatusBadge variant="muted" size="sm" label={mutedLabel} />
                  ) : canMutate ? (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={(e) => {
                        e.stopPropagation();
                        onMuteEvent(ev);
                      }}
                    >
                      {t('alerts.events.actionMute')}
                    </Button>
                  ) : null
                ) : null}
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={(e) => {
                    e.stopPropagation();
                    onInspectEvent(ev);
                  }}
                >
                  {t('alerts.events.actionDetails')}
                </Button>
              </div>
            </div>
          </div>
        );
      }}
      toolbar={
        <AlertEventsToolbar
          nodes={nodes}
          rules={rules}
          stateFilter={stateFilter}
          severityFilter={severityFilter}
          sourceFilter={sourceFilter}
          nodeFilter={nodeFilter}
          ruleFilter={ruleFilter}
          search={search}
          eventLimit={eventLimit}
          onStateFilterChange={onStateFilterChange}
          onSeverityFilterChange={onSeverityFilterChange}
          onSourceFilterChange={onSourceFilterChange}
          onNodeFilterChange={onNodeFilterChange}
          onRuleFilterChange={onRuleFilterChange}
          onSearchChange={onSearchChange}
          onLimitChange={onLimitChange}
        />
      }
      emptyState={
        <EmptyState
          icon={<StatusOk size={20} />}
          title={t('alerts.events.emptyTitle')}
          description={t('alerts.events.emptyDesc')}
        />
      }
      filteredEmptyState={
        <EmptyState
          icon={<StatusOk size={20} />}
          title={t('alerts.events.filteredEmptyTitle')}
          description={t('alerts.events.filteredEmptyDesc')}
          primaryAction={{ label: t('alerts.events.clearFilters'), onClick: onClearFilters }}
        />
      }
      pagination={{
        mode: 'window-cap',
        showingCount: events.length,
        cap: eventLimit,
        label: plural(events.length, {
          one: t('alerts.events.paginationLabelOne'),
          few: t('alerts.events.paginationLabelFew'),
          many: t('alerts.events.paginationLabel'),
          other: t('alerts.events.paginationLabel'),
        }),
      }}
    />
  );
}
