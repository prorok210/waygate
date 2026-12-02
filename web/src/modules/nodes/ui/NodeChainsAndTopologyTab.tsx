import { Link } from '@tanstack/react-router';
import type { ChainDTO, ClientTransport, NodeDTO, RealityMode, TransitTransport } from '@/api/types';
import {
  Button,
  DataTable,
  FormField,
  InlineAlertBanner,
  Key,
  SecretInput,
  Select,
  StatusBadge,
  TextInput,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { isExtendedTopologyTransport, useNodeTopologyForm } from '../hooks/useNodeTopologyForm';

export interface NodeChainsAndTopologyTabProps {
  node: NodeDTO;
  chains: ChainDTO[];
}

export function NodeChainsAndTopologyTab({ node, chains }: NodeChainsAndTopologyTabProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const form = useNodeTopologyForm(node);
  const { fields, errors, initialClientTransport } = form;
  const isExtended = isExtendedTopologyTransport(initialClientTransport);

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
        title={t('nodes.tabs.chainsWithCount', { count: chains.length })}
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
        className="waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-5"
        onSubmit={(e) => {
          e.preventDefault();
          form.handleSave();
        }}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="type-heading text-fg">{t('nodes.chainsTab.editTitle')}</h3>
            <p className="type-meta text-fg-secondary">{t('nodes.chainsTab.editSubtitle')}</p>
          </div>
          {node.core_type !== 'haproxy' ? (
            <Button
              variant="secondary"
              size="sm"
              leftIcon={<Key size={14} />}
              loading={form.isKeygenPending}
              onClick={form.generateKeypair}
            >
              {t('nodes.chainsTab.generateNewKeypair')}
            </Button>
          ) : null}
        </div>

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
          <FormField id="topo-label" label={t('nodes.addDrawer.hostLabelBase')}>
            <TextInput
              id="topo-label"
              value={fields.hostLabelBase}
              onChange={(e) => fields.setHostLabelBase(e.target.value)}
            />
          </FormField>
          <FormField id="topo-agent" label={t('nodes.addDrawer.agentAddr')} required>
            <TextInput
              id="topo-agent"
              monospace
              value={fields.agentAddr}
              onChange={(e) => fields.setAgentAddr(e.target.value)}
            />
          </FormField>
          <FormField id="topo-wg" label={t('nodes.addDrawer.wgIp')}>
            <TextInput
              id="topo-wg"
              monospace
              value={fields.wgIp}
              onChange={(e) => fields.setWgIp(e.target.value)}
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
          <FormField id="topo-domain" label={t('nodes.chainsTab.publicDomain')}>
            <TextInput
              id="topo-domain"
              monospace
              value={fields.publicDomain}
              onChange={(e) => fields.setPublicDomain(e.target.value)}
            />
          </FormField>
          <FormField
            id="topo-direct"
            label={t('nodes.addDrawer.directPort')}
            error={errors.directPortError ?? undefined}
          >
            <TextInput
              id="topo-direct"
              type="text"
              inputMode="numeric"
              monospace
              hasError={Boolean(errors.directPortError)}
              value={fields.directPort}
              onChange={(e) => fields.setDirectPort(e.target.value)}
            />
          </FormField>
          <FormField
            id="topo-transit"
            label={t('nodes.addDrawer.transitPort')}
            error={errors.transitPortError ?? undefined}
          >
            <TextInput
              id="topo-transit"
              type="text"
              inputMode="numeric"
              monospace
              hasError={Boolean(errors.transitPortError)}
              value={fields.transitPort}
              onChange={(e) => fields.setTransitPort(e.target.value)}
            />
          </FormField>
          <FormField
            id="topo-cover"
            label={t('nodes.addDrawer.coverTlsPort')}
            error={errors.coverTlsPortError ?? undefined}
          >
            <TextInput
              id="topo-cover"
              type="text"
              inputMode="numeric"
              monospace
              hasError={Boolean(errors.coverTlsPortError)}
              value={fields.coverTlsPort}
              onChange={(e) => fields.setCoverTlsPort(e.target.value)}
            />
          </FormField>
        </div>

        {node.core_type !== 'haproxy' ? (
          <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-4 md:grid-cols-3">
            <FormField
              id="topo-client-tr"
              label={
                isExtended
                  ? t('nodes.chainsTab.clientTransportPreserved')
                  : t('nodes.chainsTab.clientTransportLabel')
              }
              helperText={
                isExtended
                  ? t('nodes.chainsTab.clientTransportPreservedHelper', { transport: initialClientTransport })
                  : t('nodes.chainsTab.clientTransportHelper')
              }
            >
              <Select
                id="topo-client-tr"
                value={fields.clientTransport}
                onChange={(e) => fields.setClientTransport(e.target.value as ClientTransport)}
              >
                {isExtended ? (
                  <option value={initialClientTransport}>
                    {t('nodes.chainsTab.extendedPreservedOption', { transport: initialClientTransport })}
                  </option>
                ) : null}
                <option value="xhttp">xhttp</option>
                <option value="vision">vision</option>
              </Select>
            </FormField>
            <FormField id="topo-transit-tr" label={t('nodes.addDrawer.transitTransport')}>
              <Select
                id="topo-transit-tr"
                value={fields.transitTransport}
                onChange={(e) => fields.setTransitTransport(e.target.value as TransitTransport)}
              >
                <option value="xhttp">xhttp</option>
                <option value="vision">vision</option>
              </Select>
            </FormField>
            <FormField id="topo-reality-mode" label={t('nodes.addDrawer.realityMode')}>
              <Select
                id="topo-reality-mode"
                value={fields.realityMode}
                onChange={(e) => fields.setRealityMode(e.target.value as RealityMode)}
              >
                <option value="self_steal">self_steal</option>
                <option value="external">external</option>
              </Select>
            </FormField>
            {fields.realityMode === 'external' ? (
              <FormField id="topo-reality-dest" label={t('nodes.chainsTab.realityDest')}>
                <TextInput
                  id="topo-reality-dest"
                  monospace
                  value={fields.realityDest}
                  onChange={(e) => fields.setRealityDest(e.target.value)}
                />
              </FormField>
            ) : null}
            <FormField id="topo-reality-sni" label={t('nodes.addDrawer.realitySni')}>
              <TextInput
                id="topo-reality-sni"
                monospace
                value={fields.realitySni}
                onChange={(e) => fields.setRealitySni(e.target.value)}
              />
            </FormField>
            <FormField id="topo-reality-shortid" label={t('nodes.addDrawer.realityShortId')}>
              <TextInput
                id="topo-reality-shortid"
                monospace
                value={fields.realityShortId}
                onChange={(e) => fields.setRealityShortId(e.target.value)}
              />
            </FormField>
            <FormField id="topo-reality-pub" label={t('nodes.addDrawer.realityPublicKey')}>
              <TextInput
                id="topo-reality-pub"
                monospace
                value={fields.realityPublicKey}
                onChange={(e) => fields.setRealityPublicKey(e.target.value)}
              />
            </FormField>
            <FormField id="topo-reality-priv" label={t('nodes.chainsTab.realityPrivateKeyOptional')}>
              <SecretInput
                id="topo-reality-priv"
                placeholder={t('nodes.chainsTab.realityPrivateKeyPlaceholder')}
                value={fields.realityPrivateKey}
                onChange={(e) => fields.setRealityPrivateKey(e.target.value)}
              />
            </FormField>
          </div>
        ) : null}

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
                checked={fields.behindSniMux}
                onChange={(e) => fields.setBehindSniMux(e.target.checked)}
                className="size-4 accent-accent"
              />
              <span>{t('nodes.addDrawer.behindSniMux')}</span>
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
            {t('nodes.chainsTab.saveTopology')}
          </Button>
        </div>
      </form>
    </div>
  );
}
