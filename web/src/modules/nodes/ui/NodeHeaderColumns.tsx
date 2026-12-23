import type { ReactNode } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { useCopyFeedback } from '@/common/hooks/useCopyFeedback';
import {
  Check,
  Copy,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
  Plus,
  useToast,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { ProviderLogo } from '@/modules/providers';
import { isReverseTunnelNode } from '../model/nodeValidation';

function CopyableEndpoint({
  value,
  label,
  testId,
  className,
}: {
  value: string;
  label: string;
  testId?: string;
  className?: string;
}) {
  const { t } = useI18n();
  const { toast } = useToast();
  const { copiedKey, copy } = useCopyFeedback({
    onSuccess: () => toast({ severity: 'success', title: t('common.copied', { label }) }),
    onError: () => toast({ severity: 'error', title: t('common.copyFailed') }),
  });
  const isCopied = copiedKey === value;
  const copyLabel = t('common.copy');

  return (
    <button
      type="button"
      onClick={() => void copy(value, value)}
      title={`${copyLabel}: ${value}`}
      aria-label={`${copyLabel} ${value}`}
      className={cn(
        'waygate-touch-target group type-mono-sm inline-flex max-w-full min-w-0 cursor-pointer items-center justify-end gap-1.5 rounded-sm px-1.5 py-0.5 text-right transition-colors hover:bg-elevated/70 hover:text-accent-signal focus-visible:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring',
        className,
      )}
    >
      <span
        aria-hidden="true"
        className={cn(
          'shrink-0 transition-opacity',
          isCopied
            ? 'text-ok opacity-100'
            : 'text-fg-muted opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100',
        )}
      >
        {isCopied ? <Check size={11} /> : <Copy size={11} />}
      </span>
      <span translate="no" data-testid={testId} className="truncate">
        {value}
      </span>
    </button>
  );
}

export function NodeEndpointsCard({ node }: { node: Schemas['NodeDTO'] }) {
  const { t } = useI18n();
  const isReverse = isReverseTunnelNode(node);

  const mtlsValue = isReverse
    ? node.tunnel?.connected
      ? `${node.tunnel.transport === 'wss' ? 'WSS' : 'mTLS'} · ${node.tunnel.remote_addr || 'connected'}`
      : t('nodes.tunnel.peerDisconnected')
    : node.agent_addr;

  const mtlsTitle = isReverse
    ? node.tunnel?.remote_addr || t('nodes.tunnel.peerDisconnected')
    : node.agent_addr;

  return (
    <section
      data-testid="node-header-endpoints"
      aria-label={t('nodes.header.endpointsColumn')}
      className="waygate-card flex min-w-0 flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-5"
    >
      <h3 className="type-heading text-fg">{t('nodes.header.endpointsColumn')}</h3>

      <dl className="m-0 divide-y divide-line-divider/70">
        <div className="flex items-center justify-between gap-3 py-2 first:pt-0 last:pb-0">
          <dt className="type-meta shrink-0 text-fg-muted">{t('nodes.header.ipv4Label')}</dt>
          <dd className="m-0 min-w-0">
            {node.public_ipv4 ? (
              <CopyableEndpoint
                value={node.public_ipv4}
                label={t('nodes.header.ipv4Label')}
                className="font-medium text-fg"
              />
            ) : (
              <span className="type-mono-sm text-fg-muted">—</span>
            )}
          </dd>
        </div>

        <div className="flex items-center justify-between gap-3 py-2 first:pt-0 last:pb-0">
          <dt className="type-meta shrink-0 text-fg-muted">{t('nodes.header.ipv6Label')}</dt>
          <dd className="m-0 min-w-0">
            {node.public_ipv6 ? (
              <CopyableEndpoint
                value={node.public_ipv6}
                label={t('nodes.header.ipv6Label')}
                testId="header-endpoint-ipv6"
                className="text-fg-secondary"
              />
            ) : (
              <span className="type-mono-sm text-fg-muted">—</span>
            )}
          </dd>
        </div>

        {node.public_domain ? (
          <div className="flex items-center justify-between gap-3 py-2 first:pt-0 last:pb-0">
            <dt className="type-meta shrink-0 text-fg-muted">{t('nodes.header.domainLabel')}</dt>
            <dd className="m-0 min-w-0">
              <CopyableEndpoint
                value={node.public_domain}
                label={t('nodes.header.domainLabel')}
                className="text-fg-secondary"
              />
            </dd>
          </div>
        ) : null}

        {node.wg_ip ? (
          <div className="flex items-center justify-between gap-3 py-2 first:pt-0 last:pb-0">
            <dt className="type-meta shrink-0 text-fg-muted" title={t('nodes.addDrawer.wgIp')}>
              {t('nodes.header.wg0Label')}
            </dt>
            <dd className="m-0 min-w-0">
              <CopyableEndpoint
                value={node.wg_ip}
                label={t('nodes.header.wg0Label')}
                className="text-fg-secondary"
              />
            </dd>
          </div>
        ) : null}

        <div className="flex items-center justify-between gap-3 py-2 first:pt-0 last:pb-0">
          <dt className="type-meta shrink-0 text-fg-muted">
            {isReverse ? t('nodes.tunnel.headerLabel') : t('nodes.header.mtlsLabel')}
          </dt>
          <dd className="m-0 min-w-0">
            {!isReverse && node.agent_addr ? (
              <CopyableEndpoint
                value={node.agent_addr}
                label={t('nodes.header.mtlsLabel')}
                testId="header-endpoint-mtls"
                className="text-fg-muted"
              />
            ) : (
              <span
                translate="no"
                data-testid="header-endpoint-mtls"
                className="type-mono-sm block truncate px-1.5 py-0.5 text-right text-fg-muted"
                title={mtlsTitle}
              >
                {mtlsValue}
              </span>
            )}
          </dd>
        </div>
      </dl>
    </section>
  );
}

const MAX_VISIBLE_CHAINS = 2;

const INLINE_ADD_BTN_CLASS =
  'inline-flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-md border border-dashed border-line-control bg-transparent text-fg-secondary transition-colors hover:border-accent-signal hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring';

const EMPTY_ADD_CHIP_CLASS =
  'inline-flex cursor-pointer items-center gap-1 rounded-md border border-dashed border-line-control px-2.5 py-1 text-[0.75rem] font-medium whitespace-nowrap text-fg-secondary transition-colors hover:border-accent-signal hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring';

export function NodeRelationsCard({
  chains,
  boundProviders,
  coreConfigured = true,
  mirrorsSlot,
  onOpenProvidersTab,
  canMutate = true,
}: {
  chains: readonly Schemas['ChainDTO'][];
  boundProviders: readonly Schemas['NodeBoundProviderDTO'][];
  coreConfigured?: boolean;
  mirrorsSlot?: ReactNode;
  onOpenProvidersTab?: () => void;
  canMutate?: boolean;
}) {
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
      <h3 className="type-heading text-fg">{t('nodes.header.routingCardTitle')}</h3>

      <dl className="m-0 flex flex-1 flex-col divide-y divide-line-divider/70">
        <div className="flex flex-1 items-center justify-between gap-4 py-2.5 first:pt-0 last:pb-0">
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
                    className="inline-flex max-w-[12.5rem] min-w-0 items-center gap-1.5 rounded-md border border-line-hairline bg-elevated/70 px-2.5 py-1 text-[0.75rem] font-medium text-fg transition-colors hover:border-line-control-hover hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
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
                        className="inline-flex shrink-0 cursor-pointer items-center rounded-md border border-line-hairline bg-capsule px-2 py-1 text-[0.75rem] font-medium whitespace-nowrap text-fg-secondary transition-colors hover:border-line-control-hover hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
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

        <div className="flex flex-1 items-center justify-between gap-4 py-2.5 first:pt-0 last:pb-0">
          <dt className="type-meta shrink-0 text-fg-muted">{t('nodes.header.configuredProviders')}</dt>
          <dd className="m-0 flex min-w-0 flex-wrap items-center justify-end gap-1.5">
            {boundProviders.length > 0 ? (
              <>
                {boundProviders.map((provider) => (
                  <button
                    key={provider.id}
                    type="button"
                    onClick={onOpenProvidersTab}
                    title={provider.name}
                    className="inline-flex max-w-[12.5rem] min-w-0 cursor-pointer items-center gap-1.5 rounded-md border border-line-hairline bg-elevated/70 px-2.5 py-1 text-[0.75rem] font-medium text-fg transition-colors hover:border-line-control-hover hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
                  >
                    <ProviderLogo
                      kind={provider.kind}
                      category={provider.category}
                      size="xs"
                      className="size-4 border-0 bg-transparent"
                    />
                    <span translate="no" className="truncate">
                      {provider.name}
                    </span>
                  </button>
                ))}
                {onOpenProvidersTab && canMutate ? (
                  <button
                    type="button"
                    data-testid="node-bind-provider-button"
                    aria-label={t('nodes.addDrawer.bindProviderButton')}
                    title={t('nodes.addDrawer.bindProviderButton')}
                    onClick={onOpenProvidersTab}
                    className={INLINE_ADD_BTN_CLASS}
                  >
                    <Plus size={12} aria-hidden="true" />
                  </button>
                ) : null}
              </>
            ) : onOpenProvidersTab && canMutate ? (
              <button
                type="button"
                data-testid="node-bind-provider-button"
                onClick={onOpenProvidersTab}
                className={EMPTY_ADD_CHIP_CLASS}
              >
                <Plus size={12} aria-hidden="true" />
                <span>{t('nodes.addDrawer.bindProviderButton')}</span>
              </button>
            ) : (
              <span className="type-meta text-fg-muted">—</span>
            )}
          </dd>
        </div>

        {mirrorsSlot ? <div className="flex flex-1 items-center pt-2.5">{mirrorsSlot}</div> : null}
      </dl>
    </section>
  );
}
