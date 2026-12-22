import type {
  ChainEgressMode,
  ChainHopProbeResultDTO,
  ChainHopTransitFamily,
  ChainProbeResultDTO,
} from '@/api/types';
import type { ChainHopRole } from './chainDraft';
import {
  findInterHopProbe,
  formatHopProbeFamily,
  formatTransitFamilyLabel,
  type InlineProbeState,
  resolveEgressProbeState,
  resolveHopProbeState,
} from './probeStates';

export interface PatchbayHopSpec {
  key: string;
  hopIndex: number;
  kind: 'node' | 'gateway';
  nodeId: number | null;
  gatewayId: number | null;
  transitFamily: ChainHopTransitFamily;
  transitInboundTag?: string;
  role: ChainHopRole;
  fallbackName?: string;
}

export interface EdgePillView {
  label: string;
  strokeColor: string;
  dashed: boolean;
  pillClass: string;
  probeState: InlineProbeState;
  probeHopAttr: string;
}

export interface EdgePillLabels {
  probing: string;
  failedShort: string;
  timeout: string;
  skipped: string;
  skippedFail: string;
  privateOverlay: string;
  unitMs?: string;
}

export function getEdgePillView(
  edgeIndex: number,
  hops: PatchbayHopSpec[],
  egressMode: ChainEgressMode,
  probeResult: ChainProbeResultDTO | null | undefined,
  probing: boolean,
  labels: EdgePillLabels,
): EdgePillView {
  const unitMs = labels.unitMs ?? 'ms';
  if (edgeIndex === 0) {
    return {
      label: '',
      strokeColor: probing ? 'var(--color-series-teal)' : 'var(--color-accent-signal)',
      dashed: false,
      pillClass: 'border-line-rim text-fg-secondary',
      probeState: probing ? 'probing' : 'idle',
      probeHopAttr: 'entry',
    };
  }

  const isEgressEdge = edgeIndex === hops.length;
  if (isEgressEdge) {
    if (egressMode === 'blackhole') {
      return {
        label: '',
        strokeColor: 'var(--color-line-control)',
        dashed: false,
        pillClass: 'border-line-rim text-fg-secondary',
        probeState: 'idle',
        probeHopAttr: 'egress',
      };
    }

    const gwProbe = probeResult?.gateway_probe;
    const egressState = resolveEgressProbeState(probing, gwProbe);
    if (egressState === 'probing') {
      return {
        label: labels.probing,
        strokeColor: 'var(--color-series-teal)',
        dashed: false,
        pillClass: 'border-series-teal/50 text-series-teal',
        probeState: 'probing',
        probeHopAttr: 'egress',
      };
    }
    if (egressState === 'ok' && gwProbe) {
      return {
        label: `${gwProbe.rtt_ms} ${unitMs} ✓`,
        strokeColor: 'var(--color-ok)',
        dashed: false,
        pillClass: 'border-ok/50 text-ok',
        probeState: 'ok',
        probeHopAttr: 'egress',
      };
    }
    if (egressState === 'degraded' && gwProbe) {
      return {
        label: `${gwProbe.rtt_ms} ${unitMs} ⚠`,
        strokeColor: 'var(--color-warn)',
        dashed: false,
        pillClass: 'border-warn/50 text-warn',
        probeState: 'degraded',
        probeHopAttr: 'egress',
      };
    }
    if (egressState === 'skipped-fail') {
      return {
        label: labels.skippedFail,
        strokeColor: 'var(--color-warn)',
        dashed: true,
        pillClass: 'border-warn/50 text-warn',
        probeState: 'skipped-fail',
        probeHopAttr: 'egress',
      };
    }
    if (egressState === 'fail') {
      return {
        label: labels.failedShort,
        strokeColor: 'var(--color-crit)',
        dashed: true,
        pillClass: 'border-crit/60 text-crit',
        probeState: 'fail',
        probeHopAttr: 'egress',
      };
    }

    return {
      label: '',
      strokeColor: 'var(--color-ok)',
      dashed: false,
      pillClass: 'border-ok/40 text-ok',
      probeState: 'idle',
      probeHopAttr: 'egress',
    };
  }

  // Inter-hop edge: connects Hop (edgeIndex - 1) -> Hop (edgeIndex)
  const targetHop = hops[edgeIndex];
  const rawFamily = targetHop?.transitFamily ?? 'ipv4';
  const family = formatTransitFamilyLabel(rawFamily, labels.privateOverlay);
  const hopProbe: ChainHopProbeResultDTO | undefined = findInterHopProbe(probeResult, edgeIndex);
  const hopState = resolveHopProbeState(probing, hopProbe);

  if (hopState === 'probing') {
    return {
      label: `${family} · ${labels.probing}`,
      strokeColor: 'var(--color-series-teal)',
      dashed: false,
      pillClass: 'border-series-teal/50 text-series-teal',
      probeState: 'probing',
      probeHopAttr: String(edgeIndex - 1),
    };
  }

  if (hopState === 'idle' || !hopProbe) {
    return {
      label: family,
      strokeColor: 'var(--color-accent-signal)',
      dashed: false,
      pillClass: 'border-line-rim text-fg-secondary',
      probeState: 'idle',
      probeHopAttr: String(edgeIndex - 1),
    };
  }

  if (hopState === 'fail') {
    return {
      label: `${family} · ${labels.timeout} ✗`,
      strokeColor: 'var(--color-crit)',
      dashed: true,
      pillClass: 'border-crit/60 text-crit',
      probeState: 'fail',
      probeHopAttr: String(edgeIndex - 1),
    };
  }

  if (hopState === 'skipped-fail') {
    return {
      label: `${family} · ${labels.skippedFail}`,
      strokeColor: 'var(--color-warn)',
      dashed: true,
      pillClass: 'border-warn/50 text-warn',
      probeState: 'skipped-fail',
      probeHopAttr: String(edgeIndex - 1),
    };
  }

  if (hopState === 'skipped-wg0') {
    return {
      label:
        hopProbe.rtt_ms > 0 ? `${family} · ${hopProbe.rtt_ms} ${unitMs} ✓` : `${family} · ${labels.skipped}`,
      strokeColor: 'var(--color-accent-signal)',
      dashed: false,
      pillClass: hopProbe.rtt_ms > 0 ? 'border-ok/50 text-ok' : 'border-warn/45 text-warn',
      probeState: 'skipped-wg0',
      probeHopAttr: String(edgeIndex - 1),
    };
  }

  if (hopState === 'degraded') {
    const famLabel = formatHopProbeFamily(rawFamily, hopProbe, labels.privateOverlay);
    return {
      label: `${famLabel} · ${hopProbe.rtt_ms} ${unitMs} ⚠`,
      strokeColor: 'var(--color-warn)',
      dashed: false,
      pillClass: 'border-warn/50 text-warn',
      probeState: 'degraded',
      probeHopAttr: String(edgeIndex - 1),
    };
  }

  return {
    label: `${family} · ${hopProbe.rtt_ms} ${unitMs} ✓`,
    strokeColor: 'var(--color-ok)',
    dashed: false,
    pillClass: 'border-ok/50 text-ok',
    probeState: 'ok',
    probeHopAttr: String(edgeIndex - 1),
  };
}
