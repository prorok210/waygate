import { useMemo, useState } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { HoverPopover, Pill, PillLabel, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';

const FILTER_THRESHOLD = 10;
const MAX_VISIBLE_NODES = 50;

export interface ProviderBoundNodesCellProps {
  nodes: readonly Schemas['NodeDTO'][];
  onSelectNode?: (node: Schemas['NodeDTO']) => void;
  showLabel?: boolean;
  className?: string;
}

export function ProviderBoundNodesCell({
  nodes,
  onSelectNode,
  showLabel = false,
  className,
}: ProviderBoundNodesCellProps) {
  const { t } = useI18n();
  const [filter, setFilter] = useState('');

  const filteredNodes = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return nodes;
    return nodes.filter((n) => n.name.toLowerCase().includes(q));
  }, [nodes, filter]);

  const countText = showLabel
    ? t('providers.boundNodesMobileLabel', { count: nodes.length })
    : nodes.length === 0
      ? t('providers.boundNodesZero')
      : String(nodes.length);

  if (nodes.length === 0) {
    return (
      <div className={cn('inline-flex items-center', className)}>
        <Pill
          size="sm"
          data-testid="provider-bound-nodes-zero"
          className="mono border-line-hairline bg-input px-2.5 text-fg-muted"
        >
          <PillLabel translate="no">{countText}</PillLabel>
        </Pill>
      </div>
    );
  }

  const showFilter = nodes.length > FILTER_THRESHOLD;
  const visibleNodes = filteredNodes.slice(0, MAX_VISIBLE_NODES);
  const hiddenCount = filteredNodes.length - visibleNodes.length;

  return (
    <div data-testid="provider-bound-nodes" className={cn('inline-flex items-center', className)}>
      <HoverPopover
        openDelay={120}
        closeDelay={150}
        contentTestId="provider-bound-nodes-popover"
        contentClassName="w-[280px] max-w-[calc(100vw-24px)]"
        onOpenChange={(open) => {
          if (!open && filter) setFilter('');
        }}
        onContentClick={(e) => e.stopPropagation()}
        trigger={
          <button
            type="button"
            data-testid="provider-bound-nodes-trigger"
            aria-label={t('providers.boundNodesCount', { count: nodes.length })}
            onClick={(e) => e.stopPropagation()}
            className="group/bound waygate-touch-target inline-flex cursor-pointer items-center rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
          >
            <Pill
              size="sm"
              className="mono bg-capsule px-2.5 text-fg transition-colors duration-150 ease-out group-hover/bound:bg-elevated"
            >
              <PillLabel translate="no">{countText}</PillLabel>
            </Pill>
          </button>
        }
      >
        <div className="mb-1.5 flex items-center justify-between gap-2 border-b border-line-divider pb-1.5">
          <span className="type-header text-fg-secondary">{t('providers.boundNodesPopoverHeading')}</span>
          <span className="type-mono-sm text-fg-muted">{nodes.length}</span>
        </div>

        {showFilter ? (
          <div className="mb-2">
            <TextInput
              aria-label={t('providers.boundNodesSearchPlaceholder')}
              placeholder={t('providers.boundNodesSearchPlaceholder')}
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              className="h-8 text-[0.75rem] md:h-8 md:text-[0.75rem]"
            />
          </div>
        ) : null}

        {visibleNodes.length === 0 ? (
          <p className="type-meta py-1 text-fg-muted">{t('providers.boundNodesNoMatch')}</p>
        ) : (
          <ul
            tabIndex={visibleNodes.length > 6 ? 0 : undefined}
            className={cn(
              'flex flex-col gap-0.5',
              visibleNodes.length > 6 &&
                'max-h-60 overflow-y-auto rounded-sm pr-1 focus-visible:outline-2 focus-visible:outline-focus-ring',
            )}
          >
            {visibleNodes.map((node) => (
              <li key={node.id} data-testid="provider-bound-nodes-item">
                {onSelectNode ? (
                  <button
                    type="button"
                    translate="no"
                    title={node.name}
                    onClick={(e) => {
                      e.stopPropagation();
                      onSelectNode(node);
                    }}
                    className="type-mono-sm flex w-full items-center justify-between gap-2 rounded-sm px-2 py-1 text-left text-fg transition-colors hover:bg-elevated-hover focus-visible:outline-2 focus-visible:outline-focus-ring"
                  >
                    <span className="min-w-0 truncate">{node.name}</span>
                  </button>
                ) : (
                  <span
                    translate="no"
                    title={node.name}
                    className="type-mono-sm block truncate rounded-sm px-2 py-1 text-fg"
                  >
                    {node.name}
                  </span>
                )}
              </li>
            ))}
          </ul>
        )}

        {hiddenCount > 0 ? (
          <p className="type-meta mt-1.5 border-t border-line-divider pt-1.5 text-fg-muted">
            {t('providers.boundNodesMoreShown', {
              shown: visibleNodes.length,
              total: filteredNodes.length,
            })}
          </p>
        ) : null}
      </HoverPopover>
    </div>
  );
}
