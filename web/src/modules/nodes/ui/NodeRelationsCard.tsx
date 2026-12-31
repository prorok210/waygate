import type { ReactNode } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
  Plus,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { ProviderLogo } from '@/modules/providers';

const MAX_VISIBLE_CHAINS = 2;

const INLINE_ADD_BTN_CLASS =
  'inline-flex size-9 shrink-0 cursor-pointer items-center justify-center rounded-md border border-dashed border-line-control bg-transparent text-fg-secondary transition-colors hover:border-accent-signal hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring md:size-7';

const EMPTY_ADD_CHIP_CLASS =
  'inline-flex min-h-9 cursor-pointer items-center gap-1 rounded-md border border-dashed border-line-control px-2.5 py-1 text-[0.75rem] font-medium whitespace-nowrap text-fg-secondary transition-colors hover:border-accent-signal hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring md:min-h-0';

export interface NodeRelationsCardProps {
  chains: readonly Schemas['ChainDTO'][];
  boundDnsProvider?: Schemas['NodeBoundProviderDTO'] | null;
  coreConfigured?: boolean;
  mirrorsSlot?: ReactNode;
  tlsCertsSlot?: ReactNode;
  onOpenDnsDrawer?: (edit?: boolean) => void;
  canMutate?: boolean;
}

export function NodeRelationsCard({
  chains,
  boundDnsProvider = null,
  coreConfigured = true,
  mirrorsSlot,
  tlsCertsSlot,
  onOpenDnsDrawer,
  canMutate = true,
}: NodeRelationsCardProps) {
  const { t } = useI18n();
  const navigate = useNavigate();
  const visibleChains = chains.slice(0, MAX_VISIBLE_CHAINS);
  const hiddenChains = chains.slice(MAX_VISIBLE_CHAINS);

  return (
    <section
      data-testid="node-header-routing"
      aria-label={t('nodes.header.routingCardTitle')}
      className="waygate-card flex min-w-0 flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-5"
    >
      <div className="flex min-h-7 items-center justify-between gap-2">
        <h3 className="type-heading text-fg">{t('nodes.header.routingCardTitle')}</h3>
      </div>

      <dl className="m-0 divide-y divide-line-divider/70">
        <div className="flex min-h-10 items-center justify-between gap-4 py-2 first:pt-0 last:pb-0">
          <dt className="type-meta shrink-0 text-fg-muted">{t('nodes.header.usedInChains')}</dt>
          <dd className="m-0 flex min-w-0 flex-wrap items-center justify-end gap-1.5">
            {chains.length > 0 ? (
              <>
                {visibleChains.map((chain) => (
                  <Link
                    key={chain.id}
                    to="/chains/$id"
                    params={{ id: String(chain.id) }}
                    title={chain.name}
                    className="inline-flex min-h-9 max-w-[12.5rem] min-w-0 items-center gap-1.5 rounded-md border border-line-hairline bg-elevated/70 px-2.5 py-1 text-[0.75rem] font-medium text-fg transition-colors hover:border-line-control-hover hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring md:min-h-0"
                  >
                    <span
                      aria-hidden="true"
                      className={cn(
                        'size-1.5 shrink-0 rounded-full',
                        chain.enabled ? 'bg-ok' : 'bg-fg-muted/60',
                      )}
                    />
                    <span translate="no" className="truncate">
                      {chain.name}
                    </span>
                  </Link>
                ))}
                {hiddenChains.length > 0 ? (
                  <DropdownMenuRoot>
                    <DropdownMenuTrigger asChild>
                      <button
                        type="button"
                        data-testid="node-chains-expand"
                        className="inline-flex min-h-9 shrink-0 cursor-pointer items-center rounded-md border border-line-hairline bg-capsule px-2 py-1 text-[0.75rem] font-medium whitespace-nowrap text-fg-secondary transition-colors hover:border-line-control-hover hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring md:min-h-0"
                      >
                        {t('common.showMoreCount', { count: hiddenChains.length })}
                      </button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end" className="max-h-64 min-w-[220px] overflow-y-auto">
                      {hiddenChains.map((chain) => (
                        <DropdownMenuItem
                          key={chain.id}
                          value={String(chain.id)}
                          icon={
                            <span
                              aria-hidden="true"
                              className={cn(
                                'size-1.5 shrink-0 rounded-full',
                                chain.enabled ? 'bg-ok' : 'bg-fg-muted/60',
                              )}
                            />
                          }
                          onSelect={() => {
                            void navigate({ to: '/chains/$id', params: { id: String(chain.id) } });
                          }}
                        >
                          <span translate="no">{chain.name}</span>
                        </DropdownMenuItem>
                      ))}
                    </DropdownMenuContent>
                  </DropdownMenuRoot>
                ) : null}
                {coreConfigured && canMutate ? (
                  <Link
                    to="/chains/new"
                    data-testid="node-create-chain-button"
                    aria-label={t('chains.create')}
                    title={t('chains.create')}
                    className={INLINE_ADD_BTN_CLASS}
                  >
                    <Plus size={12} aria-hidden="true" />
                  </Link>
                ) : null}
              </>
            ) : coreConfigured && canMutate ? (
              <Link
                to="/chains/new"
                data-testid="node-create-chain-button"
                aria-label={t('chains.create')}
                title={t('chains.create')}
                className={EMPTY_ADD_CHIP_CLASS}
              >
                <Plus size={12} aria-hidden="true" />
                <span>{t('chains.create')}</span>
              </Link>
            ) : (
              <span className="type-meta text-right text-fg-muted">
                {t('nodes.header.chainsRequireCore')}
              </span>
            )}
          </dd>
        </div>

        <div className="flex min-h-10 items-center justify-between gap-4 py-2 first:pt-0 last:pb-0">
          <dt className="type-meta shrink-0 text-fg-muted">{t('nodes.header.dnsLabel')}</dt>
          <dd className="m-0 flex min-w-0 flex-wrap items-center justify-end gap-1.5">
            {boundDnsProvider ? (
              <button
                type="button"
                data-testid="node-dns-provider-chip"
                onClick={() => onOpenDnsDrawer?.(false)}
                title={boundDnsProvider.name}
                className="inline-flex min-h-9 max-w-[14rem] min-w-0 cursor-pointer items-center gap-1.5 rounded-md border border-line-hairline bg-elevated/70 px-2.5 py-1 text-[0.75rem] font-medium text-fg transition-colors hover:border-line-control-hover hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring md:min-h-0"
              >
                <ProviderLogo
                  kind={boundDnsProvider.kind}
                  category={boundDnsProvider.category}
                  size="xs"
                  className="size-4 border-0 bg-transparent"
                />
                <span translate="no" className="truncate">
                  {boundDnsProvider.name}
                </span>
              </button>
            ) : onOpenDnsDrawer && canMutate ? (
              <button
                type="button"
                data-testid="node-bind-provider-button"
                onClick={() => onOpenDnsDrawer(true)}
                className={EMPTY_ADD_CHIP_CLASS}
              >
                <Plus size={12} aria-hidden="true" />
                <span>{t('nodes.header.bindDnsShort')}</span>
              </button>
            ) : (
              <span className="type-meta text-fg-muted">—</span>
            )}
          </dd>
        </div>

        {mirrorsSlot}

        {tlsCertsSlot}
      </dl>
    </section>
  );
}
