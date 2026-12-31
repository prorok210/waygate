import type { Schemas } from '@/api/types';
import type { ChainHopDraft } from './chainDraft';
import {
  findInterHopProbe,
  formatHopProbeFamily,
  formatTransitFamilyLabel,
  type InlineProbeState,
  resolveEgressProbeState,
  resolveHopProbeState,
} from './probeStates';

export type ProbeFailureSummary =
  | { kind: 'hop'; hopOrder: number; error: string }
  | { kind: 'egress'; error: string }
  | { kind: 'generic'; error: string };

export function summarizeProbeFailure(
  result?: Schemas['ChainProbeResultDTO'] | null,
  requestError?: { message: string } | null,
): ProbeFailureSummary | null {
  if (result) {
    if (result.ok) return null;
    const failedHop = result.hops.find((h) => !h.ok && !h.skipped);
    if (failedHop) {
      return { kind: 'hop', hopOrder: failedHop.hop_order, error: failedHop.error || result.error || '' };
    }
    if (
      result.gateway_probe &&
      !result.gateway_probe.ok &&
      !result.gateway_probe.error?.startsWith('skipped:')
    ) {
      return { kind: 'egress', error: result.gateway_probe.error || result.error || '' };
    }
    return { kind: 'generic', error: result.error || '' };
  }
  return requestError ? { kind: 'generic', error: requestError.message } : null;
}

/**
 * Formats a failed chain probe diagnostic identically to backend `resolveChainProbeFailureText`,
 * including `"hop N failed"` when a failed hop carries no explicit error message.
 */
export function formatProbeFailureDiagnostic(
  result?: Schemas['ChainProbeResultDTO'] | null,
  requestError?: { message: string } | null,
): string {
  const failure = summarizeProbeFailure(result, requestError);
  if (!failure) return '';
  const msg = failure.error.trim();
  if (failure.kind === 'hop') {
    if (!msg) return `hop ${failure.hopOrder} failed`;
    return msg.toLowerCase().startsWith('hop ') ? msg : `hop ${failure.hopOrder}: ${msg}`;
  }
  return msg;
}

export interface CanvasEdgeView {
  edgeIndex: number;
  state: InlineProbeState;
  label: string;
  strokeColor: string;
  dashed: boolean;
  isBreakPoint: boolean;
  errorText: string | null;
  pillClass: string;
  probeHopAttr: string;
}

export interface CanvasEdgeLabels {
  probing: string;
  skippedRelay: string;
  skippedFail: string;
  failedShort: string;
  directOk: string;
  gatewayOk?: string;
  dropLabel: string;
  privateOverlay: string;
  unitMs?: string;
}

const EDGE_STYLE_BY_STATE: Record<InlineProbeState, { stroke: string; dashed: boolean; pillClass: string }> =
  {
    idle: {
      stroke: 'var(--color-accent-signal)',
      dashed: false,
      pillClass: 'border-line-rim bg-capsule text-fg-secondary',
    },
    probing: {
      stroke: 'var(--color-series-teal)',
      dashed: false,
      pillClass: 'border-series-teal/50 bg-teal-tint text-series-teal',
    },
    ok: { stroke: 'var(--color-ok)', dashed: false, pillClass: 'border-ok/50 bg-ok-tint text-ok' },
    degraded: {
      stroke: 'var(--color-warn)',
      dashed: false,
      pillClass: 'border-warn/50 bg-warn-tint text-warn',
    },
    fail: { stroke: 'var(--color-crit)', dashed: true, pillClass: 'border-crit/60 bg-crit-tint text-crit' },
    'skipped-wg0': {
      stroke: 'var(--color-line-control)',
      dashed: false,
      pillClass: 'border-line-rim bg-muted-tint text-fg-secondary',
    },
    'skipped-fail': {
      stroke: 'var(--color-warn)',
      dashed: true,
      pillClass: 'border-warn/50 bg-warn-tint text-warn',
    },
  };

function makeEdgeView(
  edgeIndex: number,
  state: InlineProbeState,
  probeHopAttr: string,
  label: string,
  opts?: { isBreakPoint?: boolean; errorText?: string | null; strokeColor?: string; pillClass?: string },
): CanvasEdgeView {
  const style = EDGE_STYLE_BY_STATE[state];
  return {
    edgeIndex,
    state,
    label,
    strokeColor: opts?.strokeColor ?? style.stroke,
    dashed: style.dashed,
    isBreakPoint: opts?.isBreakPoint ?? false,
    errorText: opts?.errorText ?? null,
    pillClass: opts?.pillClass ?? style.pillClass,
    probeHopAttr,
  };
}

export function resolveCanvasEdgeView(params: {
  edgeIndex: number;
  hops: readonly ChainHopDraft[];
  egressMode: Schemas['ChainEgressMode'];
  probeResult: Schemas['ChainProbeResultDTO'] | null;
  probing: boolean;
  labels: CanvasEdgeLabels;
}): CanvasEdgeView {
  const { edgeIndex, hops, egressMode, probeResult, probing, labels } = params;

  if (edgeIndex === 0) {
    if (probing) return makeEdgeView(0, 'probing', 'entry', labels.probing);
    if (probeResult) {
      const singleHopFailed = !probeResult.ok && probeResult.hops.length === 0 && !probeResult.gateway_probe;
      if (singleHopFailed) {
        return makeEdgeView(0, 'fail', 'entry', labels.failedShort, {
          isBreakPoint: true,
          errorText: probeResult.error || labels.failedShort,
        });
      }
      return makeEdgeView(0, 'ok', 'entry', '');
    }
    return makeEdgeView(0, 'idle', 'entry', '');
  }

  if (edgeIndex === hops.length) {
    if (egressMode === 'blackhole') {
      return makeEdgeView(edgeIndex, 'idle', 'egress', labels.dropLabel, {
        strokeColor: 'var(--color-line-control)',
        pillClass: 'border-line-rim bg-muted-tint text-fg-secondary',
      });
    }
    if (probing) return makeEdgeView(edgeIndex, 'probing', 'egress', labels.probing);

    const unitMs = labels.unitMs ?? 'ms';
    const gwProbe = probeResult?.gateway_probe;
    if (gwProbe) {
      const state = resolveEgressProbeState(false, gwProbe);
      if (state === 'ok') return makeEdgeView(edgeIndex, 'ok', 'egress', `${gwProbe.rtt_ms} ${unitMs} ✓`);
      if (state === 'degraded')
        return makeEdgeView(edgeIndex, 'degraded', 'egress', `${gwProbe.rtt_ms} ${unitMs} ⚠`);
      if (state === 'skipped-fail')
        return makeEdgeView(edgeIndex, 'skipped-fail', 'egress', labels.skippedFail);
      return makeEdgeView(edgeIndex, 'fail', 'egress', labels.failedShort, {
        isBreakPoint: true,
        errorText: gwProbe.error || probeResult?.error || labels.failedShort,
      });
    }

    if (probeResult) {
      if (probeResult.ok) {
        const okLabel = egressMode === 'gateway' ? (labels.gatewayOk ?? labels.directOk) : labels.directOk;
        return makeEdgeView(edgeIndex, 'ok', 'egress', okLabel);
      }
      if (probeResult.hops.some((h) => !h.ok && !h.skipped)) {
        return makeEdgeView(edgeIndex, 'skipped-fail', 'egress', labels.skippedFail);
      }
      return makeEdgeView(edgeIndex, 'fail', 'egress', labels.failedShort, {
        isBreakPoint: true,
        errorText: probeResult.error || labels.failedShort,
      });
    }

    return makeEdgeView(edgeIndex, 'idle', 'egress', '', {
      strokeColor: 'var(--color-ok)',
      pillClass: 'border-ok/40 bg-ok-tint text-ok',
    });
  }

  const rawFamily = hops[edgeIndex]?.transitFamily ?? 'ipv4';
  const family = formatTransitFamilyLabel(rawFamily, labels.privateOverlay);
  const hopOrder = edgeIndex - 1;
  const hopProbe: Schemas['ChainHopProbeResultDTO'] | undefined = findInterHopProbe(probeResult, edgeIndex);
  const hopState = resolveHopProbeState(probing, hopProbe);
  const attr = String(hopOrder);

  if (hopState === 'probing')
    return makeEdgeView(edgeIndex, 'probing', attr, `${family} · ${labels.probing}`);
  if (hopState === 'idle' || !hopProbe) return makeEdgeView(edgeIndex, 'idle', attr, family);
  if (hopState === 'fail') {
    const conciseError = [hopProbe.error || probeResult?.error || labels.failedShort, hopProbe.target]
      .filter(Boolean)
      .join(' · ');
    return makeEdgeView(edgeIndex, 'fail', attr, `${family} · ${labels.failedShort}`, {
      isBreakPoint: true,
      errorText: conciseError,
    });
  }
  if (hopState === 'skipped-fail') {
    return makeEdgeView(edgeIndex, 'skipped-fail', attr, `${family} · ${labels.skippedFail}`);
  }
  if (hopState === 'skipped-wg0') {
    return makeEdgeView(edgeIndex, 'skipped-wg0', attr, labels.skippedRelay);
  }
  const unitMs = labels.unitMs ?? 'ms';
  if (hopState === 'degraded') {
    const famLabel = formatHopProbeFamily(rawFamily, hopProbe, labels.privateOverlay);
    return makeEdgeView(edgeIndex, 'degraded', attr, `${famLabel} · ${hopProbe.rtt_ms} ${unitMs} ⚠`, {
      errorText: hopProbe.error || null,
    });
  }
  return makeEdgeView(edgeIndex, 'ok', attr, `${family} · ${hopProbe.rtt_ms} ${unitMs} ✓`);
}

export function resolveCanvasHopProbeState(params: {
  hopIndex: number;
  probeResult: Schemas['ChainProbeResultDTO'] | null;
  probing: boolean;
}): InlineProbeState {
  const { hopIndex, probeResult, probing } = params;
  if (probing) return 'probing';
  if (!probeResult) return 'idle';

  const incoming = hopIndex > 0 ? findInterHopProbe(probeResult, hopIndex) : undefined;
  const outgoing = findInterHopProbe(probeResult, hopIndex + 1);

  if (incoming) {
    const incomingState = resolveHopProbeState(false, incoming);
    if (incomingState === 'fail') return 'fail';
    if (incomingState === 'skipped-fail') return 'skipped-fail';
    if (incomingState === 'degraded') return 'degraded';
    if (incomingState === 'ok' || incomingState === 'skipped-wg0') return 'ok';
  }

  if (hopIndex === 0) {
    if (!probeResult.ok && probeResult.hops.length === 0 && !probeResult.gateway_probe) {
      return 'fail';
    }
    if (outgoing) {
      const outState = resolveHopProbeState(false, outgoing);
      if (outState === 'skipped-wg0') return 'skipped-wg0';
      if (outState === 'degraded') return 'degraded';
      return 'ok';
    }
    return probeResult.ok ? 'ok' : 'idle';
  }

  return probeResult.ok ? 'ok' : 'idle';
}

export function resolveCanvasEgressNodeState(params: {
  egressMode: Schemas['ChainEgressMode'];
  probeResult: Schemas['ChainProbeResultDTO'] | null;
  probing: boolean;
}): InlineProbeState {
  const { egressMode, probeResult, probing } = params;
  if (egressMode === 'blackhole') return 'idle';
  if (probing) return 'probing';
  if (!probeResult) return 'idle';

  if (probeResult.gateway_probe) {
    return resolveEgressProbeState(false, probeResult.gateway_probe);
  }
  if (probeResult.ok) return 'ok';
  return probeResult.hops.some((h) => !h.ok && !h.skipped) ? 'skipped-fail' : 'fail';
}
