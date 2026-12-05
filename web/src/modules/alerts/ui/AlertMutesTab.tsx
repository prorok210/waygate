import { Link } from '@tanstack/react-router';
import type { AlertMuteDTO } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  ArrowUpRight,
  Button,
  DataTable,
  EmptyState,
  PillLabel,
  Plus,
  StatusBadge,
  StatusMuted,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';

export interface AlertMutesTabProps {
  mutes: AlertMuteDTO[];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  onCreateMute: () => void;
  onRequestUnmute: (mute: AlertMuteDTO) => void;
}

export function AlertMutesTab({
  mutes,
  loading,
  error,
  onRetry,
  onCreateMute,
  onRequestUnmute,
}: AlertMutesTabProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();

  const columns: DataTableColumn<AlertMuteDTO>[] = [
    {
      key: 'target',
      header: t('alerts.mutes.colTarget'),
      renderCell: (mute) => (
        <TwoLineEntityCell
          title={mute.rule_name || t('alerts.mutes.allRulesScope')}
          subtitle={mute.node_name || t('alerts.mutes.allNodesScope')}
          to={mute.node_id ? `/nodes/${mute.node_id}` : undefined}
        />
      ),
    },
    {
      key: 'mode',
      header: t('alerts.mutes.colMode'),
      renderCell: (mute) => (
        <StatusBadge
          variant={mute.mode === 'until_resolved' ? 'info' : 'muted'}
          label={
            mute.mode === 'until_resolved'
              ? t('alerts.mutes.modeUntilResolved')
              : t('alerts.mutes.modeDuration')
          }
          size="sm"
        />
      ),
    },
    {
      key: 'muted_until',
      header: t('alerts.mutes.colMutedUntil'),
      renderCell: (mute) => (
        <span className="type-mono-sm text-fg">
          {mute.mode === 'until_resolved'
            ? t('alerts.mutes.untilResolvedValue')
            : formatUtcTimestamp(mute.muted_until)}
        </span>
      ),
    },
    {
      key: 'reason',
      header: t('alerts.mutes.colReason'),
      renderCell: (mute) => (
        <span className="type-body text-fg-secondary">{mute.reason || t('alerts.mutes.noReason')}</span>
      ),
    },
    {
      key: 'created_by',
      header: t('alerts.mutes.colCreatedBy'),
      renderCell: (mute) => (
        <div className="flex flex-col gap-0.5">
          <span translate="no" className="type-mono-sm text-fg">
            {mute.created_by}
          </span>
          <span className="type-mono-sm text-fg-muted">{formatUtcTimestamp(mute.created_at)}</span>
        </div>
      ),
    },
    {
      key: 'actions',
      header: t('alerts.mutes.colActions'),
      align: 'right',
      renderCell: (mute) => (
        <Button variant="danger-outline" size="sm" onClick={() => onRequestUnmute(mute)}>
          {t('alerts.mutes.actionUnmuteNow')}
        </Button>
      ),
    },
  ];

  return (
    <div className="flex flex-col gap-3">
      <div
        role="status"
        className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-info/35 bg-info-tint px-3.5 py-2.5"
      >
        <span className="type-table text-fg">{t('alerts.mutes.auditNotice')}</span>
        <Link
          to="/audit"
          search={{ target_kind: 'alert_mute' }}
          className="waygate-touch-target waygate-pill inline-flex h-8 items-center gap-1 rounded-full border border-info/40 bg-elevated px-3 text-[0.75rem] leading-none font-medium text-info transition-[border-color,color] duration-150 ease-out hover:border-accent-signal hover:text-fg"
        >
          <PillLabel>{t('alerts.mutes.openAuditLog')}</PillLabel>
          <ArrowUpRight size={13} aria-hidden="true" />
        </Link>
      </div>

      <DataTable
        title={t('alerts.mutes.tableTitle')}
        rows={mutes}
        columns={columns}
        getRowKey={(mute) => mute.id}
        labels={tableLabels}
        loading={loading}
        error={error}
        onRetry={onRetry}
        renderMobileCard={(mute) => (
          <div className="flex flex-col gap-2">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0 flex-1">
                <p translate="no" className="type-table truncate text-fg">
                  {mute.rule_name || t('alerts.mutes.allRulesScope')}
                </p>
                <p className="type-mono-sm truncate text-fg-secondary">
                  {mute.node_name || t('alerts.mutes.allNodesScope')}
                </p>
              </div>
              <StatusBadge
                variant={mute.mode === 'until_resolved' ? 'info' : 'muted'}
                label={
                  mute.mode === 'until_resolved'
                    ? t('alerts.mutes.modeUntilResolved')
                    : t('alerts.mutes.modeDuration')
                }
                size="sm"
              />
            </div>
            <p className="type-mono-sm text-fg-muted">
              {mute.mode === 'until_resolved'
                ? t('alerts.mutes.untilResolvedValue')
                : formatUtcTimestamp(mute.muted_until)}
            </p>
            {mute.reason ? <p className="type-meta text-fg-secondary">{mute.reason}</p> : null}
            <div className="flex justify-end pt-1">
              <Button variant="danger-outline" size="sm" onClick={() => onRequestUnmute(mute)}>
                {t('alerts.mutes.actionUnmuteNow')}
              </Button>
            </div>
          </div>
        )}
        toolbar={
          <Button variant="secondary" size="sm" leftIcon={<Plus size={14} />} onClick={onCreateMute}>
            {t('alerts.newMute')}
          </Button>
        }
        emptyState={
          <EmptyState
            icon={<StatusMuted size={20} />}
            title={t('alerts.mutes.emptyTitle')}
            description={t('alerts.mutes.emptyDesc')}
            primaryAction={{
              label: t('alerts.newMute'),
              onClick: onCreateMute,
              leftIcon: <Plus size={14} />,
            }}
          />
        }
      />
    </div>
  );
}
