import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { CoreHaproxy, CoreSingbox, CoreXray, EgressBlackhole, GatewayHex, Select } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainHopDraft, HopTargetOption } from '../model/chainDraft';
import { getNodeCoreType, isNodeCoreConfiguredForChain } from '../model/chainDraft';

export interface CanvasHopTargetSelectProps {
  hop: ChainHopDraft;
  index: number;
  isBlackhole: boolean;
  coreType: 'xray' | 'haproxy' | 'singbox';
  hasError: boolean;
  nodeOptions: HopTargetOption<Schemas['NodeDTO']>[];
  gatewayOptions: HopTargetOption<Schemas['GatewayDTO']>[];
  onKindChange: (nextKind: Schemas['ChainHopKind']) => void;
  onSelectNode: (nodeId: number | null) => void;
  onSelectGateway: (gatewayId: number | null) => void;
  canMutate?: boolean;
}

export function CanvasHopTargetSelect({
  hop,
  index,
  isBlackhole,
  coreType,
  hasError,
  nodeOptions,
  gatewayOptions,
  onKindChange,
  onSelectNode,
  onSelectGateway,
  canMutate = true,
}: CanvasHopTargetSelectProps) {
  const { t } = useI18n();
  const eligibleNodes = nodeOptions.filter((o) => !o.disabled);
  const ineligibleNodes = nodeOptions.filter((o) => o.disabled);
  const eligibleGateways = gatewayOptions.filter((o) => !o.disabled);
  const ineligibleGateways = gatewayOptions.filter((o) => o.disabled);

  const iconNode = isBlackhole ? (
    <EgressBlackhole size={14} className="shrink-0 text-fg-secondary" />
  ) : hop.kind === 'gateway' ? (
    <GatewayHex size={14} className="shrink-0 text-series-orchid" />
  ) : coreType === 'haproxy' ? (
    <CoreHaproxy size={14} className="shrink-0 text-series-orchid" />
  ) : coreType === 'singbox' ? (
    <CoreSingbox size={14} className="shrink-0 text-series-violet" />
  ) : (
    <CoreXray size={14} className="shrink-0 text-series-teal" />
  );

  return (
    <div
      className="flex flex-col gap-2"
      onMouseDown={(e) => e.stopPropagation()}
      onClick={(e) => e.stopPropagation()}
    >
      {index > 0 ? (
        <div
          className="grid grid-cols-2 gap-1 rounded-sm border border-line-hairline bg-input p-0.5"
          role="group"
          aria-label={t('chains.kindLabel')}
        >
          {(['node', 'gateway'] as const).map((kindOption) => {
            const active = hop.kind === kindOption;
            return (
              <button
                key={kindOption}
                type="button"
                aria-pressed={active}
                disabled={!canMutate}
                data-testid={`hop-kind-${index}-${kindOption}`}
                onClick={() => onKindChange(kindOption)}
                className={cn(
                  'min-h-10 rounded-sm text-[0.75rem] font-medium transition-colors duration-150 disabled:cursor-not-allowed disabled:opacity-60',
                  active ? 'waygate-pill-active text-fg' : 'text-fg-muted hover:text-fg',
                )}
              >
                {kindOption === 'node' ? t('chains.kindNode') : t('chains.kindGateway')}
              </button>
            );
          })}
        </div>
      ) : null}

      <div className="flex items-center gap-1.5">
        <span aria-hidden="true" className="inline-flex shrink-0 items-center">
          {iconNode}
        </span>
        <div className="min-w-0 flex-1">
          {hop.kind === 'node' ? (
            <Select
              id={`hop-target-${index}`}
              size="sm"
              disabled={!canMutate}
              ariaLabel={t('chains.targetNodeLabel')}
              hasError={hasError && hop.nodeId === null}
              value={hop.nodeId !== null ? String(hop.nodeId) : ''}
              onValueChange={(raw) => {
                const parsed = Number.parseInt(raw, 10);
                onSelectNode(Number.isFinite(parsed) ? parsed : null);
              }}
            >
              <option value="">{t('chains.selectNodePlaceholder')}</option>
              {eligibleNodes.length > 0 ? (
                <optgroup label={t('chains.eligibleNodesGroup')}>
                  {eligibleNodes.map(({ item }) => (
                    <option key={item.id} value={String(item.id)}>
                      {item.name} ({getNodeCoreType(item)})
                    </option>
                  ))}
                </optgroup>
              ) : null}
              {ineligibleNodes.length > 0 ? (
                <optgroup label={t('chains.unavailableNodesGroup')}>
                  {ineligibleNodes.map(({ item, reason }) => {
                    const coreLabel = isNodeCoreConfiguredForChain(item)
                      ? getNodeCoreType(item)
                      : t('chains.catalogCoreNotConfigured');
                    return (
                      <option key={item.id} value={String(item.id)} disabled>
                        {item.name} ({coreLabel}) — {reason}
                      </option>
                    );
                  })}
                </optgroup>
              ) : null}
            </Select>
          ) : (
            <Select
              id={`hop-target-${index}`}
              size="sm"
              disabled={!canMutate}
              ariaLabel={t('chains.targetGatewayLabel')}
              hasError={hasError && hop.gatewayId === null}
              value={hop.gatewayId !== null ? String(hop.gatewayId) : ''}
              onValueChange={(raw) => {
                const parsed = Number.parseInt(raw, 10);
                onSelectGateway(Number.isFinite(parsed) ? parsed : null);
              }}
            >
              <option value="">{t('chains.selectGatewayPlaceholder')}</option>
              {eligibleGateways.length > 0 ? (
                <optgroup label={t('chains.eligibleGatewaysGroup')}>
                  {eligibleGateways.map(({ item }) => (
                    <option key={item.id} value={String(item.id)}>
                      {item.name} ({item.protocol})
                    </option>
                  ))}
                </optgroup>
              ) : null}
              {ineligibleGateways.length > 0 ? (
                <optgroup label={t('chains.unavailableGatewaysGroup')}>
                  {ineligibleGateways.map(({ item, reason }) => (
                    <option key={item.id} value={String(item.id)} disabled>
                      {item.name} ({item.protocol}) — {reason}
                    </option>
                  ))}
                </optgroup>
              ) : null}
            </Select>
          )}
        </div>
      </div>
    </div>
  );
}
