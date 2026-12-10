import { Link } from '@tanstack/react-router';
import type { ChainDTO, NodeDTO } from '@/api/types';
import { Button, DataTable, FormField, InlineAlertBanner, StatusBadge, TextInput } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { useNodeTopologyForm } from '../hooks/useNodeTopologyForm';
import { isReverseTunnelNode } from '../model/nodeValidation';

export interface NodeChainsAndTopologyTabProps {
  node: NodeDTO;
  chains: ChainDTO[];
  onOpenCoreTab?: () => void;
}

export function NodeChainsAndTopologyTab({ node, chains, onOpenCoreTab }: NodeChainsAndTopologyTabProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const form = useNodeTopologyForm(node);
  const { fields, errors } = form;

  const chainColumns: DataTableColumn<ChainDTO>[] = [
    {
      key: 'name',
      header: t('nodes.chainsTab.colChain'),
      renderCell: (c) => (
        <Link
          to="/chains"
          search={{ chain: String(c.id) }}
          className="type-table text-accent-signal hover:underline"
        >
          {c.name}
        </Link>
      ),
    },
    {
      key: 'label',
      header: t('nodes.chainsTab.colLabel'),
      renderCell: (c) => <span className="type-table text-fg">{c.label || '—'}</span>,
    },
    {
      key: 'egress',
      header: t('nodes.chainsTab.colEgressMode'),
      renderCell: (c) => (
        <span translate="no" className="type-mono-sm text-fg-secondary">
          {c.egress_mode}
        </span>
      ),
    },
    {
      key: 'hops',
      header: t('nodes.chainsTab.colHops'),
      renderCell: (c) => <span className="type-mono-sm text-fg">{c.hops.length}</span>,
    },
    {
      key: 'status',
      header: t('nodes.chainsTab.colState'),
      renderCell: (c) => (
        <StatusBadge
          variant={c.enabled ? 'active' : 'disabled'}
          label={c.enabled ? t('common.active') : t('common.disabled')}
          size="sm"
        />
      ),
    },
  ];

  return (
    <div className="flex flex-col gap-5">
      <DataTable
        title={t('nodes.chainsTab.tableTitle', { count: chains.length })}
        variant="dense"
        columns={chainColumns}
        rows={chains}
        getRowKey={(c) => c.id}
        labels={tableLabels}
        renderMobileCard={(c) => (
          <div className="flex flex-col gap-1.5">
            <div className="flex items-center justify-between gap-2">
              <Link
                to="/chains"
                search={{ chain: String(c.id) }}
                className="type-table text-accent-signal hover:underline"
              >
                {c.name}
              </Link>
              <StatusBadge
                variant={c.enabled ? 'active' : 'disabled'}
                label={c.enabled ? t('common.active') : t('common.disabled')}
                size="sm"
              />
            </div>
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[0.75rem] text-fg-secondary">
              {c.label ? <span>{c.label}</span> : null}
              <span translate="no" className="type-mono-sm">
                {c.egress_mode}
              </span>
              <span className="type-mono-sm">
                {t('nodes.chainsTab.colHops')}: {c.hops.length}
              </span>
            </div>
          </div>
        )}
        emptyState={<p className="type-body text-fg-muted">{t('nodes.chainsTab.emptyChains')}</p>}
      />

      <form
        data-testid="node-host-network-settings"
        className="waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-5"
        onSubmit={(e) => {
          e.preventDefault();
          form.handleSave();
        }}
      >
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex flex-col gap-1">
            <h3 className="type-heading text-fg">{t('nodes.chainsTab.hostSettingsTitle')}</h3>
            <p className="type-meta text-fg-secondary">{t('nodes.chainsTab.hostSettingsSubtitle')}</p>
          </div>
          {onOpenCoreTab ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              data-testid="host-settings-open-core-btn"
              onClick={onOpenCoreTab}
            >
              {t('nodes.chainsTab.openCoreTab')}
            </Button>
          ) : null}
        </div>

        <p className="type-meta rounded-md border border-line-divider bg-input px-3 py-2 text-fg-secondary">
          {t('nodes.chainsTab.coreSettingsHint')}
        </p>

        {errors.formError ? <InlineAlertBanner severity="error" message={errors.formError} /> : null}

        <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
          <FormField id="topo-name" label={t('nodes.addDrawer.nodeName')} required>
            <TextInput
              id="topo-name"
              monospace
              value={fields.name}
              onChange={(e) => fields.setName(e.target.value)}
            />
          </FormField>
          <FormField
            id="topo-label"
            label={t('nodes.addDrawer.hostLabelBase')}
            helperText={t('nodes.addDrawer.hostLabelHelper')}
          >
            <TextInput
              id="topo-label"
              value={fields.hostLabelBase}
              onChange={(e) => fields.setHostLabelBase(e.target.value)}
            />
          </FormField>
          {isReverseTunnelNode(node) ? (
            <FormField id="topo-agent" label={t('nodes.tunnel.headerLabel')}>
              <TextInput
                id="topo-agent"
                monospace
                readOnly
                disabled
                value={node.agent_id || t('nodes.tunnel.modeReverse')}
              />
            </FormField>
          ) : (
            <FormField id="topo-agent" label={t('nodes.addDrawer.agentAddr')} required>
              <TextInput
                id="topo-agent"
                monospace
                value={fields.agentAddr}
                onChange={(e) => fields.setAgentAddr(e.target.value)}
              />
            </FormField>
          )}
          <FormField id="topo-domain" label={t('nodes.addDrawer.publicHostname')}>
            <TextInput
              id="topo-domain"
              monospace
              value={fields.publicDomain}
              onChange={(e) => fields.setPublicDomain(e.target.value)}
            />
          </FormField>
          <FormField id="topo-ipv4" label={t('nodes.addDrawer.publicIpv4')}>
            <TextInput
              id="topo-ipv4"
              monospace
              value={fields.publicIpv4}
              onChange={(e) => fields.setPublicIpv4(e.target.value)}
            />
          </FormField>
          <FormField id="topo-ipv6" label={t('nodes.addDrawer.publicIpv6')}>
            <TextInput
              id="topo-ipv6"
              monospace
              value={fields.publicIpv6}
              onChange={(e) => fields.setPublicIpv6(e.target.value)}
            />
          </FormField>
          <FormField
            id="topo-wg"
            label={t('nodes.addDrawer.wgIp')}
            helperText={t('nodes.addDrawer.wgIpHelper')}
          >
            <TextInput
              id="topo-wg"
              monospace
              value={fields.wgIp}
              onChange={(e) => fields.setWgIp(e.target.value)}
            />
          </FormField>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-4 border-t border-line-divider pt-4">
          <div className="flex flex-wrap gap-4">
            <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
              <input
                type="checkbox"
                checked={fields.enabled}
                onChange={(e) => fields.setEnabled(e.target.checked)}
                className="size-4 accent-accent"
              />
              <span>{t('nodes.chainsTab.nodeEnabled')}</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
              <input
                type="checkbox"
                checked={fields.publishIpv6}
                onChange={(e) => fields.setPublishIpv6(e.target.checked)}
                className="size-4 accent-accent"
              />
              <span>{t('nodes.addDrawer.publishIpv6')}</span>
            </label>
          </div>

          <Button type="submit" variant="primary" size="md" loading={form.isSaving}>
            {t('nodes.chainsTab.saveSettings')}
          </Button>
        </div>
      </form>
    </div>
  );
}
