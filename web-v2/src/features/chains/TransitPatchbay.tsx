import { useEffect, useMemo, useRef, useState } from 'react';
import type { ChainDTO, ChainProbeResultDTO, GatewayDTO, NodeDTO } from '../../api/types';
import { BentoDrillButton } from '../../components/ui';
import { cn } from '../../lib/cn';
import type { ChainDraft, GraphAnalysis } from './graphValidation';
import { analyzeChainDraft, draftFromChain } from './graphValidation';
import type { PatchbayMode } from './patchbayGeometry';
import { resolvePatchbayMode } from './patchbayGeometry';
import type { PatchbayHopSpec } from './WrappingPatchbay';
import { WrappingPatchbay } from './WrappingPatchbay';

export interface TransitPatchbayProps {
  chain?: ChainDTO | null;
  draft?: ChainDraft | null;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  probeResult?: ChainProbeResultDTO | null;
  analysis?: GraphAnalysis;
  title?: string;
  onInspect?: () => void;
  animatePulse?: boolean;
  modeOverride?: PatchbayMode;
  maxPerRowOverride?: number;
  draggingHopIndex?: number | null;
  dropTargetHopIndex?: number | null;
  className?: string;
}

export function TransitPatchbay({
  chain,
  draft,
  nodes,
  gateways,
  probeResult,
  analysis: providedAnalysis,
  title,
  onInspect,
  animatePulse = false,
  modeOverride,
  maxPerRowOverride,
  draggingHopIndex = null,
  dropTargetHopIndex = null,
  className,
}: TransitPatchbayProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [measuredWidth, setMeasuredWidth] = useState<number>(1080);

  useEffect(() => {
    const el = containerRef.current;
    if (!el || modeOverride) return;

    const updateWidth = () => {
      const next = el.clientWidth;
      if (next > 0) {
        setMeasuredWidth(next);
      }
    };

    updateWidth();
    if (typeof ResizeObserver === 'function') {
      const observer = new ResizeObserver((entries) => {
        for (const entry of entries) {
          if (entry.contentRect.width > 0) {
            setMeasuredWidth(entry.contentRect.width);
          }
        }
      });
      observer.observe(el);
      return () => observer.disconnect();
    }
    return undefined;
  }, [modeOverride]);

  const effectiveDraft = useMemo(() => {
    if (draft) return draft;
    if (chain) return draftFromChain(chain);
    return null;
  }, [chain, draft]);

  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const gatewaysById = useMemo(() => new Map(gateways.map((g) => [g.id, g])), [gateways]);

  const analysis = useMemo(() => {
    if (providedAnalysis) return providedAnalysis;
    if (!effectiveDraft) return null;
    return analyzeChainDraft(effectiveDraft, {
      nodes,
      gateways,
      editingChainId: chain?.id ?? null,
    });
  }, [providedAnalysis, effectiveDraft, nodes, gateways, chain?.id]);

  if (!effectiveDraft || !analysis) {
    return null;
  }

  const hopSpecs: PatchbayHopSpec[] = effectiveDraft.hops.map((hop, idx) => {
    const chainHop = chain?.hops.find((h) => h.hop_order === idx);
    return {
      key: hop.clientKey,
      hopIndex: idx,
      kind: hop.kind,
      nodeId: hop.nodeId,
      gatewayId: hop.gatewayId,
      transitFamily: hop.transitFamily,
      role: analysis.hopRoles[idx] ?? 'egress',
      fallbackName: hop.kind === 'node' ? chainHop?.node_name : chainHop?.gateway_name,
    };
  });

  const resolvedLayout = modeOverride
    ? {
        mode: modeOverride,
        maxPerRow: maxPerRowOverride ?? (modeOverride === 'tablet' ? 3 : modeOverride === 'mobile' ? 1 : 5),
      }
    : resolvePatchbayMode(measuredWidth);

  const headingTitle = title ?? (chain ? `Selected Chain Topology · ${chain.name}` : 'Live Topology Preview');

  const egressSummary =
    effectiveDraft.egressMode === 'blackhole'
      ? 'Blackhole Egress'
      : effectiveDraft.egressMode === 'gateway'
        ? `Gateway Egress${
            effectiveDraft.gatewayId !== null && gatewaysById.has(effectiveDraft.gatewayId)
              ? ` (${gatewaysById.get(effectiveDraft.gatewayId)?.name})`
              : ''
          }`
        : 'Direct Egress';

  const termSummary =
    analysis.terminatingHopIdx >= 0
      ? `Terminating Hop ${analysis.terminatingHopIdx}${
          analysis.terminatingNode ? ` (${analysis.terminatingNode.name})` : ''
        }`
      : 'No Terminating Hop';

  return (
    <section
      ref={containerRef}
      aria-label={headingTitle}
      data-testid="transit-patchbay"
      className={cn(
        'waygate-card flex flex-col gap-3 rounded-[16px] border border-white/8 bg-[#0D0D14] p-4 md:p-5',
        className,
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 translate="no" className="type-heading-display text-[#F8FAFC]">
          {headingTitle}
        </h2>

        <div className="flex flex-wrap items-center gap-3">
          <span className="type-meta text-[#A0A4B8]">
            Roles: Entry Relay → Client Termination (Traffic Accounting) → Egress
          </span>
          {onInspect ? (
            <BentoDrillButton
              onClick={onInspect}
              aria-label={`Inspect ${effectiveDraft.name || 'chain'} topology`}
            />
          ) : null}
        </div>
      </div>

      <WrappingPatchbay
        entryPort={effectiveDraft.entryPort}
        egressMode={effectiveDraft.egressMode}
        egressGatewayId={effectiveDraft.gatewayId}
        hops={hopSpecs}
        nodesById={nodesById}
        gatewaysById={gatewaysById}
        probeResult={probeResult}
        mode={resolvedLayout.mode}
        maxPerRow={maxPerRowOverride ?? resolvedLayout.maxPerRow}
        animatePulse={animatePulse}
        draggingHopIndex={draggingHopIndex}
        dropTargetHopIndex={dropTargetHopIndex}
      />

      <p translate="no" className="type-mono-sm text-[#8B8FA3]">
        Selected: {effectiveDraft.name || 'draft'} · Entry{' '}
        {effectiveDraft.entryPort > 0 ? `:${effectiveDraft.entryPort}` : ':Auto'} → {termSummary} →{' '}
        {egressSummary}
      </p>
    </section>
  );
}
