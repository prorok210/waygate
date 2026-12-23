import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { Button, Drawer, InsetMiniTile, StatusBadge } from '@/common/ui';
import type { StatusVariant } from '@/common/ui';
import { useI18n } from '@/i18n';
import { findMatchingMute, formatMuteUntilShort } from '../model/alertMutes';

export interface AlertEventInspectorDrawerProps {
  event: Schemas['AlertEventDTO'] | null;
  activeMutes: readonly Schemas['AlertMuteDTO'][];
  onClose: () => void;
  onRequestMute?: (event: Schemas['AlertEventDTO']) => void;
}

function severityVariant(severity: Schemas['AlertEventDTO']['severity']): StatusVariant {
  return severity;
}

export function AlertEventInspectorDrawer({
  event,
  activeMutes,
  onClose,
  onRequestMute,
}: AlertEventInspectorDrawerProps) {
  const { t } = useI18n();

  const matchingMute = event && event.state === 'firing' ? findMatchingMute(event, activeMutes) : undefined;
  const mutedShort = matchingMute ? formatMuteUntilShort(matchingMute) : null;
  const mutedLabel = matchingMute
    ? mutedShort
      ? t('alerts.events.mutedUntil', { time: mutedShort })
      : t('alerts.events.mutedUntilResolved')
    : null;

  return (
    <Drawer
      open={Boolean(event)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      side="right"
      width={480}
      title={event ? t('alerts.inspector.title', { id: event.id }) : t('alerts.inspector.titleFallback')}
      subtitle={event?.rule_name || t('alerts.events.webhookEventFallback')}
      closeLabel={t('alerts.inspector.closeLabel')}
      footer={
        event ? (
          <>
            {event.state === 'firing' ? (
              mutedLabel ? (
                <StatusBadge variant="muted" size="sm" label={mutedLabel} />
              ) : onRequestMute ? (
                <Button variant="secondary" onClick={() => onRequestMute(event)}>
                  {t('alerts.inspector.muteTarget')}
                </Button>
              ) : null
            ) : null}
            <Button variant="primary" onClick={onClose}>
              {t('alerts.inspector.done')}
            </Button>
          </>
        ) : undefined
      }
    >
      {event ? (
        <div className="flex flex-col gap-4">
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge
              variant={severityVariant(event.severity)}
              label={
                event.severity === 'critical'
                  ? t('alerts.events.severityCritical')
                  : event.severity === 'warning'
                    ? t('alerts.events.severityWarning')
                    : t('alerts.events.severityInfo')
              }
            />
            <StatusBadge
              variant={
                event.state === 'firing'
                  ? mutedLabel
                    ? 'muted'
                    : severityVariant(event.severity)
                  : 'resolved'
              }
              label={
                event.state === 'firing'
                  ? mutedLabel
                    ? t('alerts.events.stateMuted')
                    : t('alerts.events.stateFiring')
                  : t('alerts.events.stateResolved')
              }
            />
            {event.state === 'firing' && mutedLabel ? (
              <StatusBadge variant="muted" label={mutedLabel} />
            ) : null}
          </div>

          <div className="grid grid-cols-2 gap-3">
            <InsetMiniTile label={t('alerts.inspector.firedAt')} value={formatUtcTimestamp(event.fired_at)} />
            <InsetMiniTile
              label={t('alerts.inspector.resolvedAt')}
              value={
                event.resolved_at
                  ? formatUtcTimestamp(event.resolved_at)
                  : t('alerts.inspector.resolvedActive')
              }
            />
            <InsetMiniTile label={t('alerts.inspector.source')} value={event.source} />
            <InsetMiniTile label={t('alerts.inspector.observedValue')} value={String(event.value)} />
          </div>

          <div className="flex flex-col gap-1.5 rounded-md border border-line-hairline bg-surface p-3.5">
            <span className="type-header text-fg-secondary">{t('alerts.inspector.messageLabel')}</span>
            <p className="type-body text-fg">{event.message}</p>
          </div>

          <div className="flex flex-col gap-1.5">
            <span className="type-header text-fg-secondary">{t('alerts.inspector.metaJsonLabel')}</span>
            <pre
              translate="no"
              className="type-mono overflow-x-auto rounded-md border border-line-hairline bg-input p-3.5 text-fg-code"
            >
              <code>{JSON.stringify(event.meta ?? {}, null, 2)}</code>
            </pre>
          </div>
        </div>
      ) : null}
    </Drawer>
  );
}
