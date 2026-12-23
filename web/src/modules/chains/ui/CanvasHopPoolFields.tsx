import { Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainHopDraft } from '../model/chainDraft';

export interface CanvasHopPoolFieldsProps {
  index: number;
  hop: ChainHopDraft;
  canMutate: boolean;
  onChange: (index: number, next: ChainHopDraft) => void;
}

export function CanvasHopPoolFields({ index, hop, canMutate, onChange }: CanvasHopPoolFieldsProps) {
  const { t } = useI18n();
  if (index <= 0 || hop.kind !== 'node') return null;

  return (
    <details className="rounded-sm border border-line-hairline bg-input/30 px-2 py-1.5">
      <summary className="type-meta flex min-h-9 cursor-pointer items-center text-fg-secondary select-none">
        {t('chains.hopAdvancedPoolSummary')}
      </summary>
      <div className="mt-2 flex flex-col gap-2">
        <div className="flex flex-col gap-1">
          <label htmlFor={`hop-proto-${index}`} className="type-meta text-fg-muted">
            {t('chains.transitProtocolLabel')}
          </label>
          <Select
            id={`hop-proto-${index}`}
            disabled={!canMutate}
            value={hop.transitProtocol ?? ''}
            onValueChange={(next) =>
              onChange(index, {
                ...hop,
                transitProtocol: next as ChainHopDraft['transitProtocol'],
              })
            }
            options={[
              { value: '', label: t('chains.transitProtocolAuto') },
              { value: 'vless', label: 'vless' },
              { value: 'anytls', label: 'anytls' },
              { value: 'hysteria2', label: 'hysteria2 (sing-box)' },
            ]}
          />
        </div>
        <div className="grid grid-cols-2 gap-2">
          <div className="flex flex-col gap-1">
            <label htmlFor={`hop-pool-group-${index}`} className="type-meta text-fg-muted">
              {t('chains.poolGroupLabel')}
            </label>
            <TextInput
              id={`hop-pool-group-${index}`}
              monospace
              disabled={!canMutate}
              placeholder="eu-pool"
              value={hop.poolGroup ?? ''}
              onChange={(e) => onChange(index, { ...hop, poolGroup: e.target.value })}
            />
          </div>
          <div className="flex flex-col gap-1">
            <label htmlFor={`hop-pool-strategy-${index}`} className="type-meta text-fg-muted">
              {t('chains.poolStrategyLabel')}
            </label>
            <Select
              id={`hop-pool-strategy-${index}`}
              disabled={!canMutate || !(hop.poolGroup ?? '').trim()}
              value={hop.poolStrategy ?? ''}
              onValueChange={(next) =>
                onChange(index, {
                  ...hop,
                  poolStrategy: next as ChainHopDraft['poolStrategy'],
                })
              }
              options={[
                { value: '', label: t('chains.poolStrategyDefault') },
                { value: 'urltest', label: 'urltest' },
                { value: 'failover', label: 'failover' },
              ]}
            />
          </div>
        </div>
      </div>
    </details>
  );
}
