import type { Schemas } from '@/api/types';
import { Probe, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainProbeError } from '../hooks/useChainProbes';
import { ChainProbeTable } from './ChainProbeTable';

export interface ChainProbeSectionProps {
  chain: Schemas['ChainDTO'];
  nodes: Schemas['NodeDTO'][];
  gateways: Schemas['GatewayDTO'][];
  probeResult: Schemas['ChainProbeResultDTO'] | null;
  probeError: ChainProbeError | null;
  probeUrl: string;
  onProbeUrlChange: (next: string) => void;
  payloadProbe?: boolean;
  onPayloadProbeChange?: (next: boolean) => void;
}

export function ChainProbeSection({
  chain,
  nodes,
  gateways,
  probeResult,
  probeError,
  probeUrl,
  onProbeUrlChange,
  payloadProbe = false,
  onPayloadProbeChange,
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
        payloadProbe={payloadProbe}
        onPayloadProbeChange={onPayloadProbeChange}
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
      <div className="flex w-full flex-wrap items-center justify-end gap-3 sm:w-auto">
        {onPayloadProbeChange ? (
          <label className="type-meta flex cursor-pointer items-center gap-2 whitespace-nowrap text-fg-secondary">
            <Switch
              checked={payloadProbe}
              onCheckedChange={(checked) => onPayloadProbeChange(checked)}
              aria-label={t('chains.probePayloadToggleAria')}
              data-testid="chain-payload-probe-toggle"
            />
            <span>{t('chains.probePayloadToggle')}</span>
          </label>
        ) : null}
        <TextInput
          value={probeUrl}
          onChange={(e) => onProbeUrlChange(e.target.value)}
          placeholder={t('chains.probeUrlPlaceholder')}
          aria-label={t('chains.probeUrlAria')}
          monospace
          className="w-full sm:w-72"
        />
      </div>
    </div>
  );
}
