import type { IPCheckDTO, IPRotationDTO, NodeBoundProviderDTO, NodeDTO } from '@/api/types';
import { Button, InlineAlertBanner, Probe, Refresh, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface NodeIPStatusCardProps {
  node: NodeDTO;
  ipProvider: NodeBoundProviderDTO | null;
  dnsProvider?: NodeBoundProviderDTO | null;
  latestIpv4Check: IPCheckDTO | null;
  latestIpv6Check: IPCheckDTO | null;
  activeRotation: IPRotationDTO | null;
  runCheckPending: boolean;
  embedded?: boolean;
  onRunCheck: () => void;
  onOpenChangeIp: () => void;
}

export function NodeIPStatusCard({
  node,
  ipProvider,
  latestIpv4Check,
  latestIpv6Check,
  activeRotation,
  runCheckPending,
  embedded = false,
  onRunCheck,
  onOpenChangeIp,
}: NodeIPStatusCardProps) {
  const { t } = useI18n();

  const renderCheckPill = (check: IPCheckDTO | null) => {
    if (!check) {
      return <StatusBadge variant="muted" label={t('nodes.ipTab.uncheckedLabel')} size="sm" />;
    }
    return (
      <StatusBadge
        variant={check.ok ? 'up' : 'failed'}
        label={
          check.ok ? `${t('ip.checks.statusReachable')} · ${check.rtt_ms}ms` : t('ip.checks.statusFailed')
        }
        size="sm"
      />
    );
  };

  const automationBadge = ipProvider?.capabilities.can_rotate_ip ? (
    <StatusBadge variant="in_sync" label={t('nodes.ipTab.capAutoRotate')} size="sm" />
  ) : ipProvider?.capabilities.can_allocate_ip ? (
    <StatusBadge variant="in_sync" label={t('nodes.ipTab.capAutoAllocate')} size="sm" />
  ) : (
    <StatusBadge variant="muted" label={t('nodes.ipTab.capManualStaged')} size="sm" />
  );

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
          {automationBadge}
        </div>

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
          <Button
            variant="primary"
            size="sm"
            leftIcon={<Refresh size={14} />}
            disabled={Boolean(activeRotation)}
            title={
              activeRotation ? t('nodes.ipTab.changeIpLockedHint', { id: activeRotation.id }) : undefined
            }
            onClick={onOpenChangeIp}
          >
            {t('nodes.ipTab.changeIp')}
          </Button>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div className="flex items-center justify-between gap-3 rounded-md border border-line-hairline bg-input/60 px-3.5 py-2.5">
          <div className="flex min-w-0 flex-col gap-0.5">
            <span className="type-header text-fg-muted">{t('nodes.header.ipv4Label')}</span>
            <span translate="no" className="type-mono-sm truncate text-fg">
              {node.public_ipv4 || '—'}
            </span>
          </div>
          {renderCheckPill(latestIpv4Check)}
        </div>

        <div className="flex items-center justify-between gap-3 rounded-md border border-line-hairline bg-input/60 px-3.5 py-2.5">
          <div className="flex min-w-0 flex-col gap-0.5">
            <span className="type-header text-fg-muted">{t('nodes.header.ipv6Label')}</span>
            <span translate="no" className="type-mono-sm truncate text-fg">
              {node.public_ipv6 || '—'}
            </span>
          </div>
          {renderCheckPill(latestIpv6Check)}
        </div>
      </div>

      {activeRotation ? (
        <InlineAlertBanner
          severity="warning"
          message={t('nodes.ipTab.activeRotationBanner', { id: activeRotation.id })}
        />
      ) : null}
    </section>
  );
}
