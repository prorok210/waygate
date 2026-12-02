import { useState } from 'react';
import type { ChainDTO, ChainProbeResultDTO, GatewayDTO, NodeDTO } from '@/api/types';
import { Button, InlineAlertBanner, Probe } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainProbeError } from '../hooks/useChainProbes';
import type { GraphAnalysis } from '../model/chainDraft';
import { formatLocalizedGraphSummary } from '../model/graphSummary';
import { ChainInlineProbeBar } from './ChainInlineProbe';
import { ChainProbeTable } from './ChainProbeTable';
import { TransitPatchbay } from './TransitPatchbay';

export interface ChainDetailPanelProps {
  chain: ChainDTO;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  analysis: GraphAnalysis | null;
  probeResult: ChainProbeResultDTO | null;
  probeError: ChainProbeError | null;
  probing: boolean;
  onProbe: (probeUrl?: string) => void;
  onClearProbe: (chainId: number) => void;
  onEdit: (chain: ChainDTO) => void;
}

export function ChainDetailPanel({
  chain,
  nodes,
  gateways,
  analysis,
  probeResult,
  probeError,
  probing,
  onProbe,
  onClearProbe,
  onEdit,
}: ChainDetailPanelProps) {
  const { t } = useI18n();
  const [probeUrl, setProbeUrl] = useState('');

  return (
    <div className="flex flex-col gap-4">
      <TransitPatchbay
        chain={chain}
        nodes={nodes}
        gateways={gateways}
        probeResult={probeResult}
        analysis={analysis ?? undefined}
        animatePulse={probing}
        headerAction={
          <Button
            variant="secondary"
            size="sm"
            loading={probing}
            leftIcon={<Probe size={14} />}
            onClick={() => onProbe(probeUrl.trim() || undefined)}
          >
            {t('chains.probeChain')}
          </Button>
        }
        onInspect={() => onEdit(chain)}
        footerSlot={
          <ChainInlineProbeBar
            chain={chain}
            probing={probing}
            probeResult={probeResult}
            onClearProbe={onClearProbe}
          />
        }
      />

      {analysis ? (
        <InlineAlertBanner
          severity={analysis.hasErrors ? 'error' : chain.enabled ? 'success' : 'warning'}
          message={formatLocalizedGraphSummary(analysis, t)}
        />
      ) : null}

      <ChainProbeTable
        chain={chain}
        nodes={nodes}
        gateways={gateways}
        probeResult={probeResult}
        probeError={probeError}
        probeUrl={probeUrl}
        onProbeUrlChange={setProbeUrl}
      />
    </div>
  );
}
