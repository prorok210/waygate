import type { ChainDTO, ChainProbeResultDTO, GatewayDTO, NodeDTO } from '@/api/types';
import { Probe, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainProbeError } from '../hooks/useChainProbes';
import { ChainProbeTable } from './ChainProbeTable';

export interface ChainProbeSectionProps {
  chain: ChainDTO;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  probeResult: ChainProbeResultDTO | null;
  probeError: ChainProbeError | null;
  probeUrl: string;
  onProbeUrlChange: (next: string) => void;
}

export function ChainProbeSection({
  chain,
  nodes,
  gateways,
  probeResult,
  probeError,
  probeUrl,
  onProbeUrlChange,
}: ChainProbeSectionProps) {
  const { t } = useI18n();

  if (probeResult || probeError) {
    return (
      <ChainProbeTable
        chain={chain}
        nodes={nodes}
        gateways={gateways}
        probeResult={probeResult}
        probeError={probeError}
        probeUrl={probeUrl}
        onProbeUrlChange={onProbeUrlChange}
      />
    );
  }

  return (
    <div
      data-testid="chain-probe-prompt-collapsed"
      className="waygate-card flex flex-wrap items-center justify-between gap-3 rounded-lg border border-line-hairline bg-surface px-4 py-3"
    >
      <div className="flex min-w-0 items-center gap-2.5">
        <span
          aria-hidden="true"
          className="grid size-8 shrink-0 place-items-center rounded-full border border-line-hairline bg-elevated text-fg-secondary"
        >
          <Probe size={14} />
        </span>
        <p className="type-meta text-fg-secondary">{t('chains.probePromptCollapsed')}</p>
      </div>
      <TextInput
        value={probeUrl}
        onChange={(e) => onProbeUrlChange(e.target.value)}
        placeholder={t('chains.probeUrlPlaceholder')}
        aria-label={t('chains.probeUrlAria')}
        monospace
        className="w-full sm:w-72"
      />
    </div>
  );
}
