import type { ChainDTO, ChainProbeResultDTO, NodeDTO } from '@/api/types';
import { CoreHaproxy, CoreXray, GatewayHex, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainProbeError } from '../hooks/useChainProbes';
import { summarizeProbeFailure } from '../model/canvasProbeView';
import { getChainCoreBadges } from '../model/chainDraft';
import { computeTotalProbeRtt } from '../model/probeStates';

export function ChainCoreBadges({
  chain,
  nodesById,
}: {
  chain: ChainDTO;
  nodesById: ReadonlyMap<number, NodeDTO>;
}) {
  const badges = getChainCoreBadges(chain, nodesById);
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {badges.map((kind) => {
        if (kind === 'haproxy') {
          return (
            <StatusBadge
              key="haproxy"
              tone="orchid"
              icon={<CoreHaproxy size={14} />}
              label="haproxy"
              size="sm"
            />
          );
        }
        if (kind === 'xray') {
          return <StatusBadge key="xray" tone="teal" icon={<CoreXray size={14} />} label="xray" size="sm" />;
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
  result?: ChainProbeResultDTO;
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
    return (
      <span
        data-testid={`chain-last-probe-${chainId}`}
        data-probe-status="ok"
        className="type-mono-sm whitespace-nowrap text-ok"
      >
        {computeTotalProbeRtt(result)} ms ✓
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
