import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { GatewayHex, HoverPopover, NavNodes, Pill, PillLabel, ProtocolBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainProbeError } from '../hooks/useChainProbes';
import { summarizeProbeFailure } from '../model/canvasProbeView';
import { formatChainRouteParts, getChainProtocolBadges } from '../model/chainProtocols';
import {
  computeTotalProbeRtt,
  isProbeResultDegraded,
  summarizeDegradedProbeError,
} from '../model/probeStates';

const MAX_VISIBLE_PROTOCOLS = 2;

export function ChainProtocolBadges({
  chain,
  nodesById,
  gatewaysById,
}: {
  chain: Schemas['ChainDTO'];
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>;
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>;
}) {
  const { t } = useI18n();
  const badges = getChainProtocolBadges(chain, nodesById, gatewaysById);
  if (badges.length === 0) {
    return <span className="type-mono-sm text-fg-muted">—</span>;
  }

  const visible = badges.slice(0, MAX_VISIBLE_PROTOCOLS);
  const overflowCount = badges.length - visible.length;

  if (overflowCount <= 0) {
    return (
      <div className="flex flex-nowrap items-center gap-1" data-testid={`chain-protocols-${chain.id}`}>
        {visible.map((item) => (
          <ProtocolBadge key={item.key} protocol={item.protocol} size="xs" truncate />
        ))}
      </div>
    );
  }

  return (
    <div className="flex flex-nowrap items-center gap-1" data-testid={`chain-protocols-${chain.id}`}>
      {visible.map((item) => (
        <ProtocolBadge key={item.key} protocol={item.protocol} size="xs" truncate />
      ))}
      <HoverPopover
        side="bottom"
        align="start"
        openDelay={90}
        closeDelay={140}
        contentClassName="w-max min-w-[180px] max-w-[280px] p-2.5"
        contentTestId={`chain-protocols-popover-${chain.id}`}
        onContentClick={(e) => e.stopPropagation()}
        trigger={
          <button
            type="button"
            data-testid={`chain-protocols-overflow-${chain.id}`}
            onClick={(e) => e.stopPropagation()}
            aria-label={`${t('chains.colProtocols')}: +${overflowCount}`}
            className="mono inline-flex h-5 shrink-0 cursor-pointer items-center rounded-sm bg-capsule px-1.5 text-[0.75rem] leading-none font-medium whitespace-nowrap text-fg-secondary transition-colors duration-150 hover:bg-elevated hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
          >
            <PillLabel>{`+${overflowCount}`}</PillLabel>
          </button>
        }
      >
        <div className="mb-1.5 flex items-center justify-between gap-2 border-b border-line-divider pb-1.5">
          <span className="type-header text-fg-secondary">{t('chains.colProtocols')}</span>
          <span className="type-mono-sm text-fg-muted tabular-nums">{badges.length}</span>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          {badges.map((item) => (
            <ProtocolBadge key={item.key} protocol={item.protocol} size="xs" />
          ))}
        </div>
      </HoverPopover>
    </div>
  );
}

export function ChainHopsCell({
  chain,
  nodesById,
  gatewaysById,
}: {
  chain: Schemas['ChainDTO'];
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>;
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>;
}) {
  const { t } = useI18n();
  const route = formatChainRouteParts(chain, nodesById, gatewaysById);
  const blackholeLabel = t('chains.egressBlackhole');
  const routeSummary = route.isBlackhole
    ? [route.fullText, blackholeLabel].filter(Boolean).join(' → ')
    : route.fullText;
  const triggerAriaLabel = routeSummary
    ? `${chain.hops.length} — ${t('chains.colRoute')}: ${routeSummary}`
    : `${chain.hops.length} — ${t('chains.colHops')}`;

  return (
    <HoverPopover
      side="bottom"
      align="start"
      openDelay={90}
      closeDelay={140}
      contentClassName="w-max min-w-[200px] max-w-[300px] p-2.5"
      contentTestId={`chain-hops-popover-${chain.id}`}
      onContentClick={(e) => e.stopPropagation()}
      trigger={
        <button
          type="button"
          data-testid={`chain-hops-${chain.id}`}
          aria-label={triggerAriaLabel}
          onClick={(e) => e.stopPropagation()}
          className="type-mono-sm inline-flex cursor-pointer items-center rounded-sm whitespace-nowrap tabular-nums text-fg underline decoration-line-control/70 decoration-dotted underline-offset-4 transition-colors hover:text-accent-signal hover:decoration-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
        >
          {chain.hops.length}
        </button>
      }
    >
      <div className="mb-1.5 flex items-center justify-between gap-2 border-b border-line-divider pb-1.5">
        <span className="type-header text-fg-secondary">{t('chains.colRoute')}</span>
        <span className="type-mono-sm text-fg-muted tabular-nums">{chain.hops.length}</span>
      </div>
      <ol className="flex flex-col gap-1">
        {route.hopEntries.map((entry, idx) => (
          <li key={entry.id} className="flex items-center gap-2 text-[0.75rem]">
            <span className="type-mono-sm w-4 shrink-0 text-fg-muted tabular-nums">{idx + 1}.</span>
            {entry.kind === 'gateway' ? (
              <GatewayHex size={12} className="shrink-0 text-series-orchid" aria-hidden="true" />
            ) : (
              <NavNodes size={12} className="shrink-0 text-fg-muted" aria-hidden="true" />
            )}
            <span translate="no" className="type-mono-sm truncate text-fg">
              {entry.name}
            </span>
          </li>
        ))}
        {route.egressGatewayName ? (
          <li className="mt-0.5 flex items-center gap-2 border-t border-line-divider pt-1 text-[0.75rem]">
            <span className="type-meta shrink-0 text-fg-muted">{t('chains.colEgress')}:</span>
            <GatewayHex size={12} className="shrink-0 text-series-orchid" aria-hidden="true" />
            <span translate="no" className="type-mono-sm truncate text-fg">
              {route.egressGatewayName}
            </span>
          </li>
        ) : null}
        {route.isBlackhole ? (
          <li className="mt-0.5 flex items-center gap-2 border-t border-line-divider pt-1 text-[0.75rem]">
            <span className="type-meta shrink-0 text-fg-muted">{t('chains.colEgress')}:</span>
            <Pill size="xs" className="border-transparent bg-muted-tint text-fg-secondary">
              {blackholeLabel}
            </Pill>
          </li>
        ) : null}
      </ol>
    </HoverPopover>
  );
}

type PersistedChainProbe = Pick<
  Schemas['ChainDTO'],
  'last_probe_ok' | 'last_probe_status' | 'last_probe_rtt_ms' | 'last_probe_error' | 'last_probe_at'
>;

interface ResolvedLastProbeView {
  status: 'ok' | 'degraded' | 'fail';
  rttMs: number;
  error: string;
  probedAt: string | null;
  egressIp: string | null;
}

function resolveLastProbeView({
  persisted,
  result,
  requestError,
}: {
  persisted?: PersistedChainProbe;
  result?: Schemas['ChainProbeResultDTO'];
  requestError?: ChainProbeError;
}): ResolvedLastProbeView | null {
  if (result) {
    if (result.ok) {
      const degraded = isProbeResultDegraded(result);
      return {
        status: degraded ? 'degraded' : 'ok',
        rttMs: computeTotalProbeRtt(result),
        error: summarizeDegradedProbeError(result),
        probedAt: result.probed_at ?? persisted?.last_probe_at ?? null,
        egressIp: result.gateway_probe?.egress_ip?.trim() || null,
      };
    }

    const failure = summarizeProbeFailure(result, requestError);
    const rawFailErr = failure?.error || result.error || '';
    const failErr =
      failure?.kind === 'hop' && rawFailErr && !rawFailErr.toLowerCase().startsWith('hop ')
        ? `hop ${failure.hopOrder}: ${rawFailErr}`
        : rawFailErr;
    return {
      status: 'fail',
      rttMs: 0,
      error: failErr,
      probedAt: result.probed_at ?? persisted?.last_probe_at ?? null,
      egressIp: null,
    };
  }

  if (requestError) {
    return {
      status: 'fail',
      rttMs: 0,
      error: requestError.message,
      probedAt: null,
      egressIp: null,
    };
  }

  const rawStatus = persisted?.last_probe_status?.trim() || '';
  const hasPersisted =
    Boolean(persisted?.last_probe_at) ||
    rawStatus !== '' ||
    (persisted?.last_probe_ok !== undefined && persisted.last_probe_ok !== null);
  if (!hasPersisted || !persisted) {
    return null;
  }

  const normalizedStatus: 'ok' | 'degraded' | 'fail' =
    rawStatus === 'ok'
      ? 'ok'
      : rawStatus === 'degraded'
        ? 'degraded'
        : rawStatus === 'failed'
          ? 'fail'
          : persisted.last_probe_ok
            ? 'ok'
            : 'fail';

  return {
    status: normalizedStatus,
    rttMs: normalizedStatus === 'fail' ? 0 : (persisted.last_probe_rtt_ms ?? 0),
    error: persisted.last_probe_error ?? '',
    probedAt: persisted.last_probe_at ?? null,
    egressIp: null,
  };
}

export function ChainLastProbeCell({
  chainId,
  probing,
  persisted,
  result,
  requestError,
}: {
  chainId: number;
  probing: boolean;
  persisted?: PersistedChainProbe;
  result?: Schemas['ChainProbeResultDTO'];
  requestError?: ChainProbeError;
}) {
  const { t } = useI18n();

  if (probing) {
    return (
      <span
        data-testid={`chain-last-probe-${chainId}`}
        data-probe-status="probing"
        className="type-meta font-medium whitespace-nowrap text-series-teal"
      >
        {t('chains.probingStatus')}
      </span>
    );
  }

  const view = resolveLastProbeView({ persisted, result, requestError });
  if (!view) {
    return (
      <span
        data-testid={`chain-last-probe-${chainId}`}
        data-probe-status="idle"
        className="type-meta whitespace-nowrap text-fg-muted"
      >
        {t('chains.notProbed')}
      </span>
    );
  }

  const fullTimestamp = view.probedAt ? formatUtcTimestamp(view.probedAt) : '';
  const hasPopover = Boolean(view.error || fullTimestamp || view.egressIp);

  const labelText =
    view.status === 'ok'
      ? `${view.rttMs} ${t('common.unitMs')} ✓`
      : view.status === 'degraded'
        ? `${view.rttMs} ${t('common.unitMs')} ⚠`
        : t('chains.probeFailedShort');

  const inlineLabel =
    view.status === 'ok' ? (
      <span
        translate="no"
        className="type-mono-sm inline-flex items-center whitespace-nowrap tabular-nums text-ok"
      >
        {labelText}
      </span>
    ) : view.status === 'degraded' ? (
      <span
        translate="no"
        className="type-mono-sm inline-flex items-center whitespace-nowrap tabular-nums text-warn"
      >
        {labelText}
      </span>
    ) : (
      <span className="type-meta inline-flex items-center font-medium whitespace-nowrap text-crit">
        {labelText}
      </span>
    );

  const triggerAriaLabel = view.error
    ? `${t('chains.colLastProbe')}: ${labelText} — ${view.error}`
    : `${t('chains.colLastProbe')}: ${labelText}`;

  return (
    <span
      data-testid={`chain-last-probe-${chainId}`}
      data-probe-status={view.status}
      className="inline-flex min-w-0 items-center"
    >
      {hasPopover ? (
        <HoverPopover
          contentTestId={`chain-last-probe-popover-${chainId}`}
          onContentClick={(e) => e.stopPropagation()}
          trigger={
            <button
              type="button"
              onClick={(e) => e.stopPropagation()}
              aria-label={triggerAriaLabel}
              className="inline-flex cursor-pointer items-center rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
            >
              {inlineLabel}
            </button>
          }
        >
          <div className="flex max-w-[280px] flex-col gap-1">
            {view.error ? (
              <span
                translate="no"
                className={
                  view.status === 'fail'
                    ? 'type-mono-sm break-words text-crit'
                    : 'type-mono-sm break-words text-warn'
                }
              >
                {view.error}
              </span>
            ) : null}
            {view.egressIp ? (
              <span translate="no" className="type-mono-sm text-fg-secondary">
                {t('chains.probeEgressToastDesc', { ip: view.egressIp })}
              </span>
            ) : null}
            {fullTimestamp ? <span className="type-mono-sm text-fg-muted">{fullTimestamp}</span> : null}
          </div>
        </HoverPopover>
      ) : (
        inlineLabel
      )}
    </span>
  );
}
