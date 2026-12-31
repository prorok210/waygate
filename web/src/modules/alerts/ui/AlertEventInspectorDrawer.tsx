import type { Schemas } from '@/api/types';
import {
  Button,
  DetailCodeBlock,
  DetailMetricGrid,
  DetailSection,
  DetailTimestampTile,
  EntityDetailDrawer,
  InsetMiniTile,
  StatusBadge,
} from '@/common/ui';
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
    <EntityDetailDrawer
      open={Boolean(event)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={480}
      title={event ? t('alerts.inspector.title', { id: event.id }) : t('alerts.inspector.titleFallback')}
      subtitle={event?.rule_name || t('alerts.events.webhookEventFallback')}
      closeLabel={t('alerts.inspector.closeLabel')}
      closeButtonLabel={t('alerts.inspector.done')}
      hideFooter={!event}
      leadingActions={
        event && event.state === 'firing' && !mutedLabel && onRequestMute ? (
          <Button variant="secondary" size="md" onClick={() => onRequestMute(event)}>
            {t('alerts.inspector.muteTarget')}
          </Button>
        ) : undefined
      }
      badges={
        event ? (
          <>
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
                  ? (mutedLabel ?? t('alerts.events.stateFiring'))
                  : t('alerts.events.stateResolved')
              }
            />
          </>
        ) : undefined
      }
    >
      {event ? (
        <>
          <DetailMetricGrid>
            <DetailTimestampTile label={t('alerts.inspector.firedAt')} iso={event.fired_at} />
            <DetailTimestampTile
              label={t('alerts.inspector.resolvedAt')}
              iso={event.resolved_at}
              fallback={t('alerts.inspector.resolvedActive')}
            />
            <InsetMiniTile label={t('alerts.inspector.source')} value={event.source} />
            <InsetMiniTile label={t('alerts.inspector.observedValue')} value={String(event.value)} />
          </DetailMetricGrid>

          <DetailSection title={t('alerts.inspector.messageLabel')}>
            <p className="type-body m-0 break-words text-fg">{event.message}</p>
          </DetailSection>

          <DetailSection title={t('alerts.inspector.metaJsonLabel')}>
            <DetailCodeBlock code={JSON.stringify(event.meta ?? {}, null, 2)} />
          </DetailSection>
        </>
      ) : null}
    </EntityDetailDrawer>
  );
}
