import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  DetailList,
  DetailMetricGrid,
  DetailRow,
  DetailSection,
  DetailTimestampTile,
  EntityDetailDrawer,
  StatusBadge,
} from '@/common/ui';
import { useI18n } from '@/i18n';

export interface AlertMuteDetailDrawerProps {
  mute: Schemas['AlertMuteDTO'] | null;
  canMutate?: boolean;
  onClose: () => void;
  onRequestUnmute?: (mute: Schemas['AlertMuteDTO']) => void;
}

export function AlertMuteDetailDrawer({
  mute,
  canMutate = true,
  onClose,
  onRequestUnmute,
}: AlertMuteDetailDrawerProps) {
  const { t } = useI18n();

  const ruleLabel = mute ? mute.rule_name || t('alerts.mutes.allRulesScope') : '';
  const nodeLabel = mute ? mute.node_name || t('alerts.mutes.allNodesScope') : '';
  const modeLabel = !mute
    ? ''
    : mute.mode === 'until_resolved'
      ? t('alerts.mutes.modeUntilResolved')
      : t('alerts.mutes.modeDuration');

  return (
    <EntityDetailDrawer
      open={Boolean(mute)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={480}
      title={ruleLabel}
      testId="alert-mute-detail-drawer"
      leadingActions={
        mute ? (
          <>
            {canMutate && onRequestUnmute ? (
              <Button
                type="button"
                variant="danger-outline"
                size="md"
                onClick={() => {
                  onClose();
                  onRequestUnmute(mute);
                }}
              >
                {t('alerts.mutes.actionUnmuteNow')}
              </Button>
            ) : null}
            <Link
              to="/audit"
              search={{ target_kind: 'alert_mute' }}
              onClick={onClose}
              className="waygate-touch-target inline-flex h-9 items-center rounded-md border border-line-rim bg-elevated px-3 text-[0.8125rem] font-medium text-fg transition-colors hover:bg-elevated-hover"
            >
              {t('alerts.mutes.openAuditLog')}
            </Link>
          </>
        ) : undefined
      }
      badges={
        mute ? (
          <StatusBadge
            variant={mute.mode === 'until_resolved' ? 'info' : 'muted'}
            label={modeLabel}
            size="sm"
          />
        ) : undefined
      }
    >
      {mute ? (
        <>
          {mute.mode !== 'until_resolved' ? (
            <DetailMetricGrid>
              <DetailTimestampTile label={t('alerts.muteDetail.tileUntil')} iso={mute.muted_until} />
              <DetailTimestampTile label={t('alerts.muteDetail.tileCreatedAt')} iso={mute.created_at} />
            </DetailMetricGrid>
          ) : null}

          <DetailSection title={t('alerts.muteDetail.sectionTarget')}>
            <DetailList>
              <DetailRow label={t('alerts.muteDetail.fieldNode')}>
                {mute.node_id ? (
                  <Link
                    to="/nodes/$id"
                    params={{ id: String(mute.node_id) }}
                    onClick={onClose}
                    title={t('alerts.muteDetail.inspectNodeAria', { name: nodeLabel })}
                    className="text-[0.8125rem] font-medium text-accent-signal hover:underline"
                  >
                    <span translate="no">{nodeLabel}</span>
                  </Link>
                ) : (
                  <span className="text-[0.8125rem] text-fg">{nodeLabel}</span>
                )}
              </DetailRow>
              <DetailRow label={t('alerts.muteDetail.tileCreatedBy')} value={mute.created_by} mono />
              {mute.mode === 'until_resolved' ? (
                <DetailRow
                  label={t('alerts.muteDetail.tileCreatedAt')}
                  value={formatUtcTimestamp(mute.created_at)}
                  mono
                />
              ) : null}
            </DetailList>
          </DetailSection>

          <DetailSection title={t('alerts.muteDetail.sectionReason')}>
            <p className="type-body m-0 break-words text-fg">{mute.reason || t('alerts.mutes.noReason')}</p>
          </DetailSection>
        </>
      ) : null}
    </EntityDetailDrawer>
  );
}
