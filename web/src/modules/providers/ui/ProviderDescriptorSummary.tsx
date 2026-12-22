import type { Schemas } from '@/api/types';
import { useI18n } from '@/i18n';
import { ProviderBoundNodesCell } from './ProviderBoundNodesCell';
import { ProviderCapabilityBadges } from './ProviderCapabilityBadges';
import { ProviderLogo } from './ProviderLogo';

export interface ProviderDescriptorSummaryProps {
  descriptor: Schemas['ProviderDescriptorDTO'];
  showLogo?: boolean;
  boundNodes?: readonly Schemas['NodeDTO'][];
  onSelectNode?: (node: Schemas['NodeDTO']) => void;
}

export function ProviderDescriptorSummary({
  descriptor,
  showLogo = true,
  boundNodes,
  onSelectNode,
}: ProviderDescriptorSummaryProps) {
  const { t } = useI18n();

  return (
    <div className="flex flex-col gap-2.5 rounded-md border border-line-hairline bg-elevated/60 p-3">
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 items-start gap-3">
          {showLogo ? (
            <ProviderLogo
              kind={descriptor.kind}
              category={descriptor.category}
              source={descriptor.source}
              size="md"
            />
          ) : null}
          <div className="flex min-w-0 flex-1 flex-col gap-1">
            <span className="type-table font-semibold text-fg">{descriptor.display_name}</span>
            <p className="type-meta text-fg-secondary">{descriptor.description}</p>
          </div>
        </div>
        {boundNodes !== undefined ? (
          <div className="flex shrink-0 items-center gap-1.5">
            <span className="type-meta text-fg-muted">{t('providers.colBoundNodes')}:</span>
            <ProviderBoundNodesCell nodes={boundNodes} onSelectNode={onSelectNode} />
          </div>
        ) : null}
      </div>
      <ProviderCapabilityBadges capabilities={descriptor.capabilities} />
    </div>
  );
}
