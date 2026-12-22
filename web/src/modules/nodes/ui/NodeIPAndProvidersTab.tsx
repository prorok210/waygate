import { useState } from 'react';
import type { IPCheckDTO, NodeDetailDTO } from '@/api/types';
import { formatHostPort, formatUtcTimestamp } from '@/common/format';
import { DataTable, StatusBadge, Tabs } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { ChangeNodeIPDrawer, RotationStepper } from '@/modules/ip';
import { nodesApi } from '../api/nodes.queries';
import { useNodeIPAndProviders } from '../hooks/useNodeIPAndProviders';
import { NodeIPRotationsSection } from './NodeIPRotationsSection';
import { NodeIPStatusCard } from './NodeIPStatusCard';
import { NodeProvidersCard } from './NodeProvidersCard';

type IPHistoryTab = 'checks' | 'rotations';

export interface NodeIPAndProvidersTabProps {
  detail: NodeDetailDTO;
  initialRotationId?: number;
  initialChangeIpOpen?: boolean;
  onClearChangeIpAction?: () => void;
}

export function NodeIPAndProvidersTab({
  detail,
  initialRotationId,
  initialChangeIpOpen,
  onClearChangeIpAction,
}: NodeIPAndProvidersTabProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const { node, ip_provider, dns_provider } = detail;
  const state = useNodeIPAndProviders(detail, {
    initialRotationId,
    initialChangeIpOpen,
    onClearChangeIpAction,
  });

  const [selectedHistoryTab, setSelectedHistoryTab] = useState<IPHistoryTab | null>(
    initialRotationId !== undefined ? 'rotations' : null,
  );
  const activeHistoryTab: IPHistoryTab =
    selectedHistoryTab ?? (state.activeRotation || state.rotations.length > 0 ? 'rotations' : 'checks');

  const checkColumns: DataTableColumn<IPCheckDTO>[] = [
    {
      key: 'checked_at',
      header: t('nodes.ipTab.colCheckedAt'),
      className: 'w-[200px] xl:w-[216px]',
      renderCell: (c) => (
        <span className="type-mono-sm whitespace-nowrap text-fg-secondary">
          {formatUtcTimestamp(c.checked_at)}
        </span>
      ),
    },
    {
      key: 'family',
      header: t('nodes.ipTab.colFamily'),
      className: 'w-[96px] xl:w-[104px]',
      renderCell: (c) => <span className="type-mono-sm text-fg uppercase">{c.family}</span>,
    },
    {
      key: 'endpoint',
      header: t('nodes.ipTab.colEndpoint'),
      className: 'w-[172px] xl:w-[216px]',
      renderCell: (c) => (
        <span translate="no" className="type-mono-sm block break-words [overflow-wrap:anywhere] text-fg">
          {formatHostPort(c.ip, c.port) || '—'}
        </span>
      ),
    },
    {
      key: 'status',
      header: t('nodes.ipTab.colResult'),
      className: 'w-[112px] xl:w-[120px]',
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
      className: 'w-[76px] xl:w-[84px]',
      renderCell: (c) => <span className="type-mono-sm whitespace-nowrap text-fg">{c.rtt_ms} ms</span>,
    },
    {
      key: 'detail',
      header: t('nodes.ipTab.colDetail'),
      renderCell: (c) => (
        <span className="type-meta block break-words [overflow-wrap:anywhere] text-fg-secondary">
          {c.detail || '—'}
        </span>
      ),
    },
  ];

  return (
    <div className="flex flex-col gap-5">
      {/* 1. Unified Providers card (with live Cloud VM strip & 1-to-1 AddNodeProvidersSection edit mode) */}
      <NodeProvidersCard
        node={node}
        boundIpProvider={ip_provider}
        boundDnsProvider={dns_provider}
        cloudInfo={state.cloudInfo}
        editing={state.editingProviders}
        saving={state.saveBindingsMutation.isPending}
        allProviders={state.allProviders}
        descriptorByKind={state.descriptorByKind}
        ipProviderId={state.ipProviderId}
        dnsProviderId={state.dnsProviderId}
        ipMeta={state.ipMeta}
        dnsMeta={state.dnsMeta}
        selectedIpProvider={state.selectedIpProvider}
        selectedDnsProvider={state.selectedDnsProvider}
        selectedIpDescriptor={state.selectedIpDescriptor}
        selectedDnsDescriptor={state.selectedDnsDescriptor}
        serverDiscovery={state.serverDiscovery}
        dnsZones={state.dnsZones}
        onStartEdit={state.startEditingProviders}
        onCancelEdit={state.cancelEditingProviders}
        onSave={() => state.saveBindingsMutation.mutate()}
        onIpProviderChange={state.setIpProviderId}
        onDnsProviderChange={state.setDnsProviderId}
        onIpMetaChange={state.setIpMeta}
        onDnsMetaChange={state.setDnsMeta}
        dnsSync={state.dnsSync}
      />

      {/* 2. Unified IP Health, Active Rotation, & History card */}
      <div className="waygate-card min-h-[340px] overflow-hidden rounded-lg border border-line-hairline bg-surface">
        <NodeIPStatusCard
          embedded
          node={node}
          ipProvider={ip_provider}
          dnsProvider={dns_provider}
          latestIpv4Check={state.latestIpv4Check}
          latestIpv6Check={state.latestIpv6Check}
          activeRotation={state.activeRotation}
          runCheckPending={state.runCheckMutation.isPending}
          onRunCheck={() => state.runCheckMutation.mutate()}
          onOpenChangeIp={() => state.handleChangeIpOpenChange(true)}
        />

        {state.activeRotation ? (
          <div className="border-t border-line-divider p-5">
            <RotationStepper
              key={state.activeRotation.id}
              rotation={state.activeRotation}
              showNodeLink={false}
              onMutated={state.handleIPStateMutated}
            />
          </div>
        ) : null}

        <div className="border-t border-line-divider px-5">
          <Tabs<IPHistoryTab>
            variant="underline"
            aria-label={t('nodes.ipTab.historyTabsAria')}
            value={activeHistoryTab}
            onValueChange={setSelectedHistoryTab}
            items={[
              { value: 'checks', label: t('nodes.ipTab.historyTabChecks') },
              {
                value: 'rotations',
                label:
                  state.rotations.length > 0
                    ? t('nodes.ipTab.historyTabRotationsWithCount', { count: state.rotations.length })
                    : t('nodes.ipTab.historyTabRotations'),
              },
            ]}
          />
        </div>

        <div className="min-h-[120px]">
          {activeHistoryTab === 'checks' ? (
            <section aria-label={t('nodes.ipTab.latestChecksTitle')}>
              <DataTable
                className="rounded-none border-0 shadow-none"
                tableLayout="fixed"
                tableClassName="min-w-[880px]"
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
                      <span className="type-mono-sm shrink-0 text-fg">{c.rtt_ms} ms</span>
                    </div>
                    {c.detail ? (
                      <p className="type-meta break-words [overflow-wrap:anywhere] text-fg-secondary">
                        {c.detail}
                      </p>
                    ) : null}
                  </div>
                )}
                emptyState={<p className="type-body text-fg-muted">{t('nodes.ipTab.checksEmpty')}</p>}
              />
            </section>
          ) : (
            <NodeIPRotationsSection
              embedded
              rotations={state.rotations}
              activeRotation={state.activeRotation}
              selectedHistoryRotation={state.selectedHistoryRotation}
              onSelectRotation={state.setUserSelectedRotationId}
              onMutated={state.handleIPStateMutated}
            />
          )}
        </div>
      </div>

      <ChangeNodeIPDrawer
        open={state.changeIpOpen}
        onOpenChange={state.handleChangeIpOpenChange}
        node={node}
        ipProvider={ip_provider}
        dnsProvider={dns_provider}
        dnsProviders={state.capableDnsProviders}
        onQuickRotate={(family) => nodesApi.rotateIp(node.id, { family })}
        onPlanned={state.handlePlanned}
        onQuickRotated={state.handleQuickRotated}
      />
    </div>
  );
}
