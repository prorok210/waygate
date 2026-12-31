import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  DataTable,
  EditIcon,
  EmptyState,
  Lock,
  PauseIcon,
  Pill,
  PlayIcon,
  Plus,
  RowActionButton,
  RowActionsGroup,
  StatusBadge,
  StatusWarn,
  Trash,
} from '@/common/ui';
import type { DataTableColumn, StatusVariant } from '@/common/ui';
import { useDataTableLabels, useI18n, useStatusLabel } from '@/i18n';
import { AlertRuleDetailDrawer } from './AlertRuleDetailDrawer';

export interface AlertRulesTabProps {
  rules: Schemas['AlertRuleDTO'][];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  togglingRuleId: number | null;
  clearingMuteRuleId: number | null;
  onCreateRule: () => void;
  onEditRule: (rule: Schemas['AlertRuleDTO']) => void;
  onToggleRule: (rule: Schemas['AlertRuleDTO']) => void;
  onClearRuleMute: (rule: Schemas['AlertRuleDTO']) => void;
  onDeleteRule: (rule: Schemas['AlertRuleDTO']) => void;
  canMutate?: boolean;
}

function severityVariant(severity: Schemas['AlertRuleDTO']['severity']): StatusVariant {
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
  canMutate = true,
}: AlertRulesTabProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const tableLabels = useDataTableLabels();
  const [inspectedRuleId, setInspectedRuleId] = useState<number | null>(null);
  const inspectedRule =
    inspectedRuleId !== null ? (rules.find((r) => r.id === inspectedRuleId) ?? null) : null;

  const columns: DataTableColumn<Schemas['AlertRuleDTO']>[] = [
    {
      key: 'name',
      header: t('alerts.rules.colRule'),
      renderCell: (rule) => (
        <div className="flex flex-wrap items-center gap-2">
          <span translate="no" className="type-table text-fg">
            {rule.name}
          </span>
          {rule.is_builtin ? (
            <Pill size="xs" icon={<Lock size={11} />} className="bg-accent-tint text-accent-signal">
              {t('alerts.rules.builtinBadge')}
            </Pill>
          ) : null}
        </div>
      ),
    },
    {
      key: 'condition',
      header: t('alerts.rules.colCondition'),
      renderCell: (rule) => (
        <span translate="no" className="type-mono-sm text-fg">
          {rule.metric} {rule.operator} {rule.threshold}
        </span>
      ),
    },
    {
      key: 'duration_sec',
      header: t('alerts.rules.colFor'),
      renderCell: (rule) => (
        <span className="type-mono-sm whitespace-nowrap tabular-nums text-fg-secondary">
          {rule.duration_sec}s
        </span>
      ),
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
    ...(canMutate
      ? [
          {
            key: 'actions',
            header: t('alerts.rules.colActions'),
            align: 'right' as const,
            renderCell: (rule: Schemas['AlertRuleDTO']) => (
              <RowActionsGroup>
                {rule.muted_until ? (
                  <Button
                    variant="ghost"
                    size="sm"
                    loading={clearingMuteRuleId === rule.id}
                    onClick={() => onClearRuleMute(rule)}
                  >
                    {t('alerts.rules.actionClearMute')}
                  </Button>
                ) : null}
                <RowActionButton
                  icon={<EditIcon size={14} />}
                  label={t('alerts.rules.actionEdit')}
                  onClick={() => onEditRule(rule)}
                />
                <RowActionButton
                  icon={rule.enabled ? <PauseIcon size={14} /> : <PlayIcon size={14} />}
                  label={rule.enabled ? t('alerts.rules.actionDisable') : t('alerts.rules.actionEnable')}
                  loading={togglingRuleId === rule.id}
                  onClick={() => onToggleRule(rule)}
                />
                <RowActionButton
                  tone="danger"
                  icon={<Trash size={14} />}
                  label={t('alerts.rules.actionDelete')}
                  title={
                    rule.is_builtin
                      ? t('alerts.rules.deleteBuiltinTitle')
                      : t('alerts.rules.deleteCustomTitle')
                  }
                  disabled={rule.is_builtin}
                  onClick={() => onDeleteRule(rule)}
                />
              </RowActionsGroup>
            ),
          },
        ]
      : []),
  ];

  return (
    <>
      <DataTable
        title={t('alerts.rules.tableTitle')}
        rows={rules}
        columns={columns}
        getRowKey={(rule) => rule.id}
        onRowClick={(rule) => setInspectedRuleId(rule.id)}
        selectedRowKey={inspectedRule?.id ?? null}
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
                <p translate="no" className="type-mono-sm text-fg">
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
                <Pill size="xs" icon={<Lock size={11} />} className="bg-accent-tint text-accent-signal">
                  {t('alerts.rules.builtinBadge')}
                </Pill>
              ) : null}
            </div>
            {canMutate ? (
              <div className="flex flex-wrap items-center gap-1.5 pt-1" onClick={(e) => e.stopPropagation()}>
                <Button
                  variant="ghost"
                  size="sm"
                  leftIcon={<EditIcon size={13} />}
                  onClick={() => onEditRule(rule)}
                >
                  {t('alerts.rules.actionEdit')}
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  leftIcon={rule.enabled ? <PauseIcon size={13} /> : <PlayIcon size={13} />}
                  loading={togglingRuleId === rule.id}
                  onClick={() => onToggleRule(rule)}
                >
                  {rule.enabled ? t('alerts.rules.actionDisable') : t('alerts.rules.actionEnable')}
                </Button>
                {!rule.is_builtin ? (
                  <Button
                    variant="danger-ghost"
                    size="sm"
                    leftIcon={<Trash size={13} />}
                    onClick={() => onDeleteRule(rule)}
                  >
                    {t('alerts.rules.actionDelete')}
                  </Button>
                ) : null}
              </div>
            ) : null}
          </div>
        )}
        emptyState={
          <EmptyState
            icon={<StatusWarn size={20} />}
            title={t('alerts.rules.emptyTitle')}
            description={t('alerts.rules.emptyDesc')}
            primaryAction={
              canMutate
                ? {
                    label: t('alerts.newCustomRule'),
                    onClick: onCreateRule,
                    leftIcon: <Plus size={14} />,
                  }
                : undefined
            }
          />
        }
      />

      <AlertRuleDetailDrawer
        rule={inspectedRule}
        toggling={Boolean(inspectedRule && togglingRuleId === inspectedRule.id)}
        clearingMute={Boolean(inspectedRule && clearingMuteRuleId === inspectedRule.id)}
        canMutate={canMutate}
        onClose={() => setInspectedRuleId(null)}
        onToggle={onToggleRule}
        onClearMute={onClearRuleMute}
        onEdit={(rule) => {
          setInspectedRuleId(null);
          onEditRule(rule);
        }}
      />
    </>
  );
}
