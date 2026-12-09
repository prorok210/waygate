import { BentoDrillButton, InsetMiniTile, ProportionalBar, StatusWarn } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface AlertsSummaryBentoProps {
  unmutedFiringCount: number;
  criticalFiringCount: number;
  totalEventsCount: number;
  eventLimit: number;
  activeMutesCount: number;
  totalRulesCount: number;
  builtinRulesCount: number;
  customRulesCount: number;
}

export function AlertsSummaryBento({
  unmutedFiringCount,
  criticalFiringCount,
  totalEventsCount,
  eventLimit,
  activeMutesCount,
  totalRulesCount,
  builtinRulesCount,
  customRulesCount,
}: AlertsSummaryBentoProps) {
  const { t } = useI18n();
  const firingPercent = totalEventsCount > 0 ? Math.round((unmutedFiringCount / totalEventsCount) * 100) : 0;

  return (
    <section
      aria-label={t('alerts.summary.ariaLabel')}
      className="waygate-card relative flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface px-5 py-4"
    >
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0 flex-1">
          <ProportionalBar
            label={t('alerts.summary.ratioLabel')}
            percent={firingPercent}
            countLabel={t('alerts.summary.ratioCount', {
              firing: unmutedFiringCount,
              total: totalEventsCount,
            })}
            color={criticalFiringCount > 0 ? 'orchid' : unmutedFiringCount > 0 ? 'warn' : 'teal'}
            icon={<StatusWarn size={14} />}
          />
        </div>
        <BentoDrillButton
          to="/audit?target_kind=alert_mute"
          aria-label={t('alerts.summary.auditDrillAria')}
        />
      </div>

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <InsetMiniTile
          label={t('alerts.summary.firingEvents')}
          value={String(unmutedFiringCount)}
          secondary={t('alerts.summary.windowCap', { limit: eventLimit })}
          tone={unmutedFiringCount > 0 ? 'warn' : 'ok'}
        />
        <InsetMiniTile
          label={t('alerts.summary.criticalFiring')}
          value={String(criticalFiringCount)}
          tone={criticalFiringCount > 0 ? 'crit' : 'ok'}
        />
        <InsetMiniTile
          label={t('alerts.summary.activeMutes')}
          value={String(activeMutesCount)}
          tone="default"
        />
        <InsetMiniTile
          label={t('alerts.summary.alertRules')}
          value={String(totalRulesCount)}
          secondary={t('alerts.summary.rulesBreakdown', {
            builtin: builtinRulesCount,
            custom: customRulesCount,
          })}
        />
      </div>
    </section>
  );
}
