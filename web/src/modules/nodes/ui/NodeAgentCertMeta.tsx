import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { formatUtcTimestamp } from '@/common/format';
import { useI18n } from '@/i18n';
import { getMTLSCertBadgeSpec } from '../model/nodeValidation';

export interface NodeAgentCertMetaProps {
  node: Schemas['NodeDTO'];
  mtlsCert: Schemas['NodeDetailDTO']['mtls_cert'];
}

function formatShortUtcDate(iso: string): string {
  const parsed = new Date(iso);
  if (Number.isNaN(parsed.getTime())) return iso;
  return parsed.toISOString().slice(0, 10);
}

function truncateSerial(serial: string): string {
  if (serial.length <= 16) return serial;
  return `${serial.slice(0, 12)}…`;
}

export function NodeAgentCertMeta({ node, mtlsCert }: NodeAgentCertMetaProps) {
  const { t } = useI18n();
  const mtlsSpec = getMTLSCertBadgeSpec(mtlsCert.status, mtlsCert.days_left);

  const effectiveSerial = (mtlsCert.serial || node.last_cert_serial_hex || '').trim();
  const effectiveNotAfter = (mtlsCert.not_after || node.last_cert_expires_at || '').trim();
  const shortDate = effectiveNotAfter ? formatShortUtcDate(effectiveNotAfter) : '';

  const certLabel =
    mtlsSpec.status === 'valid'
      ? shortDate
        ? t('nodes.header.certValidUntil', { date: shortDate })
        : mtlsSpec.daysLeft !== undefined
          ? t('nodes.header.certValidDays', { days: mtlsSpec.daysLeft })
          : t('nodes.header.certValid')
      : mtlsSpec.status === 'expiring_soon'
        ? mtlsSpec.daysLeft !== undefined && shortDate
          ? t('nodes.header.certExpiringUntil', { days: mtlsSpec.daysLeft, date: shortDate })
          : mtlsSpec.daysLeft !== undefined
            ? t('nodes.header.certExpiringDays', { days: mtlsSpec.daysLeft })
            : t('nodes.header.certExpiringSoon')
        : mtlsSpec.status === 'expired'
          ? t('nodes.header.certExpired')
          : t('nodes.header.certUnavailable');

  const mtlsTextClass =
    mtlsSpec.status === 'expired'
      ? 'text-crit'
      : mtlsSpec.status === 'expiring_soon'
        ? 'text-warn'
        : 'text-fg-secondary';

  const mtlsTooltip = [
    mtlsCert.subject_cn,
    effectiveSerial ? `${t('nodes.header.certSerialLabel')}: ${effectiveSerial}` : null,
    effectiveNotAfter ? formatUtcTimestamp(effectiveNotAfter) : null,
  ]
    .filter(Boolean)
    .join(' · ');

  return (
    <div className="flex max-w-full min-w-0 flex-col items-start gap-0.5">
      <span
        className={cn('type-mono-sm max-w-full break-words tabular-nums sm:truncate', mtlsTextClass)}
        title={mtlsTooltip || undefined}
      >
        {certLabel}
      </span>
      {effectiveSerial ? (
        <span
          data-testid="node-cert-meta"
          className="type-mono-sm max-w-full leading-snug break-words text-fg-muted tabular-nums sm:truncate"
          title={mtlsTooltip || undefined}
        >
          {t('nodes.header.certSerialLabel')} <span translate="no">{truncateSerial(effectiveSerial)}</span>
        </span>
      ) : null}
    </div>
  );
}
