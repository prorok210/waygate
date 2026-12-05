import type { AlertRuleDTO } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { Button, DataTable, EmptyState, Lock, Plus, StatusBadge, StatusWarn } from '@/common/ui';
import type { DataTableColumn, StatusVariant } from '@/common/ui';
import { useDataTableLabels, useI18n, useStatusLabel } from '@/i18n';

export interface AlertRulesTabProps {
  rules: AlertRuleDTO[];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  togglingRuleId: number | null;
  clearingMuteRuleId: number | null;
  onCreateRule: () => void;
  onEditRule: (rule: AlertRuleDTO) => void;
  onToggleRule: (rule: AlertRuleDTO) => void;
  onClearRuleMute: (rule: AlertRuleDTO) => void;
  onDeleteRule: (rule: AlertRuleDTO) => void;
}

function severityVariant(severity: AlertRuleDTO['severity']): StatusVariant {
  return severity;
}

export function AlertRulesTab({
  rules,
  loading,
  error,
  onRetry,
  togglingRuleId,
  clearingMuteRuleId,
  onCreateRule,
  onEditRule,
  onToggleRule,
  onClearRuleMute,
  onDeleteRule,
}: AlertRulesTabProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const tableLabels = useDataTableLabels();

  const columns: DataTableColumn<AlertRuleDTO>[] = [
    {
      key: 'name',
      header: t('alerts.rules.colRule'),
      renderCell: (rule) => (
        <div className="flex flex-wrap items-center gap-2">
          <span translate="no" className="type-table text-fg">
            {rule.name}
          </span>
          {rule.is_builtin ? (
            <span className="waygate-pill inline-flex h-5 items-center gap-1 rounded-full border border-accent-signal/35 bg-violet-tint px-2 text-[0.6875rem] leading-none font-medium text-accent-signal">
              <Lock size={11} aria-hidden="true" />
              <span className="waygate-pill-label">{t('alerts.rules.builtinBadge')}</span>
            </span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'condition',
      header: t('alerts.rules.colCondition'),
      renderCell: (rule) => (
        <span translate="no" className="type-mono-sm text-fg-code">
          {rule.metric} {rule.operator} {rule.threshold}
        </span>
      ),
    },
    {
      key: 'duration_sec',
      header: t('alerts.rules.colFor'),
      align: 'right',
      renderCell: (rule) => <span className="type-mono-sm text-fg-secondary">{rule.duration_sec}s</span>,
    },
    {
      key: 'severity',
      header: t('alerts.rules.colSeverity'),
      renderCell: (rule) => (
        <StatusBadge variant={severityVariant(rule.severity)} label={statusLabel(rule.severity)} size="sm" />
      ),
    },
    {
      key: 'status',
      header: t('alerts.rules.colStatus'),
      renderCell: (rule) => (
        <div className="flex flex-wrap items-center gap-1.5">
          <StatusBadge
            variant={rule.enabled ? 'active' : 'disabled'}
            label={rule.enabled ? t('alerts.rules.statusEnabled') : t('alerts.rules.statusDisabled')}
            size="sm"
          />
          {rule.muted_until ? (
            <StatusBadge
              variant="muted"
              label={t('alerts.rules.mutedBadge', { time: formatUtcTimestamp(rule.muted_until) })}
              size="sm"
            />
          ) : null}
        </div>
      ),
    },
    {
      key: 'actions',
      header: t('alerts.rules.colActions'),
      align: 'right',
      renderCell: (rule) => (
        <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
          <Button variant="secondary" size="sm" onClick={() => onEditRule(rule)}>
            {t('alerts.rules.actionEdit')}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            loading={togglingRuleId === rule.id}
            onClick={() => onToggleRule(rule)}
          >
            {rule.enabled ? t('alerts.rules.actionDisable') : t('alerts.rules.actionEnable')}
          </Button>
          {rule.muted_until ? (
            <Button
              variant="secondary"
              size="sm"
              loading={clearingMuteRuleId === rule.id}
              onClick={() => onClearRuleMute(rule)}
            >
              {t('alerts.rules.actionClearMute')}
            </Button>
          ) : null}
          <Button
            variant="danger-outline"
            size="sm"
            disabled={rule.is_builtin}
            title={
              rule.is_builtin ? t('alerts.rules.deleteBuiltinTitle') : t('alerts.rules.deleteCustomTitle')
            }
            onClick={() => onDeleteRule(rule)}
          >
            {t('alerts.rules.actionDelete')}
          </Button>
        </div>
      ),
    },
  ];

  return (
    <DataTable
      title={t('alerts.rules.tableTitle')}
      rows={rules}
      columns={columns}
      getRowKey={(rule) => rule.id}
      labels={tableLabels}
      loading={loading}
      error={error}
      onRetry={onRetry}
      renderMobileCard={(rule) => (
        <div className="flex flex-col gap-2">
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0 flex-1">
              <p translate="no" className="type-table truncate text-fg">
                {rule.name}
              </p>
              <p translate="no" className="type-mono-sm text-fg-code">
                {rule.metric} {rule.operator} {rule.threshold} · {rule.duration_sec}s
              </p>
            </div>
            <StatusBadge
              variant={severityVariant(rule.severity)}
              label={statusLabel(rule.severity)}
              size="sm"
            />
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <StatusBadge
              variant={rule.enabled ? 'active' : 'disabled'}
              label={rule.enabled ? t('alerts.rules.statusEnabled') : t('alerts.rules.statusDisabled')}
              size="sm"
            />
            {rule.is_builtin ? (
              <span className="inline-flex items-center gap-1 rounded-full border border-accent-signal/35 bg-violet-tint px-2 py-0.5 text-[0.6875rem] font-medium text-accent-signal">
                <Lock size={11} aria-hidden="true" />
                <span>{t('alerts.rules.builtinBadge')}</span>
              </span>
            ) : null}
          </div>
          <div className="flex flex-wrap items-center gap-1.5 pt-1">
            <Button variant="secondary" size="sm" onClick={() => onEditRule(rule)}>
              {t('alerts.rules.actionEdit')}
            </Button>
            <Button
              variant="secondary"
              size="sm"
              loading={togglingRuleId === rule.id}
              onClick={() => onToggleRule(rule)}
            >
              {rule.enabled ? t('alerts.rules.actionDisable') : t('alerts.rules.actionEnable')}
            </Button>
            {!rule.is_builtin ? (
              <Button variant="danger-outline" size="sm" onClick={() => onDeleteRule(rule)}>
                {t('alerts.rules.actionDelete')}
              </Button>
            ) : null}
          </div>
        </div>
      )}
      toolbar={
        <Button variant="secondary" size="sm" leftIcon={<Plus size={14} />} onClick={onCreateRule}>
          {t('alerts.newCustomRule')}
        </Button>
      }
      emptyState={
        <EmptyState
          icon={<StatusWarn size={20} />}
          title={t('alerts.rules.emptyTitle')}
          description={t('alerts.rules.emptyDesc')}
          primaryAction={{
            label: t('alerts.newCustomRule'),
            onClick: onCreateRule,
            leftIcon: <Plus size={14} />,
          }}
        />
      }
    />
  );
}
