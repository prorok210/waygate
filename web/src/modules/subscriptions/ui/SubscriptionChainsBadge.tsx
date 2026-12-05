import { Link } from '@tanstack/react-router';
import type { SubscriptionChainDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { HoverPopover, NavChains } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface SubscriptionChainsBadgeProps {
  chains: readonly SubscriptionChainDTO[];
  maxVisible?: number;
  className?: string;
}

export function SubscriptionChainsBadge({ chains, maxVisible = 2, className }: SubscriptionChainsBadgeProps) {
  const { t } = useI18n();

  if (chains.length === 0) {
    return (
      <span
        data-testid="subscription-chains-empty"
        className={cn(
          'waygate-pill inline-flex h-6 items-center rounded-full border border-line-hairline bg-muted-tint px-2.5 text-[0.75rem] font-medium whitespace-nowrap text-fg-muted',
          className,
        )}
      >
        {t('subscriptions.chainCountZero')}
      </span>
    );
  }

  const limit = Math.max(1, maxVisible);
  const visible = chains.slice(0, limit);
  const hidden = chains.slice(limit);

  return (
    <div data-testid="subscription-chains-list" className={cn('flex flex-col items-start gap-1', className)}>
      {visible.map((chain) => (
        <Link
          key={chain.chain_id}
          to="/chains/$id"
          params={{ id: String(chain.chain_id) }}
          data-testid="subscription-chain-link"
          onClick={(e) => e.stopPropagation()}
          className="waygate-pill inline-flex h-6 max-w-full items-center gap-1.5 rounded-full border border-accent-signal/35 bg-violet-tint px-2.5 text-[0.75rem] font-medium whitespace-nowrap text-accent-signal transition-[background-color,border-color,color] duration-150 ease-out hover:border-accent-signal/60 hover:bg-accent-tint focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
        >
          <NavChains size={12} className="shrink-0 opacity-85" aria-hidden="true" />
          <span translate="no" className="max-w-[160px] truncate">
            {chain.chain_name}
          </span>
        </Link>
      ))}

      {hidden.length > 0 ? (
        <HoverPopover
          openDelay={120}
          closeDelay={150}
          contentTestId="subscription-chains-popover"
          onContentClick={(e) => e.stopPropagation()}
          trigger={
            <button
              type="button"
              data-testid="subscription-chains-trigger"
              onClick={(e) => e.stopPropagation()}
              className="waygate-pill waygate-touch-target inline-flex h-6 cursor-pointer items-center rounded-full border border-line-hairline bg-input px-2.5 text-[0.75rem] font-medium whitespace-nowrap text-fg-secondary transition-[background-color,border-color,color] duration-150 ease-out hover:border-line-control hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
            >
              <span className="sr-only">{t('subscriptions.columns.chains')}: </span>
              <span>{t('subscriptions.chainsMore', { count: hidden.length })}</span>
            </button>
          }
        >
          <div className="mb-1.5 flex items-center justify-between gap-2 border-b border-line-divider pb-1.5">
            <span className="type-header text-fg-secondary">{t('subscriptions.moreChainsHeading')}</span>
            <span className="type-mono-sm text-fg-muted">{hidden.length}</span>
          </div>
          <ul
            tabIndex={hidden.length > 6 ? 0 : undefined}
            className={cn(
              'flex flex-col gap-1',
              hidden.length > 6 &&
                'max-h-60 overflow-y-auto rounded-sm focus-visible:outline-2 focus-visible:outline-focus-ring',
            )}
          >
            {hidden.map((chain) => (
              <li key={chain.chain_id}>
                <Link
                  to="/chains/$id"
                  params={{ id: String(chain.chain_id) }}
                  onClick={(e) => e.stopPropagation()}
                  className="flex items-center gap-2 rounded-sm px-2 py-1.5 transition-[background-color,color] duration-150 ease-out hover:bg-elevated-hover focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-focus-ring"
                >
                  <NavChains size={12} className="shrink-0 text-accent-signal/80" aria-hidden="true" />
                  <span translate="no" className="type-table min-w-0 truncate text-accent-signal">
                    {chain.chain_name}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </HoverPopover>
      ) : null}
    </div>
  );
}
