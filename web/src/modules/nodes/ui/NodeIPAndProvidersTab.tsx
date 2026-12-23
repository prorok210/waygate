import type { Schemas } from '@/api/types';
import { formatHostPort, formatUtcTimestamp } from '@/common/format';
import { DataTable, StatusBadge } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { useNodeIPAndProviders } from '../hooks/useNodeIPAndProviders';
import { NodeIPStatusCard } from './NodeIPStatusCard';
import { NodeProvidersCard } from './NodeProvidersCard';

export interface NodeIPAndProvidersTabProps {
  detail: Schemas['NodeDetailDTO'];
  onEditNode?: () => void;
  canMutate?: boolean;
}

export function NodeIPAndProvidersTab({ detail, onEditNode, canMutate = true }: NodeIPAndProvidersTabProps) {
  const { t, lang } = useI18n();
  const tableLabels = useDataTableLabels();
  const { node, dns_provider } = detail;
  const state = useNodeIPAndProviders(detail);

  const checkColumns: DataTableColumn<Schemas['IPCheckDTO']>[] = [
    {
      key: 'checked_at',
      header: t('nodes.ipTab.colCheckedAt'),
      className: 'w-[196px] xl:w-[208px]',
      renderCell: (c) => (
        <span className="type-mono-sm whitespace-nowrap text-fg-secondary">
          {formatUtcTimestamp(c.checked_at)}
        </span>
      ),
    },
    {
      key: 'family',
      header: t('nodes.ipTab.colFamily'),
      className: 'w-[92px]',
      renderCell: (c) => <span className="type-mono-sm text-fg uppercase">{c.family}</span>,
    },
    {
      key: 'endpoint',
      header: t('nodes.ipTab.colEndpoint'),
      className: 'w-[248px] xl:w-[296px]',
      renderCell: (c) => {
        const endpoint = formatHostPort(c.ip, c.port);
        return (
          <span
            translate="no"
            title={endpoint || undefined}
            className="type-mono-sm block overflow-hidden break-words [overflow-wrap:anywhere] text-fg"
          >
            {endpoint || '—'}
          </span>
        );
      },
    },
    {
      key: 'status',
      header: t('nodes.ipTab.colResult'),
      className: 'w-[116px]',
      renderCell: (c) => (
        <StatusBadge
          variant={c.ok ? 'up' : 'failed'}
          label={c.ok ? t('nodes.health.up') : t('ip.checks.statusFailed')}
          size="sm"
        />
      ),
    },
    {
      key: 'rtt',
      header: t('nodes.ipTab.colRtt'),
      align: 'right',
      className: 'w-[80px] xl:w-[88px]',
      renderCell: (c) => (
        <span className="type-mono-sm whitespace-nowrap text-fg">
          {c.rtt_ms} {t('common.unitMs')}
        </span>
      ),
    },
    {
      key: 'detail',
      header: t('nodes.ipTab.colDetail'),
      renderCell: (c) => {
        const displayDetail =
          lang === 'ru' && c.detail
            ? c.detail.replace(/(\d+)\s*ms\b/g, `$1 ${t('common.unitMs')}`)
            : c.detail;
        return (
          <span className="type-meta block break-words [overflow-wrap:anywhere] text-fg-secondary">
            {displayDetail || '—'}
          </span>
        );
      },
    },
  ];

  return (
    <div className="flex flex-col gap-5">
      {/* 1. Host IP Auto-Detection, Drift Remediation & Health Checks */}
      <NodeIPStatusCard
        node={node}
        latestIpv4Check={state.latestIpv4Check}
        latestIpv6Check={state.latestIpv6Check}
        runCheckPending={state.runCheckMutation.isPending}
        applyDetectedPending={state.applyDetectedIpMutation.isPending}
        canSyncDnsAfterApply={state.canSyncDnsAfterApply}
        syncDnsReadyAfterApply={state.postApplyDnsReady}
        syncDnsDisabledReason={state.postApplyDnsDisabledReason}
        onRunCheck={() => state.runCheckMutation.mutate()}
        onEditIp={canMutate ? onEditNode : undefined}
        onApplyDetectedIp={
          canMutate ? (syncDnsAfter) => state.applyDetectedIpMutation.mutate(syncDnsAfter) : undefined
        }
        canMutate={canMutate}
      />

      {/* 2. DNS Provider binding & sync */}
      <NodeProvidersCard
        node={node}
        boundDnsProvider={dns_provider}
        editing={state.editingProviders}
        saving={state.saveBindingsMutation.isPending}
        allProviders={state.allProviders}
        descriptorByKind={state.descriptorByKind}
        dnsProviderId={state.dnsProviderId}
        dnsMeta={state.dnsMeta}
        selectedDnsProvider={state.selectedDnsProvider}
        selectedDnsDescriptor={state.selectedDnsDescriptor}
        dnsZones={state.dnsZones}
        onStartEdit={state.startEditingProviders}
        onCancelEdit={state.cancelEditingProviders}
        onSave={() => state.saveBindingsMutation.mutate()}
        onDnsProviderChange={state.setDnsProviderId}
        onDnsMetaChange={state.setDnsMeta}
        dnsSync={state.dnsSync}
        canMutate={canMutate}
      />

      {/* 3. Latest IP Health Checks */}
      <section
        aria-label={t('nodes.ipTab.latestChecksTitle')}
        data-testid="node-latest-ip-checks-card"
        className="waygate-card overflow-hidden rounded-lg border border-line-hairline bg-surface"
      >
        <div className="border-b border-line-divider px-5 py-3.5">
          <h3 className="type-heading text-fg">{t('nodes.ipTab.latestChecksTitle')}</h3>
        </div>
        <DataTable
          className="rounded-none border-0 shadow-none"
          tableLayout="fixed"
          tableClassName="min-w-[1008px]"
          variant="dense"
          loading={state.checksLoading}
          columns={checkColumns}
          rows={state.checks}
          getRowKey={(c) => c.id}
          labels={tableLabels}
          renderMobileCard={(c) => (
            <div className="flex flex-col gap-1.5">
              <div className="flex items-center justify-between gap-2">
                <span translate="no" className="type-mono-sm min-w-0 truncate text-fg">
                  {formatHostPort(c.ip, c.port) || '—'}
                </span>
                <StatusBadge
                  variant={c.ok ? 'up' : 'failed'}
                  label={c.ok ? t('nodes.health.up') : t('ip.checks.statusFailed')}
                  size="sm"
                  className="shrink-0"
                />
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2 text-[0.75rem] text-fg-secondary">
                <span className="type-mono-sm">
                  <span className="uppercase">{c.family}</span> · {formatUtcTimestamp(c.checked_at)}
                </span>
                <span className="type-mono-sm shrink-0 text-fg">
                  {c.rtt_ms} {t('common.unitMs')}
                </span>
              </div>
              {c.detail ? (
                <p className="type-meta break-words [overflow-wrap:anywhere] text-fg-secondary">
                  {lang === 'ru' ? c.detail.replace(/(\d+)\s*ms\b/g, `$1 ${t('common.unitMs')}`) : c.detail}
                </p>
              ) : null}
            </div>
          )}
          emptyState={<p className="type-body text-fg-muted">{t('nodes.ipTab.checksEmpty')}</p>}
        />
      </section>
    </div>
  );
}
