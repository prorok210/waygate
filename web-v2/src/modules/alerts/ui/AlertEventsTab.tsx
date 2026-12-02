import { Link } from 'react-router-dom';
import type {
  AlertEventDTO,
  AlertEventSource,
  AlertEventState,
  AlertMuteDTO,
  AlertRuleDTO,
  NodeDTO,
} from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  ArrowUpRight,
  Button,
  DataTable,
  EmptyState,
  Select,
  StatusBadge,
  StatusOk,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn, StatusVariant } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { EVENT_LIMIT_OPTIONS } from '../model/alertMetadata';
import type { AlertEventLimit } from '../model/alertMetadata';
import { findMatchingMute, formatMuteUntilShort } from '../model/alertMutes';

export interface AlertEventsTabProps {
  events: AlertEventDTO[];
  activeMutes: readonly AlertMuteDTO[];
  nodes: readonly NodeDTO[];
  rules: readonly AlertRuleDTO[];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  stateFilter: 'all' | AlertEventState;
  sourceFilter: 'all' | AlertEventSource;
  nodeFilter: string;
  ruleFilter: string;
  eventLimit: AlertEventLimit;
  onStateFilterChange: (next: 'all' | AlertEventState) => void;
  onSourceFilterChange: (next: 'all' | AlertEventSource) => void;
  onNodeFilterChange: (next: string) => void;
  onRuleFilterChange: (next: string) => void;
  onLimitChange: (next: AlertEventLimit) => void;
  onClearFilters: () => void;
  onInspectEvent: (ev: AlertEventDTO) => void;
  onMuteEvent: (ev: AlertEventDTO) => void;
}

function severityVariant(severity: AlertEventDTO['severity']): StatusVariant {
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
  sourceFilter,
  nodeFilter,
  ruleFilter,
  eventLimit,
  onStateFilterChange,
  onSourceFilterChange,
  onNodeFilterChange,
  onRuleFilterChange,
  onLimitChange,
  onClearFilters,
  onInspectEvent,
  onMuteEvent,
}: AlertEventsTabProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();

  const isFiltered =
    stateFilter !== 'all' || sourceFilter !== 'all' || nodeFilter !== '' || ruleFilter !== '';

  const getMutedLabel = (ev: AlertEventDTO): string | null => {
    if (ev.state !== 'firing') return null;
    const match = findMatchingMute(ev, activeMutes);
    if (!match) return null;
    const untilShort = formatMuteUntilShort(match);
    return untilShort
      ? t('alerts.events.mutedUntil', { time: untilShort })
      : t('alerts.events.mutedUntilResolved');
  };

  const getSeverityLabel = (severity: AlertEventDTO['severity']): string => {
    if (severity === 'critical') return t('alerts.events.severityCritical');
    if (severity === 'warning') return t('alerts.events.severityWarning');
    return t('alerts.events.severityInfo');
  };

  const columns: DataTableColumn<AlertEventDTO>[] = [
    {
      key: 'fired_at',
      header: t('alerts.events.colFiredAt'),
      renderCell: (ev) => (
        <div className="flex flex-col gap-0.5">
          <span className="type-mono-sm text-fg">{formatUtcTimestamp(ev.fired_at)}</span>
          {ev.resolved_at ? (
            <span className="type-mono-sm text-ok">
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
            to={ev.node_id ? `/nodes/${ev.node_id}` : undefined}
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
      align: 'right',
      renderCell: (ev) => <span className="type-mono-sm text-fg">{ev.value}</span>,
    },
    {
      key: 'actions',
      header: t('alerts.events.colActions'),
      align: 'right',
      renderCell: (ev) => {
        const mutedLabel = getMutedLabel(ev);
        return (
          <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
            {ev.state === 'firing' ? (
              mutedLabel ? (
                <StatusBadge variant="muted" size="sm" label={mutedLabel} />
              ) : (
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={(e) => {
                    e.stopPropagation();
                    onMuteEvent(ev);
                  }}
                >
                  {t('alerts.events.actionMute')}
                </Button>
              )
            ) : null}
            {ev.node_id ? (
              <Link
                to={`/nodes/${ev.node_id}`}
                onClick={(e) => e.stopPropagation()}
                className="waygate-touch-target inline-flex h-8 items-center gap-1 rounded-full border border-line-control bg-elevated px-3 text-[0.75rem] font-medium text-fg-secondary transition-[border-color,color] duration-150 ease-out hover:border-accent-signal hover:text-fg"
              >
                <span>{t('alerts.events.actionInspectNode')}</span>
                <ArrowUpRight size={12} aria-hidden="true" />
              </Link>
            ) : null}
            <Button
              variant="secondary"
              size="sm"
              onClick={(e) => {
                e.stopPropagation();
                onInspectEvent(ev);
              }}
            >
              {t('alerts.events.actionDetails')}
            </Button>
          </div>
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
                <p translate="no" className="type-table truncate text-fg">
                  {title}
                </p>
                <p className="type-mono-sm truncate text-fg-secondary">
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
                  ) : (
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={(e) => {
                        e.stopPropagation();
                        onMuteEvent(ev);
                      }}
                    >
                      {t('alerts.events.actionMute')}
                    </Button>
                  )
                ) : null}
                <Button
                  variant="secondary"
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
        <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
          <Select
            id="events-state-filter"
            aria-label={t('alerts.events.filterStateLabel')}
            value={stateFilter}
            onChange={(e) => onStateFilterChange(e.target.value as 'all' | AlertEventState)}
            className="min-h-11 w-full sm:min-h-9 sm:w-auto sm:min-w-[125px]"
          >
            <option value="all">{t('alerts.events.filterStateAll')}</option>
            <option value="firing">{t('alerts.events.stateFiring')}</option>
            <option value="resolved">{t('alerts.events.stateResolved')}</option>
          </Select>

          <Select
            id="events-source-filter"
            aria-label={t('alerts.events.filterSourceLabel')}
            value={sourceFilter}
            onChange={(e) => onSourceFilterChange(e.target.value as 'all' | AlertEventSource)}
            className="min-h-11 w-full sm:min-h-9 sm:w-auto sm:min-w-[130px]"
          >
            <option value="all">{t('alerts.events.filterSourceAll')}</option>
            <option value="rule">{t('alerts.events.filterSourceRule')}</option>
            <option value="webhook">{t('alerts.events.filterSourceWebhook')}</option>
          </Select>

          <Select
            id="events-node-filter"
            aria-label={t('alerts.events.filterNodeLabel')}
            value={nodeFilter}
            onChange={(e) => onNodeFilterChange(e.target.value)}
            className="min-h-11 w-full sm:min-h-9 sm:w-auto sm:min-w-[140px]"
          >
            <option value="">{t('alerts.events.filterNodeAll')}</option>
            {nodes.map((node) => (
              <option key={node.id} value={String(node.id)}>
                {node.name}
              </option>
            ))}
          </Select>

          <Select
            id="events-rule-filter"
            aria-label={t('alerts.events.filterRuleLabel')}
            value={ruleFilter}
            onChange={(e) => onRuleFilterChange(e.target.value)}
            className="min-h-11 w-full sm:min-h-9 sm:w-auto sm:min-w-[150px]"
          >
            <option value="">{t('alerts.events.filterRuleAll')}</option>
            {rules.map((rule) => (
              <option key={rule.id} value={String(rule.id)}>
                {rule.name}
              </option>
            ))}
          </Select>

          <Select
            id="events-limit-select"
            aria-label={t('alerts.events.filterLimitLabel')}
            value={String(eventLimit)}
            onChange={(e) => onLimitChange(Number.parseInt(e.target.value, 10) as AlertEventLimit)}
            className="min-h-11 w-full sm:min-h-9 sm:w-auto sm:min-w-[125px]"
          >
            {EVENT_LIMIT_OPTIONS.map((cap) => (
              <option key={cap} value={String(cap)}>
                {t('alerts.events.filterLimitOption', { cap })}
              </option>
            ))}
          </Select>
        </div>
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
        label: t('alerts.events.paginationLabel'),
      }}
    />
  );
}
