import { Fragment, useMemo } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Chevron, CloseIcon, Pill, Select, StatusCrit } from '@/common/ui';
import { useI18n } from '@/i18n';
import { type CanvasEdgeView, resolveCanvasHopProbeState } from '../model/canvasProbeView';
import {
  type ChainDraft,
  type ChainHopDraft,
  type GraphAnalysis,
  getNodeCoreType,
  isHAProxySourceHop,
  isWg0ForbiddenAt,
} from '../model/chainDraft';
import { formatHopMetadataLine } from '../model/chainEntryPort';
import { formatLocalizedChainIssue } from '../model/graphSummary';
import { getHopGatewayOptions, getHopNodeOptions } from '../model/graphValidation';
import { buildHopAfterKindChange } from '../model/hopOptions';
import { getHopTransitInboundControlState } from '../model/hopTransitInboundControl';
import { type InlineProbeState, stateToDataAttr } from '../model/probeStates';
import { getNodeTransitInbounds } from '../model/transitInboundValidation';
import { CanvasHopPoolFields } from './CanvasHopPoolFields';
import { CanvasHopTargetSelect } from './CanvasHopTargetSelect';
import { CanvasHopTransitInboundSelect } from './CanvasHopTransitInboundSelect';
import { MobileEdgeConnector, MobileEgressCard, MobileEntryCard } from './ChainMobileChrome';

export interface ChainMobileHopListProps {
  draft: ChainDraft;
  analysis: GraphAnalysis;
  nodes: Schemas['NodeDTO'][];
  gateways: Schemas['GatewayDTO'][];
  probeResult: Schemas['ChainProbeResultDTO'] | null;
  probing: boolean;
  entryDisplay: string;
  entryTooltip: string;
  entryIsDefault: boolean;
  edgeViews: readonly CanvasEdgeView[];
  egressNodeState: InlineProbeState;
  egressLabel: string;
  egressIp?: string;
  creatingTransitNodeId?: number | null;
  onHopChange: (index: number, next: ChainHopDraft) => void;
  onMoveLeft: (index: number) => void;
  onMoveRight: (index: number) => void;
  onRemoveHop: (index: number) => void;
  onCreateCompatibleTransit?: (nodeId: number) => void;
  canMutate?: boolean;
}

const MOBILE_CONTROL_BTN_CLASS =
  'grid size-11 place-items-center rounded-md border border-line-control bg-elevated text-fg transition-colors hover:border-line-rim hover:bg-elevated-hover disabled:cursor-not-allowed disabled:border-line-hairline disabled:text-fg-secondary disabled:opacity-40';

export function ChainMobileHopList({
  draft,
  analysis,
  nodes,
  gateways,
  probeResult,
  probing,
  entryDisplay,
  entryTooltip,
  entryIsDefault,
  edgeViews,
  egressNodeState,
  egressLabel,
  egressIp,
  creatingTransitNodeId = null,
  onHopChange,
  onMoveLeft,
  onMoveRight,
  onRemoveHop,
  onCreateCompatibleTransit,
  canMutate = true,
}: ChainMobileHopListProps) {
  const { t } = useI18n();
  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);

  return (
    <div data-testid="chain-mobile-hop-list" className="flex flex-col gap-1">
      <MobileEntryCard
        entryDisplay={entryDisplay}
        entryTooltip={entryTooltip}
        entryIsDefault={entryIsDefault}
      />

      {draft.hops.map((hop, idx) => {
        const role = analysis.hopRoles[idx] ?? 'egress';
        const isTerminating = role === 'client_termination';
        const isBlackhole = draft.egressMode === 'blackhole' && idx === draft.hops.length - 1;
        const hopProbeState = resolveCanvasHopProbeState({ hopIndex: idx, probeResult, probing });
        const hopIssues = analysis.issues.filter((issue) => issue.hopIndex === idx);
        const nodeOptions = getHopNodeOptions(idx, draft, nodes, {
          unconfiguredCoreReason: t('chains.nodeCoreNotConfiguredHint'),
        });
        const gatewayOptions = getHopGatewayOptions(idx, draft, gateways);
        const selectedNode =
          hop.kind === 'node' && hop.nodeId !== null ? nodesById.get(hop.nodeId) : undefined;
        const selectedGateway =
          hop.kind === 'gateway' && hop.gatewayId !== null
            ? gateways.find((g) => g.id === hop.gatewayId)
            : undefined;
        const coreType = getNodeCoreType(selectedNode);
        const wg0BlockedByGateway = isWg0ForbiddenAt(draft.hops, idx);
        const recommendIpv6 = hop.kind === 'node' && isHAProxySourceHop(draft.hops, idx, nodesById);
        const prevHop = idx > 0 ? draft.hops[idx - 1] : undefined;
        const prevNode =
          prevHop?.kind === 'node' && prevHop.nodeId !== null ? nodesById.get(prevHop.nodeId) : undefined;
        const transitInbounds = getNodeTransitInbounds(selectedNode);
        const {
          effective: effectiveTransit,
          showSelect: showTransitInboundSelect,
          showFallbackSelect,
          showCreateAction: showCreateCompatibleAction,
          effectivePrimaryTag,
        } = getHopTransitInboundControlState({
          index: idx,
          isTerminating,
          hopKind: hop.kind,
          transitFamily: hop.transitFamily,
          transitInboundTag: hop.transitInboundTag,
          fallbackTransitInboundTag: hop.fallbackTransitInboundTag,
          transitInboundsCount: transitInbounds.length,
          prevNode,
          selectedNode,
          hasCreateHandler: Boolean(onCreateCompatibleTransit),
        });

        const roleLabel =
          role === 'client_termination'
            ? t('chains.clientTermination')
            : role === 'entry_relay'
              ? t('chains.entryRelay')
              : isBlackhole
                ? t('chains.egressDropRole')
                : t('chains.egressRole');

        const metadataLine = formatHopMetadataLine({
          selectedNode,
          selectedGateway,
          hopIndex: idx,
          entryPort: draft.entryPort,
          role,
          clientInboundTag: draft.clientInboundTag,
          transitInboundTag: hop.transitInboundTag,
          prevNode,
          transitFamily: hop.transitFamily,
        });

        const handleKindChange = (nextKind: Schemas['ChainHopKind']) => {
          if (idx === 0 || nextKind === hop.kind) return;
          onHopChange(idx, buildHopAfterKindChange(hop, nextKind, nodeOptions, gatewayOptions));
        };

        return (
          <Fragment key={hop.clientKey}>
            <MobileEdgeConnector edgeView={edgeViews[idx]!} />

            <div
              data-testid={`canvas-hop-node-${idx}`}
              data-role={role}
              data-terminating={isTerminating ? 'true' : 'false'}
              data-probe-state={stateToDataAttr(hopProbeState)}
              className={cn(
                'relative flex flex-col gap-3 overflow-hidden rounded-lg border bg-capsule p-3.5',
                hopProbeState === 'fail'
                  ? 'border-crit bg-crit-tint/20'
                  : hopIssues.length > 0
                    ? 'border-crit/70'
                    : hopProbeState === 'ok'
                      ? 'border-ok/45'
                      : hopProbeState === 'degraded'
                        ? 'border-warn/45'
                        : 'border-line-hairline',
              )}
            >
              {isTerminating ? (
                <span
                  aria-hidden="true"
                  data-testid="terminating-top-accent"
                  className="absolute inset-x-0 top-0 h-[2px] bg-series-teal"
                />
              ) : null}

              <div className="flex items-center justify-between gap-2">
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                  <span
                    className={cn(
                      'type-mono-sm shrink-0 font-semibold',
                      isTerminating ? 'text-accent-signal' : 'text-fg',
                    )}
                  >
                    {t('chains.hopBadge', { index: idx })}
                  </span>
                  <Pill
                    size="xs"
                    data-testid={`canvas-hop-role-${idx}`}
                    icon={
                      isTerminating ? (
                        <span aria-hidden="true" className="size-1.5 rounded-full bg-series-teal" />
                      ) : undefined
                    }
                    className={cn(
                      'border-transparent',
                      isTerminating ? 'bg-teal-tint text-series-teal' : 'bg-muted-tint text-fg-secondary',
                    )}
                  >
                    {roleLabel}
                  </Pill>
                </div>

                <div className="flex shrink-0 items-center gap-1.5">
                  <button
                    type="button"
                    disabled={!canMutate || idx === 0}
                    aria-label={t('chains.moveHopUpAria', { index: idx })}
                    onClick={() => onMoveLeft(idx)}
                    className={MOBILE_CONTROL_BTN_CLASS}
                  >
                    <Chevron direction="up" size={16} />
                  </button>
                  <button
                    type="button"
                    disabled={!canMutate || idx === draft.hops.length - 1}
                    aria-label={t('chains.moveHopDownAria', { index: idx })}
                    onClick={() => onMoveRight(idx)}
                    className={MOBILE_CONTROL_BTN_CLASS}
                  >
                    <Chevron direction="down" size={16} />
                  </button>
                  <button
                    type="button"
                    disabled={!canMutate || draft.hops.length <= 1}
                    aria-label={t('chains.removeHopAria', { index: idx })}
                    onClick={() => onRemoveHop(idx)}
                    className={cn(
                      MOBILE_CONTROL_BTN_CLASS,
                      'text-crit/85 hover:border-crit/60 hover:bg-crit-tint hover:text-crit',
                    )}
                  >
                    <CloseIcon size={15} />
                  </button>
                </div>
              </div>

              <CanvasHopTargetSelect
                canMutate={canMutate}
                hop={hop}
                index={idx}
                isBlackhole={isBlackhole}
                coreType={coreType}
                hasError={hopIssues.length > 0}
                nodeOptions={nodeOptions}
                gatewayOptions={gatewayOptions}
                onKindChange={handleKindChange}
                onSelectNode={(nodeId) =>
                  onHopChange(idx, { ...hop, nodeId, transitInboundTag: '', fallbackTransitInboundTag: '' })
                }
                onSelectGateway={(gatewayId) =>
                  onHopChange(idx, {
                    ...hop,
                    gatewayId,
                    transitInboundTag: '',
                    fallbackTransitInboundTag: '',
                  })
                }
              />

              <span translate="no" className="type-mono-sm break-all text-fg-muted">
                {metadataLine}
              </span>

              <div className="flex items-center justify-between gap-3 border-t border-line-divider pt-2.5">
                <span className="type-meta shrink-0 text-fg-secondary">{t('chains.transitLabel')}</span>
                {idx === 0 ? (
                  <Pill size="xs" className="mono border-line-hairline bg-input text-fg-muted">
                    {t('chains.entryHopBadge')}
                  </Pill>
                ) : hop.kind === 'gateway' ? (
                  <Pill size="xs" translate="no" className="mono border-line-hairline bg-input text-fg-muted">
                    auto
                  </Pill>
                ) : (
                  <div className="min-w-0 flex-1">
                    <Select
                      id={`hop-transit-${idx}`}
                      disabled={!canMutate}
                      ariaLabel={`${t('chains.transitLabel')} ${t('chains.hopBadge', { index: idx })}`}
                      value={hop.transitFamily}
                      onValueChange={(nextVal) =>
                        onHopChange(idx, {
                          ...hop,
                          transitFamily: nextVal as Schemas['ChainHopTransitFamily'],
                          transitInboundTag: nextVal === 'wg0' ? '' : hop.transitInboundTag,
                          fallbackTransitInboundTag: nextVal === 'wg0' ? '' : hop.fallbackTransitInboundTag,
                        })
                      }
                    >
                      <option value="ipv4">ipv4</option>
                      <option value="ipv6">ipv6</option>
                      <option value="ipv6_prefer">ipv6_prefer</option>
                      <option value="ipv4_prefer">ipv4_prefer</option>
                      <option value="wg0" disabled={wg0BlockedByGateway}>
                        {wg0BlockedByGateway
                          ? t('chains.wg0UnavailableOption')
                          : t('chains.transitPrivateOverlay')}
                      </option>
                    </Select>
                  </div>
                )}
              </div>

              {showTransitInboundSelect ? (
                <CanvasHopTransitInboundSelect
                  canMutate={canMutate}
                  index={idx}
                  value={hop.transitInboundTag}
                  fallbackValue={hop.fallbackTransitInboundTag}
                  transitInbounds={transitInbounds}
                  resolvedInbound={effectiveTransit.descriptor}
                  isAutoFallback={effectiveTransit.isAutoFallback}
                  prevCoreType={prevNode ? getNodeCoreType(prevNode) : undefined}
                  showFallbackSelect={showFallbackSelect}
                  effectivePrimaryTag={effectivePrimaryTag}
                  showCreateCompatibleAction={showCreateCompatibleAction}
                  creatingCompatible={selectedNode !== undefined && creatingTransitNodeId === selectedNode.id}
                  onChange={(nextTag) =>
                    onHopChange(idx, {
                      ...hop,
                      transitInboundTag: nextTag,
                      fallbackTransitInboundTag:
                        nextTag !== '' && nextTag === hop.fallbackTransitInboundTag
                          ? ''
                          : hop.fallbackTransitInboundTag,
                    })
                  }
                  onFallbackChange={(nextTag) =>
                    onHopChange(idx, { ...hop, fallbackTransitInboundTag: nextTag })
                  }
                  onCreateCompatible={
                    selectedNode && onCreateCompatibleTransit
                      ? () => onCreateCompatibleTransit(selectedNode.id)
                      : undefined
                  }
                />
              ) : null}

              <CanvasHopPoolFields index={idx} hop={hop} canMutate={canMutate} onChange={onHopChange} />

              {recommendIpv6 ? (
                <Pill size="xs" className="w-fit border-info/35 bg-info-tint text-info">
                  {t('chains.recommendedIpv6Badge')}
                </Pill>
              ) : null}

              {hopProbeState === 'fail' ? (
                <div
                  data-testid={`canvas-hop-probe-fail-${idx}`}
                  className="inline-flex items-center gap-1 rounded-sm border border-crit/45 bg-crit-tint px-2 py-1 text-[0.75rem] font-medium text-crit"
                >
                  <StatusCrit size={12} className="shrink-0" />
                  <span>{t('chains.probeStatusFailed')}</span>
                </div>
              ) : null}

              {hopIssues.length > 0 ? (
                <div className="flex flex-col gap-0.5" role="alert">
                  {hopIssues.map((issue, issueIdx) => (
                    <p key={issueIdx} className="type-meta leading-snug text-crit">
                      {formatLocalizedChainIssue(issue, t) ?? issue.message}
                    </p>
                  ))}
                </div>
              ) : null}
            </div>
          </Fragment>
        );
      })}

      <MobileEdgeConnector edgeView={edgeViews[draft.hops.length]!} />

      <MobileEgressCard
        egressMode={draft.egressMode}
        egressNodeState={egressNodeState}
        egressLabel={egressLabel}
        egressIp={egressIp}
      />
    </div>
  );
}
