import { useNavigate } from '@tanstack/react-router';
import { formatUtcTime } from '@/common/format';
import { ConfirmDialog, InlineAlertBanner, Skeleton, SubHeaderStrip } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import {
  EmptyClusterOnboarding,
  LiveFleetList,
  OverviewKpiGrid,
  OverviewTelemetryCard,
  RecentAlertsCard,
  RecentAuditCard,
  useClusterOverview,
} from '@/modules/overview';

export interface OverviewPageProps {
  onAddNode?: () => void;
}

export function OverviewPage({ onAddNode }: OverviewPageProps) {
  const navigate = useNavigate();
  const { t } = useI18n();
  const { canMutate } = useOptionalAuth();
  const state = useClusterOverview();

  const handleAddNode = () =>
    onAddNode ? onAddNode() : void navigate({ to: '/nodes', search: { action: 'new' } });

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        title={t('overview.title')}
        freshness={t('overview.updatedAt', {
          time: formatUtcTime(state.freshTs, true),
          sse: state.sseStatusLabel,
        })}
      />

      {state.overviewError ? (
        <InlineAlertBanner
          severity="error"
          code={t('overview.fetchErrorCode')}
          message={state.overviewError}
          action={{ label: t('overview.retry'), onClick: state.refetchOverview }}
        />
      ) : null}

      {state.isInitialLoading ? (
        <div
          data-testid="overview-skeleton"
          className="grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12"
        >
          <div className="col-span-1 grid grid-cols-1 gap-4 sm:grid-cols-2 md:col-span-8 lg:grid-cols-6 xl:col-span-12 xl:grid-cols-5">
            {Array.from({ length: 5 }, (_, idx) => (
              <div
                key={idx}
                className={
                  idx < 3
                    ? 'sm:col-span-1 lg:col-span-2 xl:col-span-1'
                    : idx === 3
                      ? 'sm:col-span-1 lg:col-span-3 xl:col-span-1'
                      : 'sm:col-span-2 lg:col-span-3 xl:col-span-1'
                }
              >
                <Skeleton variant="card" />
              </div>
            ))}
          </div>
          <Skeleton variant="chart" className="col-span-1 md:col-span-8 xl:col-span-12" />
          <Skeleton variant="row" className="col-span-1 h-64 md:col-span-8 xl:col-span-4" />
          <Skeleton variant="row" className="col-span-1 h-64 md:col-span-4 xl:col-span-4" />
          <Skeleton variant="row" className="col-span-1 h-64 md:col-span-4 xl:col-span-4" />
        </div>
      ) : !state.overviewError && state.nodes.length === 0 ? (
        <EmptyClusterOnboarding
          hasNodes={false}
          hasConfiguredCore={false}
          hasChains={state.onboarding.hasChains}
          hasSubscriptions={state.onboarding.hasSubscriptions}
          canMutate={canMutate}
          onAddNode={handleAddNode}
        />
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12">
          {!state.overviewError && state.onboarding.show ? (
            <EmptyClusterOnboarding
              className="col-span-1 md:col-span-8 xl:col-span-12"
              hasNodes={state.onboarding.hasNodes}
              hasConfiguredCore={state.onboarding.hasConfiguredCore}
              hasChains={state.onboarding.hasChains}
              hasSubscriptions={state.onboarding.hasSubscriptions}
              firstUnconfiguredNodeId={state.onboarding.firstUnconfiguredNodeId}
              canMutate={canMutate}
              onAddNode={handleAddNode}
              onDismiss={state.onboarding.dismiss}
            />
          ) : null}

          <OverviewKpiGrid
            aggregates={state.fleetAggregates}
            traffic={state.trafficSummary}
            subscriptions={state.subCounts}
            alerts={state.alertSummary}
          />

          <OverviewTelemetryCard
            className="col-span-1 md:col-span-8 xl:col-span-12"
            nodes={state.nodes}
            selectedTarget={state.effectiveTarget}
            onSelectTarget={state.setSelectedTarget}
            activeMetric={state.activeMetric}
            onMetricChange={state.setActiveMetric}
            range={state.range}
            onRangeChange={state.setRange}
            series={state.chartSeries}
            labels={state.chartLabels}
            tabs={state.chartTabs}
            loading={state.timeseriesLoading}
            error={state.timeseriesError}
            onRetry={state.refetchTimeseries}
          />

          <LiveFleetList
            className="col-span-1 md:col-span-8 xl:col-span-4"
            rows={state.visibleFleetRows}
            totalNodesCount={state.nodes.length}
            enabledNodesCount={state.fleetAggregates.enabledCount}
            scope={state.fleetScope}
            onScopeChange={state.setFleetScope}
            washedNodeIds={state.washedNodeIds}
            reducedMotion={state.reducedMotion}
            busyActions={state.nodeBusyActions}
            rowErrors={state.nodeRowErrors}
            onSyncNode={state.syncNode}
            onRequestRestart={state.setRestartTarget}
            canMutate={canMutate}
            error={state.overviewError}
            onRetry={state.refetchOverview}
          />

          <RecentAlertsCard
            className="col-span-1 md:col-span-4 xl:col-span-4"
            firingEvents={state.alertSummary.firing}
            resolvedEvents={state.alertSummary.resolved}
            activeMutes={state.activeMutes}
            mutedAlertIds={state.mutedAlertIds}
            mutingAlertId={state.mutingAlertId}
            washedAlertIds={state.washedAlertIds}
            reducedMotion={state.reducedMotion}
            totalNodesCount={state.nodes.length}
            needsAttentionCount={state.fleetAggregates.needsAttentionCount}
            unmutedFiringCount={state.alertSummary.unmutedFiringCount}
            onMuteAlert1h={state.muteAlert1h}
            canMutate={canMutate}
          />

          <RecentAuditCard
            className="col-span-1 md:col-span-4 xl:col-span-4"
            entries={state.recentAudit}
            loading={state.auditLoading}
            error={state.auditError}
            onRetry={state.refetchAudit}
          />
        </div>
      )}

      <ConfirmDialog
        open={state.restartTarget !== null}
        onOpenChange={(open) => !open && !state.restarting && state.setRestartTarget(null)}
        variant="destructive"
        title={
          state.restartTarget
            ? t('overview.restartTitle', { name: state.restartTarget.name })
            : t('overview.restartTitleFallback')
        }
        description={t('overview.restartDescription')}
        confirmLabel={t('overview.restartConfirm')}
        loading={state.restarting}
        onConfirm={state.confirmRestartNode}
      />
    </div>
  );
}

export const ClusterOverviewPage = OverviewPage;
export type ClusterOverviewPageProps = OverviewPageProps;
