import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { ArrowUpRight, Button, ConfirmDialog, Drawer, InlineAlertBanner, Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useSubscriptionDelivery } from '../hooks/useSubscriptionDelivery';
import { extractSubscriptionOnlineIps } from '../model/formatters';
import { OnlineIpsList } from './OnlineIpsList';
import { SubscriptionDeliveryHero } from './SubscriptionDeliveryHero';
import { SubscriptionDevicesSection } from './SubscriptionDevicesSection';
import { SubscriptionIpHistorySection } from './SubscriptionIpHistorySection';
import { SubscriptionFormatPreview } from './SubscriptionFormatPreview';

export interface SubscriptionDeliveryDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  subscriptionId: number | null;
  initialSubscription?: Schemas['SubscriptionDTO'] | null;
  chains?: readonly Schemas['ChainDTO'][];
  nodes?: readonly Schemas['NodeDTO'][];
  onEditSubscription?: (sub: Schemas['SubscriptionDTO']) => void;
}

export function SubscriptionDeliveryDrawer({
  open,
  onOpenChange,
  subscriptionId,
  initialSubscription,
  chains,
  nodes,
  onEditSubscription,
}: SubscriptionDeliveryDrawerProps) {
  const { t } = useI18n();
  const delivery = useSubscriptionDelivery({
    open,
    subscriptionId,
    initialSubscription,
    chains,
    nodes,
  });

  const { sub } = delivery;

  return (
    <>
      <Drawer
        open={open}
        onOpenChange={onOpenChange}
        width={480}
        title={
          sub
            ? t('subscriptions.deliveryDrawer.titleWithName', { name: sub.name })
            : t('subscriptions.deliveryDrawer.titleFallback')
        }
        subtitle={sub ? `${sub.username} · ${sub.xray_email}` : undefined}
        closeLabel={t('common.close')}
        footer={
          sub ? (
            <>
              {onEditSubscription && delivery.canViewLinks ? (
                <Button variant="secondary" size="sm" onClick={() => onEditSubscription(sub)}>
                  {t('subscriptions.deliveryDrawer.editSubscription')}
                </Button>
              ) : null}
              <Button variant="ghost" size="sm" onClick={() => onOpenChange(false)}>
                {t('common.close')}
              </Button>
            </>
          ) : undefined
        }
      >
        {delivery.subLoading ? (
          <div className="flex flex-col gap-4">
            <Skeleton variant="card" height="220px" />
            <Skeleton variant="card" height="160px" />
          </div>
        ) : delivery.subErrorMessage && !sub ? (
          <InlineAlertBanner
            severity="error"
            message={delivery.subErrorMessage}
            action={{ label: t('common.retry'), onClick: delivery.retrySub }}
          />
        ) : sub ? (
          <div className="flex flex-col gap-5">
            {delivery.isInactive ? (
              <InlineAlertBanner
                severity="warning"
                message={t('subscriptions.deliveryDrawer.inactiveWarning')}
                action={delivery.quickAction}
              />
            ) : null}

            {delivery.canViewLinks ? (
              <>
                <SubscriptionDeliveryHero
                  sub={sub}
                  subUrl={delivery.subUrl}
                  safeQrUri={delivery.safeQrUri}
                  linksLoading={delivery.linksLoading}
                  copiedKey={delivery.copiedKey}
                  rotating={delivery.rotating}
                  deliverySources={delivery.deliverySources}
                  activeSourceId={delivery.activeSourceId}
                  defaultSourceId={delivery.defaultSourceId}
                  onSelectSource={delivery.selectSource}
                  onSetDefaultSource={delivery.setAsDefaultSource}
                  onCopy={(key, text, label) => void delivery.handleCopy(key, text, label)}
                  onRotateClick={delivery.openRotateConfirm}
                  onNavigateUser={() => onOpenChange(false)}
                  onManageMirrors={() => onOpenChange(false)}
                />

                <SubscriptionFormatPreview
                  activeTab={delivery.activeTab}
                  onTabChange={delivery.setActiveTab}
                  formats={delivery.activeFormats}
                  xrayUrl={delivery.xrayUrl}
                  xrayJsonUrl={delivery.xrayJsonUrl}
                  loading={delivery.linksLoading}
                  errorMessage={delivery.linksErrorMessage}
                  onRetry={delivery.retryLinks}
                  showSingboxXhttpWarning={delivery.hasXhttpNode || delivery.singboxApiUnprocessable}
                  copiedKey={delivery.copiedKey}
                  onCopy={(key, text, label) => void delivery.handleCopy(key, text, label)}
                />
              </>
            ) : (
              <div data-testid="delivery-viewer-restricted">
                <InlineAlertBanner
                  severity="info"
                  title={t('subscriptions.deliveryDrawer.viewerRestrictedTitle')}
                  message={t('subscriptions.deliveryDrawer.viewerRestrictedDesc')}
                />
              </div>
            )}

            <section
              aria-label={t('subscriptions.deliveryDrawer.assignedChainsAria')}
              className="rounded-lg border border-line-hairline bg-surface p-4"
            >
              <div className="mb-3 flex items-center justify-between gap-2">
                <h3 className="type-heading text-fg">
                  {t('subscriptions.deliveryDrawer.assignedChainsHeading', { count: sub.chains.length })}
                </h3>
              </div>

              {sub.chains.length === 0 ? (
                <p className="type-meta text-fg-muted">
                  {t('subscriptions.deliveryDrawer.noAssignedChains')}
                </p>
              ) : (
                <ul className="flex flex-col gap-2">
                  {sub.chains.map((chain) => (
                    <li
                      key={chain.chain_id}
                      className="flex items-center justify-between gap-3 rounded-md border border-line-divider bg-input px-3 py-2.5"
                    >
                      <div className="flex min-w-0 flex-col gap-0.5">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span translate="no" className="type-table text-fg">
                            {chain.chain_name}
                          </span>
                          {chain.chain_label ? (
                            <span className="type-meta text-fg-muted">· {chain.chain_label}</span>
                          ) : null}
                        </div>
                        {chain.client_uuid ? (
                          <div className="flex flex-wrap items-center gap-1.5">
                            <span className="type-mono-sm break-all whitespace-normal text-fg-secondary">
                              {t('subscriptions.deliveryDrawer.clientUuidPrefix')}{' '}
                              <span translate="no">{chain.client_uuid}</span>
                            </span>
                            <Button
                              variant="ghost"
                              size="sm"
                              className="h-6 px-1.5"
                              aria-label={`${t('common.copy')} ${t('subscriptions.deliveryDrawer.clientUuidPrefix')} ${chain.chain_name}`}
                              onClick={() =>
                                void delivery.handleCopy(
                                  `chain-uuid-${chain.chain_id}`,
                                  chain.client_uuid,
                                  `${chain.chain_name} UUID`,
                                )
                              }
                            >
                              {delivery.copiedKey === `chain-uuid-${chain.chain_id}`
                                ? t('subscriptions.deliveryDrawer.copied')
                                : t('common.copy')}
                            </Button>
                          </div>
                        ) : null}
                      </div>
                      <Link
                        to="/chains/$id"
                        params={{ id: String(chain.chain_id) }}
                        aria-label={t('subscriptions.deliveryDrawer.inspectChainAria', {
                          name: chain.chain_name,
                        })}
                        onClick={() => onOpenChange(false)}
                        className="waygate-touch-target inline-grid size-8 shrink-0 place-items-center rounded-full border border-line-rim bg-elevated text-fg hover:border-focus-ring hover:bg-elevated-hover"
                      >
                        <ArrowUpRight size={14} />
                      </Link>
                    </li>
                  ))}
                </ul>
              )}

              <p className="type-meta mt-3 text-fg-muted">
                {t('subscriptions.deliveryDrawer.sharedUuidHint')}
              </p>
            </section>

            <section
              aria-label={t('subscriptions.columns.onlineIps')}
              className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-line-hairline bg-surface px-4 py-3"
            >
              <span className="type-meta text-fg-muted">{t('subscriptions.columns.onlineIps')}</span>
              <OnlineIpsList ips={extractSubscriptionOnlineIps(sub)} />
            </section>

            <SubscriptionIpHistorySection subscriptionId={sub.id} open={open} />

            <SubscriptionDevicesSection
              subscriptionId={sub.id}
              open={open}
              canMutate={delivery.canViewLinks}
            />
          </div>
        ) : null}
      </Drawer>

      <ConfirmDialog
        open={delivery.rotateConfirmOpen}
        onOpenChange={delivery.setRotateConfirmOpen}
        variant="destructive"
        title={t('subscriptions.deliveryDrawer.rotateDialogTitle')}
        description={t('subscriptions.deliveryDrawer.rotateDialogDesc')}
        confirmLabel={
          delivery.rotateCredentials
            ? t('subscriptions.deliveryDrawer.rotateConfirmFull')
            : t('subscriptions.deliveryDrawer.rotateConfirmLinkOnly')
        }
        cancelLabel={t('common.cancel')}
        loading={delivery.rotating}
        onConfirm={delivery.confirmRotate}
      >
        <fieldset className="flex flex-col gap-2.5 border-0 p-0">
          <legend className="type-meta mb-1.5 font-medium text-fg-secondary">
            {t('subscriptions.deliveryDrawer.rotateModeLegend')}
          </legend>

          <label
            className={cn(
              'flex cursor-pointer items-start gap-2.5 rounded-md border px-3 py-2.5 transition-colors',
              delivery.rotateCredentials
                ? 'border-accent bg-surface'
                : 'border-line-hairline bg-input hover:border-line-rim',
            )}
          >
            <input
              type="radio"
              name="rotate-subscription-mode"
              value="full"
              checked={delivery.rotateCredentials}
              onChange={() => delivery.setRotateCredentials(true)}
              className="mt-0.5 size-4 shrink-0 accent-accent"
            />
            <span className="flex min-w-0 flex-col gap-0.5">
              <span className="flex flex-wrap items-center gap-1.5">
                <span className="type-table text-fg">
                  {t('subscriptions.deliveryDrawer.rotateModeFullLabel')}
                </span>
                <span className="type-meta rounded-sm bg-teal-tint px-1.5 py-0.5 font-medium text-accent-signal">
                  {t('subscriptions.deliveryDrawer.rotateModeFullBadge')}
                </span>
              </span>
              <span className="type-meta text-fg-secondary">
                {t('subscriptions.deliveryDrawer.rotateModeFullDesc')}
              </span>
            </span>
          </label>

          <label
            className={cn(
              'flex cursor-pointer items-start gap-2.5 rounded-md border px-3 py-2.5 transition-colors',
              !delivery.rotateCredentials
                ? 'border-accent bg-surface'
                : 'border-line-hairline bg-input hover:border-line-rim',
            )}
          >
            <input
              type="radio"
              name="rotate-subscription-mode"
              value="link_only"
              checked={!delivery.rotateCredentials}
              onChange={() => delivery.setRotateCredentials(false)}
              className="mt-0.5 size-4 shrink-0 accent-accent"
            />
            <span className="flex min-w-0 flex-col gap-0.5">
              <span className="type-table text-fg">
                {t('subscriptions.deliveryDrawer.rotateModeLinkOnlyLabel')}
              </span>
              <span className="type-meta text-fg-secondary">
                {t('subscriptions.deliveryDrawer.rotateModeLinkOnlyDesc')}
              </span>
            </span>
          </label>
        </fieldset>
      </ConfirmDialog>
    </>
  );
}
