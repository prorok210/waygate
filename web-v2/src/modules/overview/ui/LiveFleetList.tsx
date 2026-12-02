import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  BentoDrillButton,
  Button,
  CoreHaproxy,
  CoreXray,
  InlineAlertBanner,
  Refresh,
  SegmentedControl,
  StatusBadge,
  StatusCrit,
  TwoLineEntityCell,
} from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import type { QuickFleetScope } from '../hooks/useClusterOverview';
import type { FleetNodeStatus } from '../model/fleetStatus';

export interface LiveFleetListProps {
  rows: readonly FleetNodeStatus[];
  totalNodesCount: number;
  enabledNodesCount: number;
  scope: QuickFleetScope;
  onScopeChange: (scope: QuickFleetScope) => void;
  washedNodeIds: ReadonlySet<number>;
  reducedMotion: boolean;
  busyActions: Readonly<Record<number, 'sync' | 'restart'>>;
  rowErrors: Readonly<Record<number, string>>;
  onSyncNode: (nodeId: number) => void;
  onRequestRestart: (node: NodeDTO) => void;
  className?: string;
}

export function LiveFleetList({
  rows,
  totalNodesCount,
  enabledNodesCount,
  scope,
  onScopeChange,
  washedNodeIds,
  reducedMotion,
  busyActions,
  rowErrors,
  onSyncNode,
  onRequestRestart,
  className,
}: LiveFleetListProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();

  return (
    <section
      aria-label={t('overview.liveFleetTitle')}
      className={cn(
        'waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-4',
        className,
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2.5">
          <h2 className="type-heading text-fg">{t('overview.liveFleetTitle')}</h2>
          <SegmentedControl
            aria-label={t('overview.liveFleetScopeLabel')}
            value={scope}
            onValueChange={onScopeChange}
            size="sm"
            options={[
              { value: 'all', label: t('overview.liveFleetAll', { count: totalNodesCount }) },
              { value: 'enabled', label: t('overview.liveFleetEnabled', { count: enabledNodesCount }) },
            ]}
          />
        </div>
        <BentoDrillButton to="/nodes" aria-label={t('overview.drillNodes')} />
      </div>

      {rows.length === 0 ? (
        <div className="flex min-h-[120px] flex-col items-center justify-center gap-2 rounded-md border border-line-divider bg-input p-4 text-center">
          <p className="type-table text-fg-secondary">
            {totalNodesCount === 0 ? t('overview.emptyClusterTitle') : t('overview.liveFleetEmptyFiltered')}
          </p>
          {scope !== 'all' ? (
            <Button variant="secondary" size="sm" onClick={() => onScopeChange('all')}>
              {t('overview.liveFleetResetScope')}
            </Button>
          ) : null}
        </div>
      ) : (
        <div className="flex flex-col gap-2">
          {rows.map((row) => {
            const { node, metric, coreType, healthState, needsAttention, effectiveError } = row;
            const cpuPct = metric && node.enabled ? metric.cpu_pct : null;
            const cpuTone = cpuPct === null ? 'teal' : cpuPct >= 90 ? 'crit' : cpuPct >= 75 ? 'warn' : 'teal';
            const displayIp = node.public_ipv4 || node.public_ipv6 || node.wg_ip || node.agent_addr;
            const subtitle = node.wg_ip
              ? `${displayIp} · wg0 ${node.wg_ip} · ${coreType}`
              : `${displayIp} · ${coreType}`;
            const busyKind = busyActions[node.id] ?? null;
            const isBusy = busyKind !== null;
            const isSyncing = busyKind === 'sync';
            const isRestarting = busyKind === 'restart';
            const actionError = rowErrors[node.id];
            const configMode = node.config_mode ?? 'managed';

            return (
              <div
                key={node.id}
                data-testid={`fleet-node-row-${node.id}`}
                data-attention={needsAttention ? 'true' : undefined}
                className={cn(
                  'flex flex-col gap-2 rounded-md border bg-elevated px-3 py-2.5',
                  needsAttention ? 'border-crit/40' : 'border-line-divider',
                  !reducedMotion && washedNodeIds.has(node.id) && 'animate-row-wash',
                )}
              >
                <div className="flex items-start justify-between gap-2">
                  <TwoLineEntityCell
                    className="min-w-0 flex-1"
                    title={node.name}
                    subtitle={subtitle}
                    icon={
                      coreType === 'haproxy' ? (
                        <CoreHaproxy size={14} className="text-series-orchid" />
                      ) : (
                        <CoreXray size={14} className="text-series-teal" />
                      )
                    }
                    to={`/nodes/${node.id}`}
                    meter={{
                      label: t('overview.liveFleetCpuLabel'),
                      percent: cpuPct,
                      tone: cpuTone,
                    }}
                  />
                  <BentoDrillButton
                    to={`/nodes/${node.id}`}
                    aria-label={t('overview.liveFleetInspectAria', { name: node.name })}
                    className="shrink-0"
                  />
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-1.5">
                    {effectiveError ? (
                      <StatusBadge variant="apply_error" label={statusLabel('apply_error')} size="sm" />
                    ) : (
                      <StatusBadge
                        tone={configMode === 'managed' ? 'violet' : 'muted'}
                        label={configMode}
                        size="sm"
                      />
                    )}

                    {healthState === 'pending' ? (
                      <StatusBadge tone="info" label={t('overview.liveFleetPendingPoll')} size="sm" />
                    ) : (
                      <StatusBadge variant={healthState} label={statusLabel(healthState)} size="sm" />
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    <Button
                      variant="secondary"
                      size="sm"
                      loading={isSyncing}
                      disabled={isBusy}
                      aria-label={t('overview.liveFleetSyncAria', { name: node.name })}
                      leftIcon={!isSyncing ? <Refresh size={12} /> : undefined}
                      onClick={() => onSyncNode(node.id)}
                    >
                      {isSyncing ? t('overview.liveFleetSyncing') : t('overview.liveFleetSync')}
                    </Button>

                    <Button
                      variant="secondary"
                      size="sm"
                      loading={isRestarting}
                      disabled={isBusy}
                      aria-label={t('overview.liveFleetRestartAria', { name: node.name })}
                      onClick={() => onRequestRestart(node)}
                    >
                      {isRestarting ? t('overview.liveFleetRestarting') : t('overview.liveFleetRestart')}
                    </Button>
                  </div>
                </div>

                {effectiveError ? (
                  <div
                    role="alert"
                    data-testid={`node-error-box-${node.id}`}
                    className="flex items-start gap-2 rounded-sm border border-crit/40 bg-crit-tint px-3 py-2 text-crit"
                  >
                    <StatusCrit size={14} className="mt-0.5 shrink-0" />
                    <span translate="no" className="type-mono-sm min-w-0 break-words">
                      {effectiveError}
                    </span>
                  </div>
                ) : null}

                {actionError ? (
                  <InlineAlertBanner
                    severity="error"
                    code={t('overview.liveFleetActionErrorCode')}
                    message={actionError}
                  />
                ) : null}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}
