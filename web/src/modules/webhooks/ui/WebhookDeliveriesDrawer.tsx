import type { Schemas } from '@/api/types';
import { formatDateTime } from '@/common/format';
import {
  Button,
  Drawer,
  EmptyState,
  InlineAlertBanner,
  Pill,
  Refresh,
  Select,
  Skeleton,
  StatusBadge,
  Terminal,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useWebhookDeliveries } from '../hooks/useWebhookDeliveries';
import { formatPayloadPreview, getDeliveryBadgeVariant } from '../model/webhookUtils';

export interface WebhookDeliveriesDrawerProps {
  webhook: Schemas['EventWebhookDTO'] | null;
  onClose: () => void;
}

export function WebhookDeliveriesDrawer({ webhook, onClose }: WebhookDeliveriesDrawerProps) {
  const { t } = useI18n();
  const state = useWebhookDeliveries(webhook);

  const from = state.total === 0 ? 0 : state.offset + 1;
  const to = Math.min(state.offset + state.items.length, state.total);

  return (
    <Drawer
      open={Boolean(webhook)}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      width={560}
      title={t('webhooks.deliveriesDrawer.title')}
      subtitle={webhook ? t('webhooks.deliveriesDrawer.subtitle', { name: webhook.name }) : undefined}
      closeLabel={t('common.dialog.closeAria')}
      footer={
        state.total > 0 ? (
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="type-meta text-fg-secondary">
              {t('webhooks.deliveriesDrawer.showingRange', { from, to, total: state.total })}
            </span>
            <div className="flex items-center gap-2">
              <Button variant="secondary" size="sm" disabled={!state.hasPrev} onClick={state.prevPage}>
                {t('webhooks.deliveriesDrawer.prevPage')}
              </Button>
              <Button variant="secondary" size="sm" disabled={!state.hasNext} onClick={state.nextPage}>
                {t('webhooks.deliveriesDrawer.nextPage')}
              </Button>
            </div>
          </div>
        ) : undefined
      }
    >
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <Select
            aria-label={t('webhooks.deliveriesDrawer.filterAria')}
            value={state.statusFilter}
            onChange={(event) =>
              state.setStatusFilter(event.target.value as 'all' | Schemas['EventWebhookDeliveryStatus'])
            }
            className="max-w-[200px]"
          >
            <option value="all">{t('webhooks.deliveryStatus.all')}</option>
            <option value="pending">{t('webhooks.deliveryStatus.pending')}</option>
            <option value="delivered">{t('webhooks.deliveryStatus.delivered')}</option>
            <option value="failed">{t('webhooks.deliveryStatus.failed')}</option>
            <option value="dead">{t('webhooks.deliveryStatus.dead')}</option>
          </Select>

          <Button
            variant="secondary"
            size="sm"
            leftIcon={<Refresh size={14} />}
            loading={state.isFetching && !state.isLoading}
            onClick={state.refresh}
          >
            {t('webhooks.deliveriesDrawer.refresh')}
          </Button>
        </div>

        {state.errorMessage ? (
          <InlineAlertBanner
            severity="error"
            message={state.errorMessage}
            action={{ label: t('settings.retry'), onClick: state.refresh }}
          />
        ) : state.isLoading ? (
          <div className="flex flex-col gap-2">
            <Skeleton variant="row" />
            <Skeleton variant="row" />
            <Skeleton variant="row" />
          </div>
        ) : state.items.length === 0 ? (
          <EmptyState
            icon={<Terminal size={20} />}
            title={t('webhooks.deliveriesDrawer.emptyTitle')}
            description={t('webhooks.deliveriesDrawer.emptyDescription')}
          />
        ) : (
          <div className="flex flex-col gap-3">
            {state.items.map((item) => (
              <article
                key={item.id}
                className="flex flex-col gap-2 rounded-md border border-line-hairline bg-capsule/40 p-3.5"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <StatusBadge
                      size="sm"
                      variant={getDeliveryBadgeVariant(item.status)}
                      label={t(`webhooks.deliveryStatus.${item.status}`)}
                    />
                    <Pill size="sm" translate="no" className="mono bg-elevated text-fg">
                      {item.event_type}
                    </Pill>
                    {item.http_status ? (
                      <span translate="no" className="type-mono-sm text-fg-secondary">
                        {t('webhooks.deliveriesDrawer.httpStatus', { code: item.http_status })}
                      </span>
                    ) : null}
                  </div>
                  <span className="type-meta text-fg-muted">
                    {t('webhooks.deliveriesDrawer.attempts', { count: item.attempts })}
                  </span>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 text-fg-secondary">
                  <code translate="no" className="type-mono-sm break-all">
                    {item.event_id}
                  </code>
                  <span translate="no" className="type-meta">
                    {formatDateTime(item.created_at)}
                  </span>
                </div>

                {item.error_message ? (
                  <p className="type-meta break-words text-crit">{item.error_message}</p>
                ) : null}

                <details className="rounded-sm bg-input/70 px-2.5 py-1.5">
                  <summary className="waygate-touch-target flex cursor-pointer items-center type-meta text-fg-secondary">
                    {t('webhooks.deliveriesDrawer.payloadLabel')}
                  </summary>
                  <pre
                    translate="no"
                    className="type-mono-sm mt-1.5 overflow-x-auto pb-1 whitespace-pre-wrap text-fg"
                  >
                    {formatPayloadPreview(item.payload_json)}
                  </pre>
                </details>
              </article>
            ))}
          </div>
        )}
      </div>
    </Drawer>
  );
}
