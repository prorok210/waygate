import { Link, useNavigate } from '@tanstack/react-router';
import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  CoreHaproxy,
  CoreXray,
  InlineAlertBanner,
  LiveMeterBar,
  Refresh,
  SegmentedControl,
  StatusBadge,
  StatusCrit,
  StatusMuted,
  TwoLineEntityCell,
} from '@/common/ui';
import type { LiveDotTone } from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import type { QuickFleetScope } from '../hooks/useClusterOverview';
import type { FleetNodeStatus, NodeHealthState } from '../model/fleetStatus';
import { handleCardSurfaceClick, handleCardSurfaceKeyDown } from './cardInteraction';

function resolveFleetDot(healthState: NodeHealthState): { tone: LiveDotTone; live: boolean } {
  switch (healthState) {
    case 'up':
      return { tone: 'ok', live: true };
    case 'degraded':
      return { tone: 'warn', live: true };
    case 'pending':
      return { tone: 'info', live: true };
    case 'unreachable':
      return { tone: 'crit', live: false };
    case 'disabled':
      return { tone: 'muted', live: false };
  }
}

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
  const navigate = useNavigate();

  return (
    <section
      aria-label={t('overview.liveFleetTitle')}
      className={cn(
        'waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-4',
        className,
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="type-heading text-fg">
          <Link
            to="/nodes"
            className="rounded-sm transition-colors duration-150 hover:text-accent-signal hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
          >
            {t('overview.liveFleetTitle')}
          </Link>
        </h2>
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
            const ramPct =
              metric && node.enabled && metric.mem_total_bytes > 0
                ? (metric.mem_used_bytes / metric.mem_total_bytes) * 100
                : null;
            const diskPct = metric && node.enabled ? metric.disk_used_pct : null;
            const dotSpec = resolveFleetDot(healthState);
            const isAgentOnly = coreType === 'none';
            const coreSubtitle = isAgentOnly ? t('overview.liveFleetAgentOnlyTag') : coreType;
            const displayIp =
              node.public_ipv4 ||
              node.public_ipv6 ||
              node.wg_ip ||
              node.agent_addr ||
              node.tunnel?.remote_addr ||
              '';
            const privateOverlayLabel = node.wg_ip ? `${t('nodes.header.wg0Label')} ${node.wg_ip}` : '';
            const subtitle = [
              displayIp && displayIp !== node.wg_ip ? displayIp : '',
              privateOverlayLabel,
              coreSubtitle,
            ]
              .filter(Boolean)
              .join(' · ');
            const busyKind = busyActions[node.id] ?? null;
            const isBusy = busyKind !== null;
            const isSyncing = busyKind === 'sync';
            const isRestarting = busyKind === 'restart';
            const actionError = rowErrors[node.id];
            const configModeOverride =
              !isAgentOnly && node.config_mode && node.config_mode !== 'managed' ? node.config_mode : null;
            const openNode = () => void navigate({ to: '/nodes/$id', params: { id: String(node.id) } });

            return (
              <div
                key={node.id}
                tabIndex={0}
                aria-label={node.name}
                data-testid={`fleet-node-row-${node.id}`}
                data-attention={needsAttention ? 'true' : undefined}
                onClick={(event) => handleCardSurfaceClick(event, openNode)}
                onKeyDown={(event) => handleCardSurfaceKeyDown(event, openNode)}
                className={cn(
                  'flex cursor-pointer flex-col gap-2.5 rounded-md border bg-elevated px-3 py-2.5 transition-[border-color,background-color] duration-150 ease-out hover:bg-elevated-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring',
                  needsAttention
                    ? 'border-crit/40 hover:border-crit/70'
                    : 'border-line-divider hover:border-accent-signal/55',
                  !reducedMotion && washedNodeIds.has(node.id) && 'animate-row-wash',
                )}
              >
                <TwoLineEntityCell
                  className="min-w-0 flex-1"
                  title={node.name}
                  subtitle={subtitle}
                  leadingDot={{ tone: dotSpec.tone, live: false }}
                  icon={
                    coreType === 'haproxy' ? (
                      <CoreHaproxy size={14} className="text-series-orchid" />
                    ) : isAgentOnly ? (
                      <StatusMuted size={14} className="text-fg-muted" />
                    ) : (
                      <CoreXray size={14} className="text-info" />
                    )
                  }
                  to={`/nodes/${node.id}`}
                />

                <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
                  <LiveMeterBar
                    label={t('overview.liveFleetCpuLabel')}
                    valueText={cpuPct !== null ? `${cpuPct.toFixed(1)}%` : '—'}
                    secondaryText={metric && node.enabled ? `L ${metric.load1.toFixed(2)}` : undefined}
                    percent={cpuPct}
                    tone="info"
                    autoEscalate
                    live={false}
                  />
                  <LiveMeterBar
                    label={t('overview.liveFleetRamLabel')}
                    valueText={ramPct !== null ? `${ramPct.toFixed(1)}%` : '—'}
                    percent={ramPct}
                    tone="purple"
                    autoEscalate
                    live={false}
                  />
                  <LiveMeterBar
                    label={t('overview.liveFleetDiskLabel')}
                    valueText={diskPct !== null ? `${diskPct.toFixed(1)}%` : '—'}
                    percent={diskPct}
                    tone="ok"
                    autoEscalate
                    live={false}
                  />
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-1.5">
                    {effectiveError ? (
                      <StatusBadge variant="apply_error" label={statusLabel('apply_error')} size="sm" />
                    ) : isAgentOnly ? (
                      <StatusBadge tone="muted" label={t('overview.liveFleetNotConfigured')} size="sm" />
                    ) : configModeOverride ? (
                      <StatusBadge tone="muted" label={configModeOverride} size="sm" />
                    ) : null}

                    {healthState === 'pending' ? (
                      <StatusBadge tone="info" label={t('overview.liveFleetPendingPoll')} size="sm" />
                    ) : (
                      <StatusBadge variant={healthState} label={statusLabel(healthState)} size="sm" />
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    {isAgentOnly ? (
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={(event) => {
                          event.stopPropagation();
                          void navigate({
                            to: '/nodes/$id',
                            params: { id: String(node.id) },
                            search: { tab: 'core' },
                          });
                        }}
                      >
                        {t('overview.liveFleetConfigureCore')}
                      </Button>
                    ) : (
                      <>
                        <Button
                          variant="secondary"
                          size="sm"
                          loading={isSyncing}
                          disabled={isBusy}
                          aria-label={t('overview.liveFleetSyncAria', { name: node.name })}
                          leftIcon={!isSyncing ? <Refresh size={12} /> : undefined}
                          onClick={(event) => {
                            event.stopPropagation();
                            onSyncNode(node.id);
                          }}
                        >
                          {isSyncing ? t('overview.liveFleetSyncing') : t('overview.liveFleetSync')}
                        </Button>

                        <Button
                          variant="secondary"
                          size="sm"
                          loading={isRestarting}
                          disabled={isBusy}
                          aria-label={t('overview.liveFleetRestartAria', { name: node.name })}
                          onClick={(event) => {
                            event.stopPropagation();
                            onRequestRestart(node);
                          }}
                        >
                          {isRestarting ? t('overview.liveFleetRestarting') : t('overview.liveFleetRestart')}
                        </Button>
                      </>
                    )}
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
