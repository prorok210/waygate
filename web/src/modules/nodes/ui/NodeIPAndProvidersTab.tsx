import type { IPCheckDTO, IPFamily, NodeDetailDTO } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  ConfirmDialog,
  DataTable,
  FormField,
  InlineAlertBanner,
  Probe,
  Refresh,
  Rollback,
  Select,
  StatusBadge,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { useNodeIPAndProviders } from '../hooks/useNodeIPAndProviders';
import { KeyValueMetaEditor } from './KeyValueMetaEditor';

export interface NodeIPAndProvidersTabProps {
  detail: NodeDetailDTO;
}

export function NodeIPAndProvidersTab({ detail }: NodeIPAndProvidersTabProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const { node, ip_provider, dns_provider, latest_ip_checks } = detail;
  const state = useNodeIPAndProviders(detail);

  const canRotateIp = Boolean(ip_provider?.capabilities.can_rotate_ip);
  const canRebootVm = Boolean(ip_provider?.capabilities.can_reboot_server);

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
      renderCell: (c) => <span className="type-mono-sm uppercase text-fg">{c.family}</span>,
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
      <div className="waygate-card flex flex-wrap items-center justify-between gap-4 rounded-lg border border-line-hairline bg-surface p-5">
        <div className="flex flex-col gap-1">
          <h3 className="type-heading text-fg">{t('nodes.ipTab.title')}</h3>
          <p className="type-meta text-fg-secondary">
            {ip_provider
              ? t('nodes.ipTab.boundIpProvider', { name: ip_provider.name, kind: ip_provider.kind })
              : t('nodes.ipTab.noIpProvider')}
            {dns_provider
              ? t('nodes.ipTab.boundDnsSuffix', { name: dns_provider.name, kind: dns_provider.kind })
              : ''}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="secondary"
            size="md"
            leftIcon={<Probe size={15} />}
            loading={state.runCheckMutation.isPending}
            onClick={() => state.runCheckMutation.mutate()}
          >
            {t('nodes.ipTab.runIpCheck')}
          </Button>
          <Button
            variant="secondary"
            size="md"
            leftIcon={<Rollback size={15} />}
            disabled={!canRotateIp}
            onClick={() => state.setRotateConfirmOpen(true)}
          >
            {t('nodes.ipTab.quickRotateIp')}
          </Button>
          <Button
            variant="danger-outline"
            size="md"
            leftIcon={<Refresh size={15} />}
            disabled={!canRebootVm}
            title={canRebootVm ? t('nodes.ipTab.rebootCapTooltip') : t('nodes.ipTab.rebootNoCapTooltip')}
            onClick={() => state.setRebootConfirmOpen(true)}
          >
            {t('nodes.ipTab.rebootVm')}
          </Button>
        </div>
      </div>

      <DataTable
        title={t('nodes.ipTab.latestChecksTitle')}
        variant="dense"
        columns={checkColumns}
        rows={latest_ip_checks}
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
          <KeyValueMetaEditor
            idPrefix="node-ip-meta"
            label={t('nodes.addDrawer.ipProviderMeta')}
            entries={state.ipMeta}
            onChange={state.setIpMeta}
          />
          <KeyValueMetaEditor
            idPrefix="node-dns-meta"
            label={t('nodes.addDrawer.dnsProviderMeta')}
            entries={state.dnsMeta}
            onChange={state.setDnsMeta}
          />
        </div>
      </form>

      <ConfirmDialog
        open={state.rotateConfirmOpen}
        onOpenChange={state.setRotateConfirmOpen}
        variant="destructive"
        title={t('nodes.ipTab.rotateDialogTitle', { name: node.name })}
        description={t('nodes.ipTab.rotateDialogDescription')}
        confirmLabel={t('nodes.ipTab.rotateConfirm')}
        loading={state.rotateIpMutation.isPending}
        onConfirm={() => state.rotateIpMutation.mutate(state.rotateFamily)}
      >
        <FormField id="quick-rotate-family" label={t('nodes.ipTab.ipFamilyLabel')}>
          <Select
            id="quick-rotate-family"
            value={state.rotateFamily}
            onChange={(e) => state.setRotateFamily(e.target.value as IPFamily)}
          >
            <option value="ipv4">IPv4</option>
            <option value="ipv6">IPv6</option>
          </Select>
        </FormField>
      </ConfirmDialog>

      <ConfirmDialog
        open={state.rebootConfirmOpen}
        onOpenChange={state.setRebootConfirmOpen}
        variant="destructive"
        title={t('nodes.dialogs.rebootTitle', { name: node.name })}
        description={t('nodes.ipTab.rebootDialogDescription')}
        confirmLabel={t('nodes.rebootVm')}
        loading={state.rebootMutation.isPending}
        onConfirm={() => state.rebootMutation.mutate()}
      />
    </div>
  );
}
