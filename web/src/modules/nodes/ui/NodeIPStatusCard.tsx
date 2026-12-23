import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { Button, EditIcon, Probe, Refresh, StatusBadge, Switch } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface NodeIPStatusCardProps {
  node: Schemas['NodeDTO'];
  latestIpv4Check: Schemas['IPCheckDTO'] | null;
  latestIpv6Check: Schemas['IPCheckDTO'] | null;
  runCheckPending: boolean;
  applyDetectedPending?: boolean;
  canSyncDnsAfterApply?: boolean;
  syncDnsReadyAfterApply?: boolean;
  syncDnsDisabledReason?: string;
  embedded?: boolean;
  onRunCheck: () => void;
  onEditIp?: () => void;
  onApplyDetectedIp?: (syncDnsAfter: boolean) => void;
  canMutate?: boolean;
}

export function NodeIPStatusCard({
  node,
  latestIpv4Check,
  latestIpv6Check,
  runCheckPending,
  applyDetectedPending = false,
  canSyncDnsAfterApply = false,
  syncDnsReadyAfterApply = false,
  syncDnsDisabledReason,
  embedded = false,
  onRunCheck,
  onEditIp,
  onApplyDetectedIp,
  canMutate = true,
}: NodeIPStatusCardProps) {
  const { t } = useI18n();
  const [syncDnsAfterApply, setSyncDnsAfterApply] = useState(true);

  const hasIpv4Drift = Boolean(node.ipv4_drift && node.detected_ipv4);
  const hasIpv6Drift = Boolean(node.ipv6_drift && node.detected_ipv6);
  const hasDrift = hasIpv4Drift || hasIpv6Drift;
  const hasAnyDetected = Boolean(node.detected_ipv4 || node.detected_ipv6);

  const sourceLabel =
    node.detected_ip_source === 'host_interface'
      ? t('nodes.ipTab.detectedSourceHostInterface')
      : node.detected_ip_source === 'tunnel_peer'
        ? t('nodes.ipTab.detectedSourceTunnelPeer')
        : null;

  const driftDiffs: string[] = [];
  if (hasIpv4Drift) {
    driftDiffs.push(
      t('nodes.ipTab.driftDeltaLine', {
        family: 'IPv4',
        configured: node.public_ipv4 || '—',
        detected: node.detected_ipv4 ?? '',
      }),
    );
  }
  if (hasIpv6Drift) {
    driftDiffs.push(
      t('nodes.ipTab.driftDeltaLine', {
        family: 'IPv6',
        configured: node.public_ipv6 || '—',
        detected: node.detected_ipv6 ?? '',
      }),
    );
  }

  const renderCheckPill = (check: Schemas['IPCheckDTO'] | null) => {
    if (!check) {
      return <StatusBadge variant="neutral" label={t('nodes.ipTab.uncheckedLabel')} size="sm" />;
    }
    return (
      <StatusBadge
        variant={check.ok ? 'up' : 'failed'}
        label={
          check.ok
            ? `${t('ip.checks.statusReachable')} · ${check.rtt_ms} ${t('common.unitMs')}`
            : t('ip.checks.statusFailed')
        }
        size="sm"
      />
    );
  };

  const detectionStatusBadge = hasDrift ? (
    <StatusBadge variant="drifted" label={t('nodes.ipTab.hostIpDriftBadge')} size="sm" />
  ) : hasAnyDetected ? (
    <StatusBadge variant="in_sync" label={t('nodes.ipTab.hostIpInSyncBadge')} size="sm" />
  ) : (
    <StatusBadge variant="neutral" label={t('nodes.ipTab.hostIpNotDetectedBadge')} size="sm" />
  );

  const renderFamilyCard = (params: {
    family: 'ipv4' | 'ipv6';
    label: string;
    configured: string;
    detected?: string;
    drifted: boolean;
    check: Schemas['IPCheckDTO'] | null;
  }) => {
    const { family, label, configured, detected, drifted, check } = params;
    return (
      <div
        data-testid={`node-ip-card-${family}`}
        className="flex flex-col gap-2 rounded-md border border-line-hairline bg-input/60 px-3.5 py-3"
      >
        <div className="flex items-center justify-between gap-2">
          <span className="type-header text-fg-muted">{label}</span>
          {renderCheckPill(check)}
        </div>

        <span translate="no" className="type-mono-sm truncate font-medium text-fg">
          {configured || '—'}
        </span>

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-line-divider/70 pt-2">
          <span className="type-meta text-fg-muted">
            {t('nodes.ipTab.detectedLabel')}:{' '}
            <span translate="no" className="type-mono-sm text-fg-secondary">
              {detected || '—'}
            </span>
          </span>
          {detected ? (
            <StatusBadge
              variant={drifted ? 'drifted' : 'in_sync'}
              label={drifted ? t('nodes.ipTab.ipFamilyDrifted') : t('nodes.ipTab.ipFamilyMatches')}
              size="sm"
            />
          ) : null}
        </div>
      </div>
    );
  };

  const effectiveSyncDns = canSyncDnsAfterApply && syncDnsReadyAfterApply && syncDnsAfterApply;

  return (
    <section
      aria-label={t('nodes.ipTab.ipEndpointsTitle')}
      className={
        embedded
          ? 'flex flex-col gap-4 p-5'
          : 'waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-5'
      }
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <h3 className="type-heading text-fg">{t('nodes.ipTab.ipEndpointsTitle')}</h3>
          {detectionStatusBadge}
        </div>

        {canMutate ? (
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="secondary"
              size="sm"
              leftIcon={<Probe size={14} />}
              loading={runCheckPending}
              onClick={onRunCheck}
            >
              {t('nodes.ipTab.runIpCheck')}
            </Button>
            {onEditIp ? (
              <Button
                variant="secondary"
                size="sm"
                leftIcon={<EditIcon size={14} />}
                data-testid="node-edit-ip-btn"
                onClick={onEditIp}
              >
                {t('nodes.ipTab.editIp')}
              </Button>
            ) : null}
          </div>
        ) : null}
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        {renderFamilyCard({
          family: 'ipv4',
          label: t('nodes.header.ipv4Label'),
          configured: node.public_ipv4,
          detected: node.detected_ipv4,
          drifted: hasIpv4Drift,
          check: latestIpv4Check,
        })}
        {renderFamilyCard({
          family: 'ipv6',
          label: t('nodes.header.ipv6Label'),
          configured: node.public_ipv6,
          detected: node.detected_ipv6,
          drifted: hasIpv6Drift,
          check: latestIpv6Check,
        })}
      </div>

      {sourceLabel || node.detected_ip_at ? (
        <div
          data-testid="host-ip-detection-meta"
          className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[0.75rem] text-fg-muted"
        >
          {sourceLabel ? <span>{t('nodes.ipTab.detectedViaSource', { source: sourceLabel })}</span> : null}
          {sourceLabel && node.detected_ip_at ? <span aria-hidden="true">·</span> : null}
          {node.detected_ip_at ? (
            <span className="type-mono-sm text-fg-secondary">{formatUtcTimestamp(node.detected_ip_at)}</span>
          ) : null}
        </div>
      ) : null}

      {hasDrift && onApplyDetectedIp ? (
        <div
          data-testid="host-ip-drift-banner"
          role="status"
          className="flex flex-col gap-3 rounded-md border border-warn/40 bg-warn-tint/30 p-3.5"
        >
          <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
            <div className="flex min-w-0 flex-1 flex-col gap-1">
              <span className="type-table font-semibold text-fg">{t('nodes.ipTab.driftBannerTitle')}</span>
              <p className="type-meta text-fg-secondary">{t('nodes.ipTab.driftBannerDescription')}</p>
              <div className="mt-1 flex flex-col gap-0.5">
                {driftDiffs.map((line) => (
                  <span key={line} translate="no" className="type-mono-sm break-all text-warn">
                    {line}
                  </span>
                ))}
              </div>
            </div>

            <Button
              type="button"
              variant="primary"
              size="sm"
              className="shrink-0 self-start"
              leftIcon={<Refresh size={14} />}
              loading={applyDetectedPending}
              data-testid="apply-detected-ip-btn"
              onClick={() => onApplyDetectedIp(effectiveSyncDns)}
            >
              {t('nodes.ipTab.applyDetectedIp')}
            </Button>
          </div>

          {canSyncDnsAfterApply ? (
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-warn/25 pt-2.5">
              <label
                htmlFor="apply-detected-ip-sync-dns"
                className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg select-none"
                title={!syncDnsReadyAfterApply ? syncDnsDisabledReason : undefined}
              >
                <Switch
                  id="apply-detected-ip-sync-dns"
                  aria-label={t('nodes.ipTab.syncDnsAfterApply')}
                  checked={effectiveSyncDns}
                  disabled={!syncDnsReadyAfterApply || applyDetectedPending}
                  onCheckedChange={setSyncDnsAfterApply}
                />
                <span>{t('nodes.ipTab.syncDnsAfterApply')}</span>
              </label>
              {!syncDnsReadyAfterApply && syncDnsDisabledReason ? (
                <span className="type-meta text-fg-muted">{syncDnsDisabledReason}</span>
              ) : null}
            </div>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
