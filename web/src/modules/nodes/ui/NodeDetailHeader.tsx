import type { NodeDetailDTO } from '@/api/types';
import { Button, InlineAlertBanner, LiveDot, Refresh, SegmentedControl, StatusBadge } from '@/common/ui';
import type { LiveDotTone } from '@/common/ui';
import { useI18n } from '@/i18n';
import { getMTLSCertBadgeSpec, getNodeHealthDisplay, nodeNeedsAttention } from '../model/nodeValidation';
import { NodeTransportBadges } from './NodeTransportBadges';

export interface NodeDetailActionsProps {
  enabled: boolean;
  canRebootVm: boolean;
  syncPending: boolean;
  restartPending: boolean;
  onSync: () => void;
  onRestart: () => void;
  onReboot: () => void;
  onDelete: () => void;
}

export function NodeDetailActions({
  enabled,
  canRebootVm,
  syncPending,
  restartPending,
  onSync,
  onRestart,
  onReboot,
  onDelete,
}: NodeDetailActionsProps) {
  const { t } = useI18n();
  return (
    <>
      <Button
        variant="secondary"
        size="md"
        leftIcon={<Refresh size={15} />}
        loading={syncPending}
        disabled={!enabled}
        onClick={onSync}
      >
        {t('nodes.sync')}
      </Button>
      <Button variant="secondary" size="md" loading={restartPending} disabled={!enabled} onClick={onRestart}>
        {t('nodes.restartCore')}
      </Button>
      {canRebootVm ? (
        <Button variant="secondary" size="md" onClick={onReboot}>
          {t('nodes.rebootVm')}
        </Button>
      ) : null}
      <Button variant="danger-outline" size="md" onClick={onDelete}>
        {t('nodes.delete')}
      </Button>
    </>
  );
}

export interface NodeDetailHeaderProps {
  detail: NodeDetailDTO;
  coreSwitchPending?: boolean;
  onRequestCoreSwitch?: (nextCoreType: string) => void;
}

export function NodeDetailHeader({
  detail,
  coreSwitchPending = false,
  onRequestCoreSwitch,
}: NodeDetailHeaderProps) {
  const { t } = useI18n();
  const { node, mtls_cert, xray_status } = detail;
  const health = getNodeHealthDisplay(node, xray_status.xray_up);
  const mtlsSpec = getMTLSCertBadgeSpec(mtls_cert.status, mtls_cert.days_left);

  const healthLabelMap = {
    disabled: t('nodes.health.disabled'),
    pendingFirstPoll: t('nodes.health.pendingFirstPoll'),
    unreachable: t('nodes.health.unreachable'),
    degraded: t('nodes.health.degraded'),
    up: t('nodes.health.up'),
  } as const;

  const mtlsLabel =
    mtlsSpec.status === 'valid'
      ? mtlsSpec.daysLeft !== undefined
        ? t('nodes.mtls.validDays', { days: mtlsSpec.daysLeft })
        : t('nodes.mtls.valid')
      : mtlsSpec.status === 'expiring_soon'
        ? mtlsSpec.daysLeft !== undefined
          ? t('nodes.mtls.expiringDays', { days: mtlsSpec.daysLeft })
          : t('nodes.mtls.expiringSoon')
        : mtlsSpec.status === 'expired'
          ? t('nodes.mtls.expired')
          : t('nodes.mtls.unavailable');

  const currentCoreType = node.core_type || 'xray';
  const coreOptions = [
    { value: 'xray', label: t('nodes.coreDriver.xrayOption') },
    { value: 'haproxy', label: t('nodes.coreDriver.haproxyOption') },
    ...(currentCoreType !== 'xray' && currentCoreType !== 'haproxy'
      ? [{ value: currentCoreType, label: currentCoreType }]
      : []),
  ];

  const healthDotTone: LiveDotTone =
    health.status === 'up'
      ? 'ok'
      : health.status === 'degraded'
        ? 'warn'
        : health.status === 'pendingFirstPoll'
          ? 'info'
          : health.status === 'unreachable'
            ? 'crit'
            : 'muted';
  const healthDotLive =
    health.status === 'up' || health.status === 'degraded' || health.status === 'pendingFirstPoll';

  return (
    <div className="flex flex-col gap-3">
      <div className="waygate-card flex flex-wrap items-center justify-between gap-3 rounded-lg border border-line-hairline bg-surface px-4 py-3">
        <div className="flex flex-wrap items-center gap-3">
          <div className="inline-flex items-center gap-2">
            <LiveDot tone={healthDotTone} live={healthDotLive} size="sm" />
            <StatusBadge tone={health.tone} label={healthLabelMap[health.status]} />
          </div>
          <StatusBadge variant={node.core_type === 'haproxy' ? 'haproxy' : 'xray'} />
          {node.public_ipv4 ? (
            <span translate="no" className="type-mono-sm text-fg">
              {node.public_ipv4}
            </span>
          ) : null}
          {node.wg_ip ? (
            <span translate="no" className="type-mono-sm text-fg-secondary">
              wg0 {node.wg_ip}
            </span>
          ) : null}
          <StatusBadge tone={mtlsSpec.tone} label={mtlsLabel} />
          <NodeTransportBadges node={node} />
        </div>

        {onRequestCoreSwitch ? (
          <div className="flex flex-wrap items-center gap-2">
            <span className="type-meta text-fg-secondary">{t('nodes.coreDriver.label')}</span>
            <SegmentedControl
              aria-label={t('nodes.coreDriver.ariaLabel')}
              size="sm"
              value={currentCoreType}
              disabled={coreSwitchPending}
              onValueChange={(next) => {
                if (next !== currentCoreType) {
                  onRequestCoreSwitch(next);
                }
              }}
              options={coreOptions}
            />
          </div>
        ) : null}
      </div>

      {nodeNeedsAttention(node) ? (
        <InlineAlertBanner
          severity="error"
          code={t('nodes.overview.nodeErrorTitle')}
          message={node.last_error}
        />
      ) : null}
    </div>
  );
}
