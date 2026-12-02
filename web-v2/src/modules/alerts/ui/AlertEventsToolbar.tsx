import type { AlertEventSource, AlertEventState, AlertRuleDTO, AlertSeverity, NodeDTO } from '@/api/types';
import { Button, Select, TextInput } from '@/common/ui';
import type { SelectOption } from '@/common/ui';
import { useI18n } from '@/i18n';
import { EVENT_LIMIT_OPTIONS } from '../model/alertMetadata';
import type { AlertEventLimit } from '../model/alertMetadata';

export interface AlertEventsToolbarProps {
  nodes: readonly NodeDTO[];
  rules: readonly AlertRuleDTO[];
  stateFilter: 'all' | AlertEventState;
  severityFilter: 'all' | AlertSeverity;
  sourceFilter: 'all' | AlertEventSource;
  nodeFilter: string;
  ruleFilter: string;
  search: string;
  eventLimit: AlertEventLimit;
  isFiltered: boolean;
  onStateFilterChange: (next: 'all' | AlertEventState) => void;
  onSeverityFilterChange: (next: 'all' | AlertSeverity) => void;
  onSourceFilterChange: (next: 'all' | AlertEventSource) => void;
  onNodeFilterChange: (next: string) => void;
  onRuleFilterChange: (next: string) => void;
  onSearchChange: (next: string) => void;
  onLimitChange: (next: AlertEventLimit) => void;
  onClearFilters: () => void;
}

export function AlertEventsToolbar({
  nodes,
  rules,
  stateFilter,
  severityFilter,
  sourceFilter,
  nodeFilter,
  ruleFilter,
  search,
  eventLimit,
  isFiltered,
  onStateFilterChange,
  onSeverityFilterChange,
  onSourceFilterChange,
  onNodeFilterChange,
  onRuleFilterChange,
  onSearchChange,
  onLimitChange,
  onClearFilters,
}: AlertEventsToolbarProps) {
  const { t } = useI18n();

  const stateOptions: SelectOption[] = [
    { value: 'all', label: t('alerts.events.filterStateAll') },
    { value: 'firing', label: t('alerts.events.stateFiring') },
    { value: 'resolved', label: t('alerts.events.stateResolved') },
  ];

  const severityOptions: SelectOption[] = [
    { value: 'all', label: t('alerts.events.filterSeverityAll') },
    { value: 'critical', label: t('alerts.events.severityCritical') },
    { value: 'warning', label: t('alerts.events.severityWarning') },
    { value: 'info', label: t('alerts.events.severityInfo') },
  ];

  const sourceOptions: SelectOption[] = [
    { value: 'all', label: t('alerts.events.filterSourceAll') },
    { value: 'rule', label: t('alerts.events.filterSourceRule') },
    { value: 'webhook', label: t('alerts.events.filterSourceWebhook') },
  ];

  const nodeOptions: SelectOption[] = [
    { value: '', label: t('alerts.events.filterNodeAll') },
    ...nodes.map((node) => ({ value: String(node.id), label: node.name })),
  ];

  const ruleOptions: SelectOption[] = [
    { value: '', label: t('alerts.events.filterRuleAll') },
    ...rules.map((rule) => ({ value: String(rule.id), label: rule.name })),
  ];

  const limitOptions: SelectOption[] = EVENT_LIMIT_OPTIONS.map((cap) => ({
    value: String(cap),
    label: t('alerts.events.filterLimitOption', { cap }),
  }));

  return (
    <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
      <TextInput
        aria-label={t('alerts.events.searchLabel')}
        placeholder={t('alerts.events.searchPlaceholder')}
        value={search}
        onChange={(e) => onSearchChange(e.target.value)}
        className="h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-48"
      />

      <Select
        id="events-state-filter"
        size="sm"
        aria-label={t('alerts.events.filterStateLabel')}
        value={stateFilter}
        options={stateOptions}
        onValueChange={(next) => onStateFilterChange(next as 'all' | AlertEventState)}
        className="w-full sm:w-auto sm:min-w-[125px]"
      />

      <Select
        id="events-severity-filter"
        size="sm"
        aria-label={t('alerts.events.filterSeverityLabel')}
        value={severityFilter}
        options={severityOptions}
        onValueChange={(next) => onSeverityFilterChange(next as 'all' | AlertSeverity)}
        className="w-full sm:w-auto sm:min-w-[130px]"
      />

      <Select
        id="events-source-filter"
        size="sm"
        aria-label={t('alerts.events.filterSourceLabel')}
        value={sourceFilter}
        options={sourceOptions}
        onValueChange={(next) => onSourceFilterChange(next as 'all' | AlertEventSource)}
        className="w-full sm:w-auto sm:min-w-[125px]"
      />

      <Select
        id="events-node-filter"
        size="sm"
        aria-label={t('alerts.events.filterNodeLabel')}
        value={nodeFilter}
        options={nodeOptions}
        onValueChange={onNodeFilterChange}
        className="w-full sm:w-auto sm:min-w-[135px]"
      />

      <Select
        id="events-rule-filter"
        size="sm"
        aria-label={t('alerts.events.filterRuleLabel')}
        value={ruleFilter}
        options={ruleOptions}
        onValueChange={onRuleFilterChange}
        className="w-full sm:w-auto sm:min-w-[140px]"
      />

      <Select
        id="events-limit-select"
        size="sm"
        aria-label={t('alerts.events.filterLimitLabel')}
        value={String(eventLimit)}
        options={limitOptions}
        onValueChange={(next) => onLimitChange(Number.parseInt(next, 10) as AlertEventLimit)}
        className="w-full sm:w-auto sm:min-w-[120px]"
      />

      {isFiltered ? (
        <Button variant="ghost" size="sm" onClick={onClearFilters}>
          {t('common.reset')}
        </Button>
      ) : null}
    </div>
  );
}
