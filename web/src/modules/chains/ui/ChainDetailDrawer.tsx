import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  CoreIcon,
  DetailList,
  DetailMetricGrid,
  DetailRow,
  DetailSection,
  DetailTimestampTile,
  EgressBlackhole,
  EntityDetailDrawer,
  Globe,
  InlineAlertBanner,
  InsetMiniTile,
  NavGateways,
  Pill,
  Probe,
  ProtocolBadge,
  StatusBadge,
  getCoreDisplayName,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainProbeError } from '../hooks/useChainProbes';
import { formatProbeFailureDiagnostic } from '../model/canvasProbeView';
import { resolveChainHopProtocols } from '../model/chainProtocols';
import { formatChainEntryPortSummary, resolveChainEntryPort } from '../model/chainEntryPort';
import {
  computeTotalProbeRtt,
  isProbeResultDegraded,
  summarizeDegradedProbeError,
} from '../model/probeStates';

function RouteFlowArrow({ tone = 'default' }: { tone?: 'default' | 'gateway' | 'direct' | 'blackhole' }) {
  const toneClass =
    tone === 'gateway'
      ? 'text-series-orchid/70'
      : tone === 'direct'
        ? 'text-ok/70'
        : tone === 'blackhole'
          ? 'text-crit/70'
          : 'text-fg-muted/65';

  return (
    <div aria-hidden="true" className={cn('flex h-5 items-center justify-center', toneClass)}>
      <svg width="12" height="18" viewBox="0 0 12 18" fill="none">
        <path d="M6 1V14" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
        <path
          d="M2.75 11.25L6 14.75L9.25 11.25"
          stroke="currentColor"
          strokeWidth="1.5"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </svg>
    </div>
  );
}

export interface ChainDetailDrawerProps {
  chain: Schemas['ChainDTO'] | null;
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>;
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>;
  subCount: number | null;
  probeResult?: Schemas['ChainProbeResultDTO'];
  probeError?: ChainProbeError;
  probing?: boolean;
  canMutate?: boolean;
  onClose: () => void;
  onProbe?: (chainId: number) => void;
  onOpenEditor: (chainId: number) => void;
}

export function ChainDetailDrawer({
  chain,
  nodesById,
  gatewaysById,
  subCount,
  probeResult,
  probeError,
  probing = false,
  canMutate = true,
  onClose,
  onProbe,
  onOpenEditor,
}: ChainDetailDrawerProps) {
  const { t } = useI18n();

  const sortedHops = chain ? [...chain.hops].sort((a, b) => a.hop_order - b.hop_order) : [];
  const hopProtocols = chain ? resolveChainHopProtocols(chain, nodesById, gatewaysById) : [];
  const entryPortSummary = chain
    ? formatChainEntryPortSummary(
        resolveChainEntryPort({
          entryPort: chain.entry_port,
          hops: chain.hops,
          nodesById,
          clientInboundTag: chain.client_inbound_tag,
        }),
        t('chains.entryPortDefaultTag'),
      )
    : '—';

  const liveTotalRtt = probeResult ? computeTotalProbeRtt(probeResult) : null;
  const liveDegraded = probeResult ? isProbeResultDegraded(probeResult) : false;
  const liveError =
    probeError?.message ||
    (probeResult && !probeResult.ok ? formatProbeFailureDiagnostic(probeResult) : '') ||
    (probeResult && liveDegraded ? summarizeDegradedProbeError(probeResult) : '');

  const effectiveError = liveError || chain?.last_probe_error || '';
  const probeStatus: 'none' | 'ok' | 'degraded' | 'failed' = probeError
    ? 'failed'
    : probeResult
      ? !probeResult.ok
        ? 'failed'
        : liveDegraded
          ? 'degraded'
          : 'ok'
      : chain?.last_probe_status === 'ok'
        ? 'ok'
        : chain?.last_probe_status === 'degraded'
          ? 'degraded'
          : chain?.last_probe_status === 'failed'
            ? 'failed'
            : 'none';

  const probeRttMs = liveTotalRtt ?? (chain?.last_probe_rtt_ms ? chain.last_probe_rtt_ms : null);
  const probeTileTone: 'default' | 'ok' | 'warn' | 'crit' =
    probeStatus === 'ok'
      ? 'ok'
      : probeStatus === 'degraded'
        ? 'warn'
        : probeStatus === 'failed'
          ? 'crit'
          : 'default';

  const egressGateway =
    chain?.egress_mode === 'gateway' && chain.gateway_id
      ? (gatewaysById.get(chain.gateway_id) ?? null)
      : null;
  const isGatewayEgress = Boolean(chain?.egress_mode === 'gateway' && chain.gateway_id);
  const egressGatewayId = isGatewayEgress ? chain!.gateway_id! : null;
  const egressGatewayName = egressGateway?.name || (egressGatewayId ? `#${egressGatewayId}` : '');

  return (
    <EntityDetailDrawer
      open={Boolean(chain)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={520}
      title={chain?.name ?? ''}
      subtitle={chain?.label || undefined}
      testId="chain-detail-drawer"
      editTestId="chain-detail-edit-button"
      onEdit={chain && canMutate ? () => onOpenEditor(chain.id) : undefined}
      editLabel={t('chains.detail.editChain')}
      leadingActions={
        chain ? (
          <>
            {canMutate && onProbe ? (
              <Button
                type="button"
                variant="secondary"
                size="md"
                leftIcon={<Probe size={14} />}
                loading={probing}
                onClick={() => onProbe(chain.id)}
              >
                {probing ? t('chains.probingStatus') : t('chains.rowActionProbe')}
              </Button>
            ) : null}
            {!canMutate ? (
              <Button type="button" variant="secondary" size="md" onClick={() => onOpenEditor(chain.id)}>
                {t('chains.detail.openCanvas')}
              </Button>
            ) : null}
          </>
        ) : undefined
      }
      badges={
        chain ? (
          <>
            <StatusBadge
              variant={chain.enabled ? 'active' : 'disabled'}
              label={chain.enabled ? t('common.enabled') : t('common.disabled')}
              size="sm"
            />
            {subCount !== null ? (
              <Pill size="sm" className="bg-capsule text-fg-secondary tabular-nums">
                {t('chains.detail.tileSubscriptions')}: {subCount}
              </Pill>
            ) : null}
          </>
        ) : undefined
      }
      banner={
        chain && effectiveError && (probeStatus === 'failed' || probeStatus === 'degraded') ? (
          <InlineAlertBanner
            severity={probeStatus === 'failed' ? 'error' : 'warning'}
            title={t('chains.detail.probeErrorTitle')}
            message={effectiveError}
          />
        ) : undefined
      }
    >
      {chain ? (
        <>
          <DetailMetricGrid>
            <InsetMiniTile
              label={t('chains.detail.tileProbeRtt')}
              value={
                probeRttMs !== null && probeRttMs > 0
                  ? `${probeRttMs} ${t('common.unitMs')}`
                  : probeStatus === 'failed'
                    ? t('chains.probeFailedShort')
                    : t('chains.notProbed')
              }
              tone={probeTileTone}
            />
            <DetailTimestampTile
              label={t('chains.detail.fieldLastProbe')}
              iso={chain.last_probe_at}
              fallback={t('chains.notProbed')}
            />
          </DetailMetricGrid>

          <DetailSection title={t('chains.detail.sectionRoute')}>
            <ul className="m-0 flex list-none flex-col p-0">
              {sortedHops.map((hop, idx) => {
                const isGateway = hop.kind === 'gateway';
                const node = hop.node_id ? nodesById.get(hop.node_id) : undefined;
                const gw = hop.gateway_id ? gatewaysById.get(hop.gateway_id) : undefined;
                const hopTitle = isGateway
                  ? hop.gateway_name || gw?.name || `#${hop.gateway_id ?? '?'}`
                  : hop.node_name || node?.name || `#${hop.node_id ?? '?'}`;
                const coreType = node?.core_type || 'none';
                const protocols = hopProtocols[idx] ?? [];

                const hopBody = (
                  <>
                    <div className="flex min-w-0 items-center gap-2.5">
                      <span className="inline-grid size-6 shrink-0 place-items-center rounded-sm border border-line-hairline bg-elevated">
                        {isGateway ? (
                          <NavGateways
                            size={13}
                            className="text-series-orchid"
                            title={t('chains.egressGateway')}
                          />
                        ) : (
                          <CoreIcon coreType={coreType} size={13} title={getCoreDisplayName(coreType)} />
                        )}
                      </span>
                      <div className="flex min-w-0 flex-col gap-0.5">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span
                            translate="no"
                            className="type-table truncate font-medium text-fg group-hover:text-accent-signal"
                          >
                            {hopTitle}
                          </span>
                          {hop.pool_group ? (
                            <Pill
                              size="xs"
                              className="mono border-transparent bg-accent-tint text-accent-signal"
                            >
                              {hop.pool_group}
                              {hop.pool_strategy ? ` · ${hop.pool_strategy}` : ''}
                            </Pill>
                          ) : null}
                        </div>
                        {hop.fallback_transit_inbound_tag ? (
                          <span className="type-meta text-fg-muted">
                            {t('chains.detail.hopFallbackTag', {
                              tag: hop.fallback_transit_inbound_tag,
                            })}
                          </span>
                        ) : null}
                      </div>
                    </div>

                    {protocols.length > 0 ? (
                      <div className="flex shrink-0 flex-wrap items-center justify-end gap-1">
                        {protocols.map((item) => (
                          <ProtocolBadge
                            key={item.key}
                            protocol={item.protocol}
                            label={
                              item.protocol === 'passthrough' ? t('nodes.transport.l4Passthrough') : undefined
                            }
                            size="xs"
                          />
                        ))}
                      </div>
                    ) : null}
                  </>
                );

                return (
                  <li key={hop.id ?? `${idx}-${hopTitle}`}>
                    {idx > 0 ? <RouteFlowArrow /> : null}
                    {!isGateway && hop.node_id ? (
                      <Link
                        to="/nodes/$id"
                        params={{ id: String(hop.node_id) }}
                        onClick={onClose}
                        title={t('chains.detail.inspectNodeAria', { name: hopTitle })}
                        className="waygate-touch-target group flex items-center justify-between gap-3 rounded-md border border-line-divider bg-input px-3 py-2 transition-colors hover:border-line-control-hover hover:bg-elevated focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
                      >
                        {hopBody}
                      </Link>
                    ) : isGateway && hop.gateway_id ? (
                      <Link
                        to="/gateways"
                        search={{ gateway: String(hop.gateway_id) }}
                        onClick={onClose}
                        title={hopTitle}
                        className="waygate-touch-target group flex items-center justify-between gap-3 rounded-md border border-line-divider bg-input px-3 py-2 transition-colors hover:border-line-control-hover hover:bg-elevated focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
                      >
                        {hopBody}
                      </Link>
                    ) : (
                      <div className="flex items-center justify-between gap-3 rounded-md border border-line-divider bg-input px-3 py-2">
                        {hopBody}
                      </div>
                    )}
                  </li>
                );
              })}

              {egressGatewayId !== null ? (
                <li>
                  {sortedHops.length > 0 ? <RouteFlowArrow tone="gateway" /> : null}
                  <Link
                    to="/gateways"
                    search={{ gateway: String(egressGatewayId) }}
                    onClick={onClose}
                    title={egressGatewayName}
                    className="waygate-touch-target group flex items-center justify-between gap-3 rounded-md border border-series-orchid/25 bg-input px-3 py-2 transition-colors hover:border-series-orchid/50 hover:bg-elevated focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
                  >
                    <div className="flex min-w-0 items-center gap-2.5">
                      <span className="inline-grid size-6 shrink-0 place-items-center rounded-sm border border-series-orchid/25 bg-orchid-tint">
                        <NavGateways
                          size={13}
                          className="text-series-orchid"
                          title={t('chains.egressGateway')}
                        />
                      </span>
                      <span
                        translate="no"
                        className="type-table truncate font-medium text-fg group-hover:text-accent-signal"
                      >
                        {egressGatewayName}
                      </span>
                    </div>
                    {egressGateway ? <ProtocolBadge protocol={egressGateway.protocol} size="xs" /> : null}
                  </Link>
                </li>
              ) : chain.egress_mode === 'blackhole' ? (
                <li>
                  {sortedHops.length > 0 ? <RouteFlowArrow tone="blackhole" /> : null}
                  <div className="flex items-center gap-2.5 rounded-md border border-dashed border-crit/35 bg-input/70 px-3 py-2">
                    <span className="inline-grid size-6 shrink-0 place-items-center rounded-sm border border-crit/25 bg-crit-tint">
                      <EgressBlackhole size={13} className="text-crit" title={t('chains.egressBlackhole')} />
                    </span>
                    <span className="type-table font-medium text-fg-secondary">
                      {t('chains.egressBlackhole')}
                    </span>
                  </div>
                </li>
              ) : (
                <li>
                  {sortedHops.length > 0 ? <RouteFlowArrow tone="direct" /> : null}
                  <div className="flex items-center gap-2.5 rounded-md border border-dashed border-ok/35 bg-input/70 px-3 py-2">
                    <span className="inline-grid size-6 shrink-0 place-items-center rounded-sm border border-ok/25 bg-ok-tint">
                      <Globe size={13} className="text-ok" title={t('chains.egressDirect')} />
                    </span>
                    <span className="type-table font-medium text-fg-secondary">
                      {t('chains.egressDirect')}
                    </span>
                  </div>
                </li>
              )}
            </ul>
          </DetailSection>

          <DetailSection title={t('chains.detail.sectionConfig')}>
            <DetailList>
              <DetailRow label={t('chains.detail.tileEntryPort')} value={entryPortSummary} mono />
              <DetailRow
                label={t('chains.detail.fieldInboundTag')}
                value={chain.client_inbound_tag || t('chains.detail.inboundTagDefault')}
                mono={Boolean(chain.client_inbound_tag)}
              />
            </DetailList>
          </DetailSection>

          <DetailSection title={t('chains.detail.sectionMeta')}>
            <DetailList>
              <DetailRow
                label={t('chains.detail.fieldCreated')}
                value={formatUtcTimestamp(chain.created_at)}
                mono
              />
              <DetailRow
                label={t('chains.detail.fieldUpdated')}
                value={formatUtcTimestamp(chain.updated_at)}
                mono
              />
            </DetailList>
          </DetailSection>
        </>
      ) : null}
    </EntityDetailDrawer>
  );
}
