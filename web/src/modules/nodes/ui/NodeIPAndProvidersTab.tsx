import type { IPCheckDTO, NodeDetailDTO } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { Button, DataTable, FormField, InlineAlertBanner, Select, StatusBadge } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { ChangeNodeIPDrawer, RotationStepper } from '@/modules/ip';
import { nodesApi } from '../api/nodes.queries';
import { useNodeIPAndProviders } from '../hooks/useNodeIPAndProviders';
import { NodeCloudStatusCard } from './NodeCloudStatusCard';
import { NodeIPRotationsSection } from './NodeIPRotationsSection';
import { NodeIPStatusCard } from './NodeIPStatusCard';
import { ProviderMetaFieldsEditor } from './ProviderMetaFieldsEditor';
import { ProviderServerPicker } from './ProviderServerPicker';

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

  const checkColumns: DataTableColumn<IPCheckDTO>[] = [
    {
      key: 'checked_at',
      header: t('nodes.ipTab.colCheckedAt'),
      renderCell: (c) => (
        <span className="type-mono-sm text-fg-secondary">{formatUtcTimestamp(c.checked_at)}</span>
      ),
    },
    {
      key: 'family',
      header: t('nodes.ipTab.colFamily'),
      renderCell: (c) => <span className="type-mono-sm text-fg uppercase">{c.family}</span>,
    },
    {
      key: 'endpoint',
      header: t('nodes.ipTab.colEndpoint'),
      renderCell: (c) => (
        <span translate="no" className="type-mono-sm text-fg">
          {c.ip}:{c.port}
        </span>
      ),
    },
    {
      key: 'status',
      header: t('nodes.ipTab.colResult'),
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
      renderCell: (c) => <span className="type-mono-sm text-fg">{c.rtt_ms} ms</span>,
    },
    {
      key: 'detail',
      header: t('nodes.ipTab.colDetail'),
      renderCell: (c) => <span className="type-meta text-fg-secondary">{c.detail || '—'}</span>,
    },
  ];

  return (
    <div className="flex flex-col gap-5">
      <NodeIPStatusCard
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

      {state.cloudInfo.enabled ? (
        <NodeCloudStatusCard
          providerName={state.cloudInfo.providerName}
          serverId={state.cloudInfo.serverId}
          data={state.cloudInfo.data}
          loading={state.cloudInfo.isLoading}
          fetching={state.cloudInfo.isFetching}
          error={state.cloudInfo.error}
          syncingIp={state.cloudInfo.isSyncingIp}
          onRefresh={state.cloudInfo.refresh}
          onSyncIp={state.cloudInfo.syncIpFromProvider}
        />
      ) : null}

      {state.activeRotation ? (
        <RotationStepper
          key={state.activeRotation.id}
          rotation={state.activeRotation}
          showNodeLink={false}
          onMutated={state.handleIPStateMutated}
        />
      ) : null}

      <NodeIPRotationsSection
        rotations={state.rotations}
        activeRotation={state.activeRotation}
        selectedHistoryRotation={state.selectedHistoryRotation}
        onSelectRotation={state.setUserSelectedRotationId}
        onMutated={state.handleIPStateMutated}
      />

      <section aria-label={t('nodes.ipTab.latestChecksTitle')}>
        <DataTable
          title={t('nodes.ipTab.latestChecksTitle')}
          variant="dense"
          columns={checkColumns}
          rows={state.checks}
          getRowKey={(c) => c.id}
          labels={tableLabels}
          renderMobileCard={(c) => (
            <div className="flex flex-col gap-1.5">
              <div className="flex items-center justify-between gap-2">
                <span translate="no" className="type-mono-sm truncate text-fg">
                  {c.ip}:{c.port}
                </span>
                <StatusBadge
                  variant={c.ok ? 'up' : 'failed'}
                  label={c.ok ? t('nodes.health.up') : t('ip.checks.statusFailed')}
                  size="sm"
                />
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2 text-[0.75rem] text-fg-secondary">
                <span className="type-mono-sm">
                  <span className="uppercase">{c.family}</span> · {formatUtcTimestamp(c.checked_at)}
                </span>
                <span className="type-mono-sm text-fg">{c.rtt_ms} ms</span>
              </div>
              {c.detail ? <p className="type-meta text-fg-secondary">{c.detail}</p> : null}
            </div>
          )}
          emptyState={<p className="type-body text-fg-muted">{t('nodes.ipTab.checksEmpty')}</p>}
        />
      </section>

      <form
        className="waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-5"
        onSubmit={(e) => {
          e.preventDefault();
          state.saveBindingsMutation.mutate();
        }}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="type-heading text-fg">{t('nodes.ipTab.bindingsTitle')}</h3>
          <Button type="submit" variant="primary" size="md" loading={state.saveBindingsMutation.isPending}>
            {t('nodes.ipTab.saveBindings')}
          </Button>
        </div>

        {state.bindingError ? <InlineAlertBanner severity="error" message={state.bindingError} /> : null}

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <FormField id="node-ip-provider" label={t('nodes.addDrawer.vmIpProvider')}>
            <Select
              id="node-ip-provider"
              value={state.ipProviderId}
              onChange={(e) => state.setIpProviderId(e.target.value)}
            >
              <option value="">{t('nodes.ipTab.unboundNull')}</option>
              {state.vmProviders.map((p) => (
                <option key={p.id} value={String(p.id)}>
                  {p.name} ({p.kind})
                </option>
              ))}
            </Select>
          </FormField>

          <FormField id="node-dns-provider" label={t('nodes.addDrawer.dnsProvider')}>
            <Select
              id="node-dns-provider"
              value={state.dnsProviderId}
              onChange={(e) => state.setDnsProviderId(e.target.value)}
            >
              <option value="">{t('nodes.ipTab.unboundNull')}</option>
              {state.dnsProviders.map((p) => (
                <option key={p.id} value={String(p.id)}>
                  {p.name} ({p.kind})
                </option>
              ))}
            </Select>
          </FormField>
        </div>

        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {state.ipProviderId ? (
            <div className="flex flex-col gap-3">
              {state.serverDiscovery.supported ? (
                <ProviderServerPicker
                  idPrefix="node-ip-tab"
                  expanded={state.serverDiscovery.expanded}
                  servers={state.serverDiscovery.servers}
                  selectedServerId={state.ipMeta.server_id ?? ''}
                  nodePublicIpv4={node.public_ipv4}
                  nodePublicIpv6={node.public_ipv6}
                  loading={state.serverDiscovery.isLoading}
                  refreshing={state.serverDiscovery.isFetching}
                  error={state.serverDiscovery.error}
                  fillingIps={state.serverDiscovery.fillingIps}
                  onExpand={state.serverDiscovery.onExpand}
                  onRefresh={state.serverDiscovery.refresh}
                  onSelectServer={state.serverDiscovery.onSelectServer}
                  onFillNodeIps={state.serverDiscovery.onFillNodeIps}
                />
              ) : null}
              <ProviderMetaFieldsEditor
                key={`node-ip-${state.selectedIpProvider?.kind ?? detail.ip_provider?.kind ?? state.ipProviderId}`}
                idPrefix="node-ip-meta"
                label={t('nodes.addDrawer.ipProviderMeta')}
                provider={state.selectedIpProvider}
                descriptor={state.selectedIpDescriptor}
                entries={state.ipMeta}
                onChange={state.setIpMeta}
              />
            </div>
          ) : null}
          {state.dnsProviderId ? (
            <ProviderMetaFieldsEditor
              key={`node-dns-${state.selectedDnsProvider?.kind ?? detail.dns_provider?.kind ?? state.dnsProviderId}`}
              idPrefix="node-dns-meta"
              label={t('nodes.addDrawer.dnsProviderMeta')}
              provider={state.selectedDnsProvider}
              descriptor={state.selectedDnsDescriptor}
              entries={state.dnsMeta}
              onChange={state.setDnsMeta}
            />
          ) : null}
        </div>
      </form>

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
