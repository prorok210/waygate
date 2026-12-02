import { BentoDrillButton, InsetMiniTile, ProportionalBar, StatusOk } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface IPSummaryBentoProps {
  okChecksCount: number;
  totalChecksCount: number;
  checkLimit: number;
  avgRttMs: number;
  failingNodesCount: number;
}

export function IPSummaryBento({
  okChecksCount,
  totalChecksCount,
  checkLimit,
  avgRttMs,
  failingNodesCount,
}: IPSummaryBentoProps) {
  const { t } = useI18n();
  const reachablePercent = totalChecksCount > 0 ? Math.round((okChecksCount / totalChecksCount) * 100) : 100;

  return (
    <section
      aria-label={t('ip.summary.ariaLabel')}
      className="waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-4"
    >
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0 flex-1">
          <ProportionalBar
            label={t('ip.summary.healthBarLabel')}
            percent={reachablePercent}
            countLabel={t('ip.summary.healthBarCount', { ok: okChecksCount, total: totalChecksCount })}
            color={failingNodesCount > 0 ? 'warn' : 'teal'}
            icon={<StatusOk size={14} />}
          />
        </div>
        <BentoDrillButton to="/nodes" aria-label={t('ip.summary.nodesDrillAria')} />
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <InsetMiniTile
          label={t('ip.summary.checksInWindow')}
          value={String(totalChecksCount)}
          secondary={t('ip.summary.checksCap', { limit: checkLimit })}
        />
        <InsetMiniTile label={t('ip.summary.avgRtt')} value={`${avgRttMs} ms`} tone="ok" />
        <InsetMiniTile
          label={t('ip.summary.failingNodes')}
          value={String(failingNodesCount)}
          tone={failingNodesCount > 0 ? 'crit' : 'ok'}
        />
      </div>
    </section>
  );
}
