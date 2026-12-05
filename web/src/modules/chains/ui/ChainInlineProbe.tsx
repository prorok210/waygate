import type { CSSProperties } from 'react';
import type { ChainDTO, ChainHopProbeResultDTO, ChainProbeResultDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { useReducedMotion } from '@/common/hooks/useReducedMotion';
import { CloseIcon, StatusCrit, StatusOk, StatusWarn, getPillLabelClass } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  type InlineProbeState,
  computeTotalProbeRtt,
  isProbeHopDegraded,
  isProbeResultDegraded,
  resolveHopProbeState,
  stateToDataAttr,
} from '../model/probeStates';

function edgeStrokeVar(state: InlineProbeState): string {
  switch (state) {
    case 'ok':
      return 'var(--color-ok)';
    case 'degraded':
    case 'skipped-fail':
      return 'var(--color-warn)';
    case 'fail':
      return 'var(--color-crit)';
    case 'probing':
      return 'var(--color-series-teal)';
    case 'skipped-wg0':
      return 'var(--color-info)';
    default:
      return 'var(--color-line-control)';
  }
}

export interface ChainInlineEdgeProps {
  hopOrder: number;
  transitFamily: string;
  probing: boolean;
  hopProbe?: ChainHopProbeResultDTO;
  delayMs?: number;
  className?: string;
}

export function ChainInlineEdge({
  hopOrder,
  transitFamily,
  probing,
  hopProbe,
  delayMs = 0,
  className,
}: ChainInlineEdgeProps) {
  const { t } = useI18n();
  const reducedMotion = useReducedMotion();
  const state = resolveHopProbeState(probing, hopProbe);
  const stroke = edgeStrokeVar(state);
  const pulseStyle: CSSProperties | undefined =
    state === 'probing' && !reducedMotion && delayMs > 0 ? { animationDelay: `${delayMs}ms` } : undefined;

  const pillText =
    state === 'probing'
      ? t('chains.probingStatus')
      : state === 'degraded' && isProbeHopDegraded(hopProbe) && hopProbe?.active_family
        ? `${hopProbe.active_family} · ${hopProbe.rtt_ms ?? 0} ms ⚠`
        : state === 'ok' || state === 'degraded'
          ? `${hopProbe?.rtt_ms ?? 0} ms`
          : state === 'fail'
            ? t('chains.probeStatusFailed')
            : state === 'skipped-wg0'
              ? t('chains.probeStatusSkipped')
              : state === 'skipped-fail'
                ? t('chains.inlineProbeSkippedFail')
                : null;

  const pillClasses =
    state === 'ok'
      ? 'border-ok/40 bg-ok-tint text-ok'
      : state === 'degraded' || state === 'skipped-fail'
        ? 'border-warn/40 bg-warn-tint text-warn'
        : state === 'fail'
          ? 'border-crit/45 bg-crit-tint text-crit'
          : state === 'skipped-wg0'
            ? 'border-info/40 bg-info-tint text-info'
            : 'border-accent-signal/40 bg-violet-tint text-accent-signal';

  return (
    <span
      data-testid={`chain-inline-edge-${hopOrder}`}
      data-probe-hop={hopOrder}
      data-probe-state={stateToDataAttr(state)}
      data-probe-detail={state}
      className={cn('inline-flex items-center gap-1.5', className)}
    >
      <span
        translate="no"
        className="waygate-pill mono inline-flex h-5 items-center rounded-full border border-line-hairline bg-capsule px-2 text-[0.75rem] leading-none font-medium text-fg-secondary"
      >
        <span className={getPillLabelClass(hopProbe?.transit_family ?? transitFamily)}>
          {hopProbe?.transit_family ?? transitFamily}
        </span>
      </span>

      <svg className="h-3.5 w-14 shrink-0" viewBox="0 0 64 14" aria-hidden="true">
        <line
          x1="4"
          y1="7"
          x2="52"
          y2="7"
          stroke={stroke}
          strokeWidth={1.75}
          strokeDasharray={state === 'fail' || state === 'skipped-fail' ? '4 3' : undefined}
        />
        {state === 'probing' && !reducedMotion ? (
          <line
            x1="4"
            y1="7"
            x2="52"
            y2="7"
            stroke="var(--color-series-teal)"
            strokeWidth={2.25}
            strokeDasharray="6 14"
            className="animate-transit-pulse"
            style={pulseStyle}
          />
        ) : null}
        {state === 'fail' ? (
          <g stroke="var(--color-crit)" strokeWidth={1.5} fill="var(--color-crit-tint)">
            <circle cx="28" cy="7" r="5" />
            <line x1="25.5" y1="4.5" x2="30.5" y2="9.5" />
            <line x1="30.5" y1="4.5" x2="25.5" y2="9.5" />
          </g>
        ) : null}
        <polygon points="50,3 61,7 50,11" fill={stroke} />
      </svg>

      {pillText ? (
        <span
          className={cn(
            'waygate-pill mono inline-flex h-5 items-center gap-1 rounded-full border px-2 text-[0.75rem] leading-none font-medium',
            pillClasses,
          )}
        >
          <span className={getPillLabelClass(pillText)}>{pillText}</span>
        </span>
      ) : null}
    </span>
  );
}

export function ChainInlineProbeLegend() {
  const { t } = useI18n();
  const items = [
    { key: 'ok', stroke: 'var(--color-ok)', dashed: false, label: t('chains.inlineProbeLegendOk') },
    {
      key: 'degraded',
      stroke: 'var(--color-warn)',
      dashed: false,
      label: t('chains.inlineProbeLegendDegraded'),
    },
    { key: 'fail', stroke: 'var(--color-crit)', dashed: true, label: t('chains.inlineProbeLegendFail') },
    {
      key: 'skipped',
      stroke: 'var(--color-info)',
      dashed: false,
      label: t('chains.inlineProbeLegendSkipped'),
    },
    {
      key: 'idle',
      stroke: 'var(--color-line-control)',
      dashed: false,
      label: t('chains.inlineProbeLegendIdle'),
    },
  ];

  return (
    <div
      className="flex flex-wrap items-center gap-3 border-t border-line-divider pt-2.5 text-[0.75rem] text-fg-muted"
      aria-label={t('chains.inlineProbeLegendAria')}
    >
      <span className="type-meta font-medium text-fg-secondary">{t('chains.inlineProbeLegendTitle')}:</span>
      {items.map((item) => (
        <span key={item.key} className="inline-flex items-center gap-1.5">
          <svg className="h-3 w-6 shrink-0" viewBox="0 0 24 12" aria-hidden="true">
            <line
              x1="2"
              y1="6"
              x2="17"
              y2="6"
              stroke={item.stroke}
              strokeWidth={1.75}
              strokeDasharray={item.dashed ? '3 2' : undefined}
            />
            <polygon points="16,3 23,6 16,9" fill={item.stroke} />
          </svg>
          <span>{item.label}</span>
        </span>
      ))}
    </div>
  );
}

export interface ChainInlineProbeBarProps {
  chain: ChainDTO;
  probing: boolean;
  probeResult: ChainProbeResultDTO | null;
  onClearProbe?: (chainId: number) => void;
}

export function ChainInlineProbeBar({ chain, probing, probeResult, onClearProbe }: ChainInlineProbeBarProps) {
  const { t } = useI18n();
  const isDegraded = isProbeResultDegraded(probeResult);
  const issueHops = probeResult
    ? probeResult.hops.filter((h) => ((!h.ok && !h.skipped) || isProbeHopDegraded(h)) && h.error)
    : [];

  return (
    <div data-testid="chain-inline-probe-bar" className="flex flex-col gap-2">
      {probing || probeResult ? (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line-hairline bg-surface px-3 py-2">
          <div className="flex flex-wrap items-center gap-2">
            {probing ? (
              <span
                data-probe-summary="probing"
                className="waygate-pill mono inline-flex h-6 items-center gap-1.5 rounded-full border border-series-teal/40 bg-teal-tint px-2.5 text-[0.75rem] leading-none font-medium text-series-teal"
              >
                <span className="waygate-pill-label">{t('chains.probingStatus')}</span>
              </span>
            ) : probeResult ? (
              <>
                <span
                  data-probe-summary={!probeResult.ok ? 'fail' : isDegraded ? 'degraded' : 'ok'}
                  className={cn(
                    'waygate-pill mono inline-flex h-6 items-center gap-1.5 rounded-full border px-2.5 text-[0.75rem] leading-none font-medium',
                    !probeResult.ok
                      ? 'border-crit/45 bg-crit-tint text-crit'
                      : isDegraded
                        ? 'border-warn/45 bg-warn-tint text-warn'
                        : 'border-ok/40 bg-ok-tint text-ok',
                  )}
                >
                  {!probeResult.ok ? (
                    <StatusCrit size={12} />
                  ) : isDegraded ? (
                    <StatusWarn size={12} />
                  ) : (
                    <StatusOk size={12} />
                  )}
                  <span className="waygate-pill-label">
                    {!probeResult.ok
                      ? t('chains.inlineProbeOverallFail')
                      : isDegraded
                        ? t('chains.inlineProbeOverallDegraded')
                        : t('chains.inlineProbeOverallOk')}
                  </span>
                </span>
                {probeResult.ok ? (
                  <span translate="no" className="type-mono-sm text-fg-secondary">
                    {computeTotalProbeRtt(probeResult)} ms
                    {probeResult.gateway_probe?.egress_ip ? ` · ${probeResult.gateway_probe.egress_ip}` : ''}
                  </span>
                ) : null}
              </>
            ) : null}
          </div>

          {!probing && probeResult && onClearProbe ? (
            <button
              type="button"
              aria-label={t('chains.inlineProbeClearAria', { name: chain.name })}
              onClick={() => onClearProbe(chain.id)}
              className="waygate-touch-target inline-flex size-7 items-center justify-center rounded-full border border-line-hairline bg-elevated text-fg-secondary hover:border-line-rim hover:text-fg"
            >
              <CloseIcon size={12} />
            </button>
          ) : null}
        </div>
      ) : null}

      {!probing && issueHops.length > 0 ? (
        <div className="flex flex-col gap-1">
          {issueHops.map((hop) => (
            <div
              key={`inline-err-${hop.hop_order}`}
              role="note"
              className={cn(
                'type-meta flex items-center gap-1.5',
                isProbeHopDegraded(hop) ? 'text-warn' : 'text-crit',
              )}
            >
              <StatusWarn size={13} className="shrink-0" />
              <span>
                {hop.target ? <code className="mono">{hop.target}</code> : null}
                {hop.target ? ' — ' : ''}
                {hop.error}
              </span>
            </div>
          ))}
        </div>
      ) : null}

      <ChainInlineProbeLegend />
    </div>
  );
}
