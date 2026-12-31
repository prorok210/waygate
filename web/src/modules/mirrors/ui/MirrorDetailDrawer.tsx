import { Link } from '@tanstack/react-router';
import { formatUtcTimestamp } from '@/common/format';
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
  PauseIcon,
  PlayIcon,
  Probe,
  Refresh,
  StatusBadge,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import type { MirrorRecordDTO } from '../api/mirrors.queries';
import { getMirrorCertExpiryStatus, isACMETLSMode } from '../model/mirrorValidation';
import { MirrorStatusBadge } from './MirrorStatusBadge';

export interface MirrorDetailDrawerProps {
  mirror: MirrorRecordDTO | null;
  busy?: boolean;
  canMutate?: boolean;
  onClose: () => void;
  onCheck?: (mirror: MirrorRecordDTO) => void;
  onRenew?: (mirror: MirrorRecordDTO) => void;
  onToggleEnabled?: (mirror: MirrorRecordDTO, enabled: boolean) => void;
  onEdit?: (mirror: MirrorRecordDTO) => void;
}

export function MirrorDetailDrawer({
  mirror,
  busy = false,
  canMutate = true,
  onClose,
  onCheck,
  onRenew,
  onToggleEnabled,
  onEdit,
}: MirrorDetailDrawerProps) {
  const { t } = useI18n();
  const expiry = mirror ? getMirrorCertExpiryStatus(mirror.cert_not_after) : null;
  const canRenew = Boolean(mirror && isACMETLSMode(mirror.tls_mode) && onRenew);
  const nodeLabel = mirror ? mirror.node_name || `#${mirror.node_id}` : '';

  return (
    <EntityDetailDrawer
      open={Boolean(mirror)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={520}
      title={mirror ? mirror.domain || mirror.url : ''}
      testId="mirror-detail-drawer"
      editTestId="mirror-detail-edit-button"
      onEdit={mirror && canMutate && onEdit ? () => onEdit(mirror) : undefined}
      editLabel={t('mirrors.actions.edit')}
      leadingActions={
        mirror && canMutate ? (
          <>
            {onCheck ? (
              <Button
                type="button"
                variant="secondary"
                size="md"
                leftIcon={<Probe size={14} />}
                loading={busy}
                disabled={!mirror.enabled || busy}
                onClick={() => onCheck(mirror)}
              >
                {t('mirrors.actions.checkNow')}
              </Button>
            ) : null}
            {onToggleEnabled ? (
              <Button
                type="button"
                variant="ghost"
                size="md"
                leftIcon={mirror.enabled ? <PauseIcon size={14} /> : <PlayIcon size={14} />}
                disabled={busy}
                onClick={() => onToggleEnabled(mirror, !mirror.enabled)}
              >
                {mirror.enabled ? t('mirrors.actions.disable') : t('mirrors.actions.enable')}
              </Button>
            ) : null}
          </>
        ) : undefined
      }
      badges={
        mirror ? (
          <>
            <MirrorStatusBadge status={mirror.status} />
            {!mirror.enabled && mirror.status !== 'disabled' ? (
              <StatusBadge variant="disabled" label={t('common.disabled')} size="sm" />
            ) : null}
            {mirror.auto_dns ? (
              <StatusBadge
                tone={mirror.dns_proxied ? 'info' : 'ok'}
                size="sm"
                label={
                  mirror.dns_proxied ? t('mirrors.cert.autoDnsProxied') : t('mirrors.cert.autoDnsDirect')
                }
              />
            ) : null}
            {expiry?.level === 'expired' ? (
              <StatusBadge tone="crit" size="sm" label={t('mirrors.cert.expired')} />
            ) : expiry?.level === 'expiring' ? (
              <StatusBadge
                tone="warn"
                size="sm"
                label={t('mirrors.cert.expiringSoon', { days: expiry.daysLeft ?? 0 })}
              />
            ) : null}
          </>
        ) : undefined
      }
      banner={
        mirror && (mirror.last_error || mirror.acme_last_error) ? (
          <div className="flex flex-col gap-2">
            {mirror.last_error ? (
              <InlineAlertBanner
                severity="error"
                title={
                  mirror.consecutive_failures > 0
                    ? `${t('mirrors.detail.errorBannerTitle')} (${t('mirrors.check.failuresCount', { count: mirror.consecutive_failures })})`
                    : t('mirrors.detail.errorBannerTitle')
                }
                message={mirror.last_error}
              />
            ) : null}
            {mirror.acme_last_error ? (
              <InlineAlertBanner
                severity="warning"
                title={t('mirrors.detail.acmeErrorTitle')}
                message={mirror.acme_last_error}
              />
            ) : null}
          </div>
        ) : undefined
      }
    >
      {mirror ? (
        <>
          <DetailMetricGrid>
            <InsetMiniTile
              label={t('mirrors.detail.tileLatency')}
              value={
                mirror.last_latency_ms > 0
                  ? t('mirrors.check.latencyMs', { ms: mirror.last_latency_ms })
                  : '—'
              }
            />
            <DetailTimestampTile
              label={t('mirrors.detail.tileLastCheck')}
              iso={mirror.last_check_at}
              fallback={t('mirrors.check.never')}
            />
          </DetailMetricGrid>

          <DetailSection title={t('mirrors.detail.sectionEndpoint')}>
            <DetailList>
              <DetailRow label={t('mirrors.detail.fieldUrl')} value={mirror.url} copyable />
              <DetailRow label={t('mirrors.detail.fieldNode')}>
                <Link
                  to="/nodes/$id"
                  params={{ id: String(mirror.node_id) }}
                  onClick={onClose}
                  aria-label={t('mirrors.detail.inspectNodeAria', { name: nodeLabel })}
                  className="text-[0.8125rem] font-medium text-accent-signal hover:underline"
                >
                  <span translate="no">{nodeLabel}</span>
                </Link>
              </DetailRow>
              <DetailRow
                label={t('mirrors.detail.fieldListenMode')}
                value={t(`mirrors.modes.${mirror.listen_mode}`)}
              />
              <DetailRow label={t('mirrors.detail.fieldPort')} value={`:${mirror.listen_port}`} mono />
            </DetailList>
          </DetailSection>

          <DetailSection
            title={t('mirrors.detail.sectionTlsDns')}
            action={
              canMutate && canRenew ? (
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  leftIcon={<Refresh size={13} />}
                  disabled={busy}
                  onClick={() => onRenew?.(mirror)}
                >
                  {t('mirrors.actions.renewTls')}
                </Button>
              ) : undefined
            }
          >
            <DetailList>
              <DetailRow
                label={t('mirrors.detail.fieldTlsMode')}
                value={t(`mirrors.tlsModes.${mirror.tls_mode}`)}
              />
              {mirror.cert_issuer ? (
                <DetailRow label={t('mirrors.detail.fieldCertIssuer')} value={mirror.cert_issuer} />
              ) : null}
              <DetailRow
                label={t('mirrors.detail.fieldCertExpiry')}
                value={
                  mirror.cert_not_after ? formatUtcTimestamp(mirror.cert_not_after) : t('mirrors.cert.noCert')
                }
                mono={Boolean(mirror.cert_not_after)}
              />
              {mirror.cert_fingerprint ? (
                <DetailRow
                  label={t('mirrors.detail.fieldCertFingerprint')}
                  value={mirror.cert_fingerprint}
                  copyable
                />
              ) : null}
              {mirror.acme_provider ? (
                <DetailRow label={t('mirrors.detail.fieldAcmeProvider')} value={mirror.acme_provider} mono />
              ) : null}
              {mirror.acme_email ? (
                <DetailRow label={t('mirrors.detail.fieldAcmeEmail')} value={mirror.acme_email} copyable />
              ) : null}
              {mirror.acme_last_renew_at ? (
                <DetailRow
                  label={t('mirrors.detail.fieldAcmeRenewed')}
                  value={formatUtcTimestamp(mirror.acme_last_renew_at)}
                  mono
                />
              ) : null}
              {!mirror.auto_dns ? (
                <DetailRow label={t('mirrors.detail.fieldAutoDns')} value={t('common.disabled')} />
              ) : null}
              {mirror.dns_zone_name ? (
                <DetailRow label={t('mirrors.detail.fieldDnsZone')} value={mirror.dns_zone_name} copyable />
              ) : null}
            </DetailList>
          </DetailSection>

          <DetailSection title={t('mirrors.detail.sectionMeta')}>
            <DetailList>
              <DetailRow
                label={t('mirrors.detail.fieldCreated')}
                value={formatUtcTimestamp(mirror.created_at)}
                mono
              />
              <DetailRow
                label={t('mirrors.detail.fieldUpdated')}
                value={formatUtcTimestamp(mirror.updated_at)}
                mono
              />
            </DetailList>
          </DetailSection>
        </>
      ) : null}
    </EntityDetailDrawer>
  );
}
