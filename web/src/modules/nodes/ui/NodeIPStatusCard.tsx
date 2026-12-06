import type { IPCheckDTO, IPRotationDTO, NodeBoundProviderDTO, NodeDTO } from '@/api/types';
import { Button, InlineAlertBanner, Probe, Refresh, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface NodeIPStatusCardProps {
  node: NodeDTO;
  ipProvider: NodeBoundProviderDTO | null;
  dnsProvider: NodeBoundProviderDTO | null;
  latestIpv4Check: IPCheckDTO | null;
  latestIpv6Check: IPCheckDTO | null;
  activeRotation: IPRotationDTO | null;
  runCheckPending: boolean;
  onRunCheck: () => void;
  onOpenChangeIp: () => void;
}

export function NodeIPStatusCard({
  node,
  ipProvider,
  dnsProvider,
  latestIpv4Check,
  latestIpv6Check,
  activeRotation,
  runCheckPending,
  onRunCheck,
  onOpenChangeIp,
}: NodeIPStatusCardProps) {
  const { t } = useI18n();
  const domainValue = (node.dns_provider_meta?.record_name || node.public_domain || '').trim();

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

  return (
    <section
      aria-label={t('nodes.ipTab.title')}
      className="waygate-card flex flex-col gap-4 rounded-xl border border-line-rim bg-surface p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex flex-col gap-1">
          <h3 className="type-heading text-fg">{t('nodes.ipTab.title')}</h3>
          <p className="type-meta text-fg-secondary">
            {ipProvider
              ? t('nodes.ipTab.boundIpProvider', { name: ipProvider.name, kind: ipProvider.kind })
              : t('nodes.ipTab.noIpProvider')}
            {dnsProvider
              ? t('nodes.ipTab.boundDnsSuffix', { name: dnsProvider.name, kind: dnsProvider.kind })
              : ''}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="secondary"
            size="md"
            leftIcon={<Probe size={15} />}
            loading={runCheckPending}
            onClick={onRunCheck}
          >
            {t('nodes.ipTab.runIpCheck')}
          </Button>
          <Button
            variant="primary"
            size="md"
            leftIcon={<Refresh size={15} />}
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

      <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
        <div className="flex flex-col gap-1.5 rounded-md border border-line-hairline bg-input p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="type-header text-fg-muted">{t('nodes.header.ipv4Label')}</span>
            {renderCheckPill(latestIpv4Check)}
          </div>
          <span translate="no" className="type-mono-sm truncate text-fg">
            {node.public_ipv4 || '—'}
          </span>
        </div>

        <div className="flex flex-col gap-1.5 rounded-md border border-line-hairline bg-input p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="type-header text-fg-muted">
              {t('nodes.header.ipv6Label')}
              {node.publish_ipv6 ? ` · ${t('nodes.header.ipv6Published')}` : ''}
            </span>
            {renderCheckPill(latestIpv6Check)}
          </div>
          <span translate="no" className="type-mono-sm truncate text-fg">
            {node.public_ipv6 || '—'}
          </span>
        </div>

        <div className="flex flex-col gap-1.5 rounded-md border border-line-hairline bg-input p-3">
          <div className="flex flex-wrap items-center justify-between gap-1.5">
            <span className="type-header text-fg-muted">{t('nodes.ipTab.domainAndCaps')}</span>
            {ipProvider?.capabilities.can_rotate_ip ? (
              <StatusBadge variant="in_sync" label={t('nodes.ipTab.capAutoRotate')} size="sm" />
            ) : ipProvider?.capabilities.can_allocate_ip ? (
              <StatusBadge variant="in_sync" label={t('nodes.ipTab.capAutoAllocate')} size="sm" />
            ) : (
              <StatusBadge variant="muted" label={t('nodes.ipTab.capManualStaged')} size="sm" />
            )}
          </div>
          <span translate="no" className="type-mono-sm truncate text-fg">
            {domainValue || '—'}
          </span>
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
