import { Link, useNavigate } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  CoreHaproxy,
  CoreSingbox,
  CoreXray,
  InlineAlertBanner,
  LiveDot,
  LiveMeterBar,
  Refresh,
  Rollback,
  SegmentedControl,
  StatusBadge,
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
      return { tone: 'warn', live: false };
    case 'pending':
      return { tone: 'info', live: false };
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
  onRequestRestart: (node: Schemas['NodeDTO']) => void;
  canMutate?: boolean;
  error?: string | null;
  onRetry?: () => void;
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
  canMutate = true,
  error,
  onRetry,
  className,
}: LiveFleetListProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const navigate = useNavigate();

  return (
    <section
      aria-label={t('overview.liveFleetTitle')}
      className={cn(
        'waygate-card flex flex-col justify-between overflow-hidden rounded-lg border border-line-hairline bg-surface',
        className,
      )}
    >
      <div className="flex flex-col">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-line-divider px-4 py-3">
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

        {error && rows.length === 0 ? (
          <div className="p-4">
            <InlineAlertBanner
              severity="error"
              code={t('overview.fetchErrorCode')}
              message={error}
              action={onRetry ? { label: t('overview.retry'), onClick: onRetry } : undefined}
            />
          </div>
        ) : rows.length === 0 ? (
          <div className="mx-4 my-4 flex min-h-[120px] flex-col items-center justify-center gap-2 rounded-md bg-input/70 p-4 text-center">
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
          <div className="divide-y divide-line-divider">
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
              const coreIconTitle =
                coreType === 'haproxy' ? 'HAProxy' : coreType === 'singbox' ? 'sing-box' : 'Xray';
              const busyKind = busyActions[node.id] ?? null;
              const isBusy = busyKind !== null;
              const isSyncing = busyKind === 'sync';
              const isRestarting = busyKind === 'restart';
              const actionError = rowErrors[node.id];
              const configModeOverride =
                !isAgentOnly && node.config_mode && node.config_mode !== 'managed' ? node.config_mode : null;
              const hasStatusBadges =
                Boolean(effectiveError) || Boolean(configModeOverride) || healthState !== 'up';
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
                    'relative flex cursor-pointer flex-col gap-2 px-4 py-2.5 transition-colors duration-150 ease-out focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-focus-ring',
                    needsAttention ? 'bg-crit-tint/15 hover:bg-crit-tint/25' : 'hover:bg-elevated/45',
                    !reducedMotion && washedNodeIds.has(node.id) && 'animate-row-wash',
                  )}
                >
                  {needsAttention ? (
                    <span
                      aria-hidden="true"
                      className="pointer-events-none absolute inset-y-0 left-0 w-0.5 bg-crit"
                    />
                  ) : null}

                  <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 flex-1 items-center gap-1.5">
                      <LiveDot tone={dotSpec.tone} live={dotSpec.live} size="sm" />
                      <Link
                        to="/nodes/$id"
                        params={{ id: String(node.id) }}
                        translate="no"
                        title={node.name}
                        onClick={(event) => event.stopPropagation()}
                        className="type-table min-w-0 truncate font-semibold text-fg transition-colors hover:text-accent-signal hover:underline"
                      >
                        {node.name}
                      </Link>
                      {!isAgentOnly ? (
                        <span className="inline-flex shrink-0 items-center" title={coreIconTitle}>
                          {coreType === 'haproxy' ? (
                            <CoreHaproxy size={14} className="text-series-orchid" title={coreIconTitle} />
                          ) : coreType === 'singbox' ? (
                            <CoreSingbox size={14} className="text-series-violet" title={coreIconTitle} />
                          ) : (
                            <CoreXray size={14} className="text-series-teal" title={coreIconTitle} />
                          )}
                        </span>
                      ) : null}
                    </div>

                    {canMutate ? (
                      <div className="flex shrink-0 items-center gap-1">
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
                              variant="ghost"
                              size="sm"
                              loading={isSyncing}
                              disabled={isBusy}
                              aria-label={t('overview.liveFleetSyncAria', { name: node.name })}
                              title={t('overview.liveFleetSync')}
                              className="size-9 px-0 md:size-7"
                              onClick={(event) => {
                                event.stopPropagation();
                                onSyncNode(node.id);
                              }}
                            >
                              {!isSyncing ? <Refresh size={13} /> : null}
                            </Button>

                            <Button
                              variant="ghost"
                              size="sm"
                              loading={isRestarting}
                              disabled={isBusy}
                              aria-label={t('overview.liveFleetRestartAria', { name: node.name })}
                              title={t('overview.liveFleetRestart')}
                              className="size-9 px-0 md:size-7"
                              onClick={(event) => {
                                event.stopPropagation();
                                onRequestRestart(node);
                              }}
                            >
                              {!isRestarting ? <Rollback size={13} /> : null}
                            </Button>
                          </>
                        )}
                      </div>
                    ) : null}
                  </div>

                  {hasStatusBadges ? (
                    <div className="flex flex-wrap items-center gap-1.5">
                      {effectiveError ? (
                        <span title={effectiveError} className="inline-flex">
                          <StatusBadge variant="apply_error" label={statusLabel('apply_error')} size="sm" />
                        </span>
                      ) : configModeOverride ? (
                        <StatusBadge variant="neutral" label={configModeOverride} size="sm" />
                      ) : null}

                      {healthState === 'pending' ? (
                        <StatusBadge tone="info" label={t('overview.liveFleetPendingPoll')} size="sm" />
                      ) : healthState !== 'up' ? (
                        <StatusBadge variant={healthState} label={statusLabel(healthState)} size="sm" />
                      ) : null}
                    </div>
                  ) : null}

                  <div className="grid grid-cols-3 gap-x-3 gap-y-1">
                    <LiveMeterBar
                      label={t('overview.liveFleetCpuLabel')}
                      valueText={cpuPct !== null ? `${cpuPct.toFixed(1)}%` : '—'}
                      percent={cpuPct}
                      tone="accent"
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
      </div>

      <div className="border-t border-line-divider bg-capsule/40 px-4 py-2.5">
        <Link
          to="/nodes"
          onClick={(event) => event.stopPropagation()}
          className="waygate-touch-target inline-flex items-center text-[0.75rem] font-medium text-accent-signal hover:underline"
        >
          {t('overview.liveFleetViewAll')}
        </Link>
      </div>
    </section>
  );
}
