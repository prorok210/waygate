import { useState } from 'react';
import { Link } from 'react-router-dom';
import type { SubscriptionChainDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { HoverCard, NavChains } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface SubscriptionChainsBadgeProps {
  chains: readonly SubscriptionChainDTO[];
  className?: string;
}

export function SubscriptionChainsBadge({ chains, className }: SubscriptionChainsBadgeProps) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);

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

  const countLabel =
    chains.length === 1
      ? t('subscriptions.chainCountOne')
      : t('subscriptions.chainCountMany', { count: chains.length });

  return (
    <HoverCard
      open={open}
      onOpenChange={setOpen}
      openDelay={120}
      closeDelay={100}
      contentTestId="subscription-chains-popover"
      onContentClick={(e) => e.stopPropagation()}
      trigger={
        <button
          type="button"
          data-testid="subscription-chains-trigger"
          onClick={(e) => {
            e.stopPropagation();
            setOpen(true);
          }}
          className={cn(
            'waygate-pill inline-flex h-6 cursor-pointer items-center gap-1.5 rounded-full border border-accent-signal/35 bg-violet-tint px-2.5 text-[0.75rem] font-medium whitespace-nowrap text-accent-signal transition-[background-color,border-color,color] duration-150 ease-out hover:border-accent-signal/60 hover:bg-accent-tint',
            className,
          )}
        >
          <NavChains size={12} className="shrink-0 opacity-85" aria-hidden="true" />
          <span>{countLabel}</span>
        </button>
      }
    >
      <div className="mb-1.5 flex items-center justify-between gap-2 border-b border-line-divider pb-1.5">
        <span className="type-header text-fg-secondary">{t('subscriptions.boundChainsHeading')}</span>
        <span className="type-mono-sm text-fg-muted">{chains.length}</span>
      </div>
      <ul className="flex flex-col gap-1">
        {chains.map((chain) => (
          <li key={chain.chain_id}>
            <Link
              to={`/chains/${chain.chain_id}`}
              onClick={(e) => e.stopPropagation()}
              className="flex items-center justify-between gap-2 rounded-sm px-2 py-1.5 transition-[background-color,color] duration-150 ease-out hover:bg-elevated-hover"
            >
              <span translate="no" className="type-table min-w-0 truncate text-accent-signal">
                {chain.chain_name}
              </span>
              <span
                translate="no"
                className="type-mono-sm shrink-0 text-fg-muted"
                title={chain.client_uuid || undefined}
              >
                {chain.client_uuid ? `${chain.client_uuid.slice(0, 8)}…` : '—'}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </HoverCard>
  );
}
