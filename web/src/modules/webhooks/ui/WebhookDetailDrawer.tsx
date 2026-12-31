import type { Schemas } from '@/api/types';
import { formatDateTime } from '@/common/format';
import {
  Button,
  DetailList,
  DetailMetricGrid,
  DetailRow,
  DetailSection,
  DetailTimestampTile,
  EntityDetailDrawer,
  InlineAlertBanner,
  InsetMiniTile,
  Pill,
  Probe,
  Refresh,
  StatusBadge,
  Terminal,
} from '@/common/ui';
import { useI18n } from '@/i18n';

export interface WebhookDetailDrawerProps {
  webhook: Schemas['EventWebhookDTO'] | null;
  testing?: boolean;
  onClose: () => void;
  onTest: (webhook: Schemas['EventWebhookDTO']) => void;
  onOpenDeliveries: (webhook: Schemas['EventWebhookDTO']) => void;
  onRotateSecret: (webhook: Schemas['EventWebhookDTO']) => void;
  onEdit: (webhook: Schemas['EventWebhookDTO']) => void;
}

export function WebhookDetailDrawer({
  webhook,
  testing = false,
  onClose,
  onTest,
  onOpenDeliveries,
  onRotateSecret,
  onEdit,
}: WebhookDetailDrawerProps) {
  const { t } = useI18n();
  const lastOk = Boolean(
    webhook?.last_status_code !== undefined &&
    webhook.last_status_code !== null &&
    webhook.last_status_code >= 200 &&
    webhook.last_status_code < 300,
  );

  return (
    <EntityDetailDrawer
      open={Boolean(webhook)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={520}
      title={webhook?.name ?? ''}
      testId="webhook-detail-drawer"
      editTestId="webhook-detail-edit-button"
      onEdit={webhook ? () => onEdit(webhook) : undefined}
      editLabel={t('webhooks.actions.edit')}
      leadingActions={
        webhook ? (
          <>
            <Button
              type="button"
              variant="secondary"
              size="md"
              leftIcon={<Probe size={14} />}
              loading={testing}
              onClick={() => onTest(webhook)}
            >
              {t('webhooks.actions.test')}
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="md"
              leftIcon={<Terminal size={14} />}
              onClick={() => {
                onClose();
                onOpenDeliveries(webhook);
              }}
            >
              {t('webhooks.actions.deliveries')}
            </Button>
          </>
        ) : undefined
      }
      badges={
        webhook ? (
          <>
            <StatusBadge
              variant={webhook.enabled ? 'active' : 'disabled'}
              label={webhook.enabled ? t('common.enabled') : t('common.disabled')}
              size="sm"
            />
            {webhook.last_delivery_at ? (
              <StatusBadge
                size="sm"
                variant={lastOk ? 'active' : 'failed'}
                label={
                  webhook.last_status_code
                    ? t('webhooks.statusOk', { code: webhook.last_status_code })
                    : t('webhooks.statusError')
                }
              />
            ) : null}
          </>
        ) : undefined
      }
      banner={
        webhook?.last_error ? (
          <InlineAlertBanner
            severity="error"
            title={t('webhooks.detail.lastErrorTitle')}
            message={webhook.last_error}
          />
        ) : undefined
      }
    >
      {webhook ? (
        <>
          <DetailMetricGrid>
            <InsetMiniTile
              label={t('webhooks.detail.tileTimeout')}
              value={`${webhook.timeout_seconds} ${t('common.unitSec')}`}
            />
            <DetailTimestampTile
              label={t('webhooks.detail.tileLastDelivery')}
              iso={webhook.last_delivery_at}
              fallback={t('webhooks.neverDelivered')}
            />
          </DetailMetricGrid>

          <DetailSection
            title={t('webhooks.detail.sectionEndpoint')}
            action={
              <Button
                type="button"
                variant="secondary"
                size="sm"
                leftIcon={<Refresh size={13} />}
                onClick={() => {
                  onClose();
                  onRotateSecret(webhook);
                }}
              >
                {t('webhooks.actions.rotateSecret')}
              </Button>
            }
          >
            <DetailList>
              <DetailRow label={t('webhooks.detail.fieldUrl')} value={webhook.url} copyable />
            </DetailList>
          </DetailSection>

          <DetailSection title={t('webhooks.detail.sectionEvents')} count={webhook.events.length}>
            <div className="flex flex-wrap gap-1.5">
              {webhook.events.map((ev) => (
                <Pill key={ev} size="sm" translate="no" className="mono bg-capsule text-fg">
                  {ev}
                </Pill>
              ))}
            </div>
          </DetailSection>

          <DetailSection title={t('webhooks.detail.sectionMeta')}>
            <DetailList>
              <DetailRow
                label={t('webhooks.detail.fieldCreated')}
                value={formatDateTime(webhook.created_at)}
                mono
              />
              <DetailRow
                label={t('webhooks.detail.fieldUpdated')}
                value={formatDateTime(webhook.updated_at)}
                mono
              />
            </DetailList>
          </DetailSection>
        </>
      ) : null}
    </EntityDetailDrawer>
  );
}
