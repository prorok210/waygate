import { Button, ConfirmDialog, InlineAlertBanner, Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useSubscriptionDevices } from '../hooks/useSubscriptionDevices';
import { formatDateTimeUTC } from '../model/formatters';

export interface SubscriptionDevicesSectionProps {
  subscriptionId: number | null;
  open: boolean;
  canMutate: boolean;
}

export function SubscriptionDevicesSection({
  subscriptionId,
  open,
  canMutate,
}: SubscriptionDevicesSectionProps) {
  const { t } = useI18n();
  const state = useSubscriptionDevices(subscriptionId, open);

  const heading =
    state.maxDevices > 0
      ? t('subscriptions.deliveryDrawer.devicesHeadingWithLimit', {
          count: state.devices.length,
          limit: state.maxDevices,
        })
      : t('subscriptions.deliveryDrawer.devicesHeading', { count: state.devices.length });

  const modeLabel =
    state.hwidMode === 'enforce'
      ? t('subscriptions.deliveryDrawer.devicesModeEnforce')
      : state.hwidMode === 'warn'
        ? t('subscriptions.deliveryDrawer.devicesModeWarn')
        : t('subscriptions.deliveryDrawer.devicesModeOff');

  return (
    <>
      <section
        aria-label={t('subscriptions.deliveryDrawer.devicesAria')}
        className="rounded-lg border border-line-hairline bg-surface p-4"
      >
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 className="type-heading text-fg">{heading}</h3>
          <span className="type-meta rounded-full border border-line-divider bg-elevated px-2.5 py-0.5 text-fg-secondary">
            {modeLabel}
          </span>
        </div>

        {state.isLoading ? (
          <Skeleton variant="card" height="72px" />
        ) : state.errorMessage ? (
          <InlineAlertBanner
            severity="error"
            message={state.errorMessage}
            action={{ label: t('common.retry'), onClick: state.retry }}
          />
        ) : state.devices.length === 0 ? (
          <p className="type-meta text-fg-muted">{t('subscriptions.deliveryDrawer.devicesEmpty')}</p>
        ) : (
          <ul className="flex flex-col gap-2">
            {state.devices.map((dev) => (
              <li
                key={dev.id}
                className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line-divider bg-input px-3 py-2.5"
              >
                <div className="flex min-w-0 flex-col gap-0.5">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span translate="no" className="type-mono-sm text-fg">
                      {t('subscriptions.deliveryDrawer.devicesPrefixLabel', { prefix: dev.hwid_prefix })}
                    </span>
                    {dev.device_label ? (
                      <span className="type-table truncate text-fg-secondary">{dev.device_label}</span>
                    ) : null}
                  </div>
                  {dev.user_agent ? (
                    <span className="type-meta truncate text-fg-secondary">{dev.user_agent}</span>
                  ) : null}
                  <span className="type-meta text-fg-muted">
                    {formatDateTimeUTC(dev.last_seen_at)} · {formatDateTimeUTC(dev.first_seen_at)}
                  </span>
                </div>
                {canMutate ? (
                  <Button
                    variant="danger-ghost"
                    size="sm"
                    className="min-h-10 shrink-0"
                    onClick={() => state.setRevokeTarget(dev)}
                  >
                    {t('subscriptions.deliveryDrawer.devicesRevoke')}
                  </Button>
                ) : null}
              </li>
            ))}
          </ul>
        )}
      </section>

      <ConfirmDialog
        open={state.revokeTarget !== null}
        onOpenChange={(next) => !next && state.setRevokeTarget(null)}
        variant="destructive"
        title={t('subscriptions.deliveryDrawer.devicesRevokeTitle')}
        description={
          state.revokeTarget
            ? t('subscriptions.deliveryDrawer.devicesRevokeDesc', {
                prefix: state.revokeTarget.hwid_prefix,
              })
            : ''
        }
        confirmLabel={t('subscriptions.deliveryDrawer.devicesRevoke')}
        cancelLabel={t('common.cancel')}
        loading={state.revoking}
        onConfirm={state.confirmRevoke}
      />
    </>
  );
}
