import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Skeleton } from '@/common/ui';
import {
  formatChartAxisTimestamp,
  formatChartTooltipTimestamp,
} from '@/common/ui/TelemetryChart/telemetryMath';
import { useI18n } from '@/i18n';
import type {
  CoreAvailabilityBucket,
  CoreAvailabilityState,
  CoreUptimeSummary,
} from '../model/nodeTelemetry';

export interface NodeCoreAvailabilityStripProps {
  buckets: readonly CoreAvailabilityBucket[];
  summary: CoreUptimeSummary | null;
  range: Schemas['TimeseriesRange'];
  coreLabel?: string;
  loading?: boolean;
  error?: string | null;
}

const SUMMARY_TONE_CLASS: Record<CoreUptimeSummary['tone'], string> = {
  ok: 'text-ok',
  warn: 'text-warn',
  crit: 'text-crit',
};

const STATE_BAR_CLASS: Record<CoreAvailabilityState, { idle: string; active: string }> = {
  up: { idle: 'bg-ok/75', active: 'bg-ok' },
  degraded: { idle: 'bg-warn/85', active: 'bg-warn' },
  down: { idle: 'bg-crit/85', active: 'bg-crit' },
};

const STATE_TEXT_CLASS: Record<CoreAvailabilityState, string> = {
  up: 'text-ok',
  degraded: 'text-warn',
  down: 'text-crit',
};

function formatBucketPct(pct: number): string {
  if (pct >= 99.95) return '100%';
  if (pct <= 0.05) return '0%';
  return `${pct.toFixed(0)}%`;
}

export function NodeCoreAvailabilityStrip({
  buckets,
  summary,
  range,
  coreLabel,
  loading = false,
  error = null,
}: NodeCoreAvailabilityStripProps) {
  const { t } = useI18n();
  const [activeIndex, setActiveIndex] = useState<number | null>(null);

  if (loading) {
    return (
      <div className="waygate-card rounded-lg border border-line-hairline bg-surface px-4 py-3">
        <Skeleton variant="text" height="54px" />
      </div>
    );
  }

  if (error || !summary || buckets.length === 0) {
    return null;
  }

  const activeBucket =
    activeIndex !== null && activeIndex >= 0 && activeIndex < buckets.length ? buckets[activeIndex]! : null;

  const firstTs = buckets[0]!.ts;
  const lastTs = buckets[buckets.length - 1]!.ts;

  const stateLabel = (state: CoreAvailabilityState): string => {
    if (state === 'up') return t('nodes.overview.coreAvailabilityStateUp');
    if (state === 'degraded') return t('nodes.overview.coreAvailabilityStateDegraded');
    return t('nodes.overview.coreAvailabilityStateDown');
  };

  const incidentParts: string[] = [];
  if (summary.degradedCount > 0) {
    incidentParts.push(
      t('nodes.overview.coreAvailabilityDegradedIntervals', { count: summary.degradedCount }),
    );
  }
  if (summary.downCount > 0) {
    incidentParts.push(t('nodes.overview.coreAvailabilityDownIntervals', { count: summary.downCount }));
  }

  return (
    <section
      data-testid="node-core-availability-strip"
      aria-label={t('nodes.overview.coreAvailabilityTitle')}
      className="waygate-card flex flex-col gap-2 rounded-lg border border-line-hairline bg-surface px-3.5 py-3"
    >
      <div className="flex min-h-[20px] flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        <div className="flex flex-wrap items-baseline gap-2">
          <h3 className="type-table font-medium text-fg">{t('nodes.overview.coreAvailabilityTitle')}</h3>
          {coreLabel ? <span className="type-meta text-fg-muted">{coreLabel}</span> : null}
          <span
            data-testid="node-core-availability-pct"
            className={cn('type-mono-sm num font-semibold', SUMMARY_TONE_CLASS[summary.tone])}
          >
            {summary.value}
          </span>
        </div>

        <div
          data-testid="node-core-availability-readout"
          aria-live="polite"
          className="type-mono-sm num flex items-center gap-1.5 text-fg-muted"
        >
          {activeBucket ? (
            <>
              <span>{formatChartTooltipTimestamp(activeBucket.ts, range)}</span>
              <span aria-hidden="true">·</span>
              <span className={cn('font-medium', STATE_TEXT_CLASS[activeBucket.state])}>
                {`${stateLabel(activeBucket.state)} (${formatBucketPct(activeBucket.pct)})`}
              </span>
            </>
          ) : incidentParts.length > 0 ? (
            <span className={summary.downCount > 0 ? 'text-crit' : 'text-warn'}>
              {incidentParts.join(' · ')}
            </span>
          ) : (
            <span>{t('nodes.overview.coreAvailabilityNoDowntime')}</span>
          )}
        </div>
      </div>

      <div
        role="group"
        aria-label={t('nodes.overview.coreAvailabilityTitle')}
        onPointerLeave={() => setActiveIndex(null)}
        className="flex h-4 w-full items-stretch gap-0.5 overflow-hidden rounded-sm"
      >
        {buckets.map((bucket, idx) => {
          const isHovered = activeIndex === idx;
          const isDimmed = activeIndex !== null && !isHovered;
          const label = `${formatChartTooltipTimestamp(bucket.ts, range)}: ${stateLabel(bucket.state)} (${formatBucketPct(bucket.pct)})`;
          return (
            <button
              key={bucket.ts}
              type="button"
              aria-label={label}
              onPointerEnter={() => setActiveIndex(idx)}
              onFocus={() => setActiveIndex(idx)}
              onBlur={() => setActiveIndex(null)}
              className={cn(
                'h-full flex-1 cursor-pointer transition-opacity duration-100 focus-visible:outline-2 focus-visible:outline-focus-ring focus-visible:-outline-offset-2',
                isHovered ? STATE_BAR_CLASS[bucket.state].active : STATE_BAR_CLASS[bucket.state].idle,
                isDimmed ? 'opacity-45' : 'opacity-100',
              )}
            />
          );
        })}
      </div>

      <div className="mono flex items-center justify-between text-[0.6875rem] leading-none text-fg-muted">
        <span>{formatChartAxisTimestamp(firstTs, range)}</span>
        <span>{formatChartAxisTimestamp(lastTs, range)}</span>
      </div>
    </section>
  );
}
