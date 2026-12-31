import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { Button, Refresh, Switch } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface NodeIpDriftBannerProps {
  node: Schemas['NodeDTO'];
  applyPending?: boolean;
  canSyncDnsAfterApply?: boolean;
  syncDnsReadyAfterApply?: boolean;
  syncDnsDisabledReason?: string;
  onApplyDetectedIp?: (syncDnsAfter: boolean) => void;
  canMutate?: boolean;
}

export function NodeIpDriftBanner({
  node,
  applyPending = false,
  canSyncDnsAfterApply = false,
  syncDnsReadyAfterApply = false,
  syncDnsDisabledReason,
  onApplyDetectedIp,
  canMutate = true,
}: NodeIpDriftBannerProps) {
  const { t } = useI18n();
  const [syncDnsAfterApply, setSyncDnsAfterApply] = useState(true);

  const hasIpv4Drift = Boolean(node.ipv4_drift && node.detected_ipv4);
  const hasIpv6Drift = Boolean(node.ipv6_drift && node.detected_ipv6);
  if (!hasIpv4Drift && !hasIpv6Drift) return null;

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

  const effectiveSyncDns = canSyncDnsAfterApply && syncDnsReadyAfterApply && syncDnsAfterApply;

  return (
    <div
      data-testid="host-ip-drift-banner"
      role="status"
      className="flex flex-col gap-3 rounded-lg border border-warn/40 bg-warn-tint/30 px-4 py-3.5 sm:px-5"
    >
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="type-table font-semibold text-fg">{t('nodes.ipTab.driftBannerTitle')}</span>
          <p className="type-meta text-fg-secondary">{t('nodes.ipTab.driftBannerDescription')}</p>
          <div className="mt-0.5 flex flex-wrap items-center gap-x-4 gap-y-0.5">
            {driftDiffs.map((line) => (
              <span key={line} translate="no" className="type-mono-sm break-all text-warn">
                {line}
              </span>
            ))}
          </div>
        </div>

        {canMutate && onApplyDetectedIp ? (
          <Button
            type="button"
            variant="primary"
            size="sm"
            className="shrink-0 self-start sm:self-center"
            leftIcon={<Refresh size={14} />}
            loading={applyPending}
            data-testid="apply-detected-ip-btn"
            onClick={() => onApplyDetectedIp(effectiveSyncDns)}
          >
            {t('nodes.ipTab.applyDetectedIp')}
          </Button>
        ) : null}
      </div>

      {canMutate && onApplyDetectedIp && canSyncDnsAfterApply ? (
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-warn/25 pt-2.5">
          <label
            htmlFor="node-notice-apply-detected-ip-sync-dns"
            className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg select-none"
            title={!syncDnsReadyAfterApply ? syncDnsDisabledReason : undefined}
          >
            <Switch
              id="node-notice-apply-detected-ip-sync-dns"
              aria-label={t('nodes.ipTab.syncDnsAfterApply')}
              checked={effectiveSyncDns}
              disabled={!syncDnsReadyAfterApply || applyPending}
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
  );
}
