import type { Schemas } from '@/api/types';
import { CoreBadge, GatewayHex, Pill, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainProbeError } from '../hooks/useChainProbes';
import { summarizeProbeFailure } from '../model/canvasProbeView';
import { getChainCoreBadges } from '../model/chainDraft';
import { computeTotalProbeRtt, isProbeResultDegraded } from '../model/probeStates';

export function ChainCoreBadges({
  chain,
  nodesById,
}: {
  chain: Schemas['ChainDTO'];
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>;
}) {
  const badges = getChainCoreBadges(chain, nodesById);
  const inboundTag = (chain.client_inbound_tag ?? '').trim();
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {badges.map((kind) => {
        if (kind === 'haproxy' || kind === 'xray' || kind === 'singbox') {
          return <CoreBadge key={kind} coreType={kind} size="sm" />;
        }
        return (
          <StatusBadge
            key="gateway"
            tone="violet"
            icon={<GatewayHex size={14} />}
            label="gateway"
            size="sm"
          />
        );
      })}
      {inboundTag ? (
        <Pill
          size="xs"
          translate="no"
          data-testid={`chain-inbound-pill-${chain.id}`}
          title={inboundTag}
          className="mono max-w-[116px] truncate border-line-hairline bg-input text-fg-secondary"
        >
          {inboundTag}
        </Pill>
      ) : null}
    </div>
  );
}

export function ChainLastProbeCell({
  chainId,
  probing,
  result,
  requestError,
}: {
  chainId: number;
  probing: boolean;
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

  if (result && result.ok) {
    const degraded = isProbeResultDegraded(result);
    return (
      <span
        data-testid={`chain-last-probe-${chainId}`}
        data-probe-status={degraded ? 'degraded' : 'ok'}
        className={
          degraded
            ? 'type-mono-sm whitespace-nowrap tabular-nums text-warn'
            : 'type-mono-sm whitespace-nowrap tabular-nums text-ok'
        }
      >
        {computeTotalProbeRtt(result)} {t('common.unitMs')} {degraded ? '!' : '✓'}
      </span>
    );
  }

  const failure = summarizeProbeFailure(result, requestError);
  if (failure) {
    const label =
      failure.kind === 'hop'
        ? t('chains.probeFailedAtHop', { index: failure.hopOrder })
        : failure.kind === 'egress'
          ? t('chains.probeFailedAtEgress')
          : t('chains.probeFailedShort');
    return (
      <span
        data-testid={`chain-last-probe-${chainId}`}
        data-probe-status="fail"
        title={failure.error || undefined}
        className="type-meta font-medium whitespace-nowrap text-crit"
      >
        {label}
      </span>
    );
  }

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
