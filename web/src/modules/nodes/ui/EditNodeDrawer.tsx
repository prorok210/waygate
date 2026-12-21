import type { NodeDTO } from '@/api/types';
import { Button, Drawer, FormField, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useNodeTopologyForm } from '../hooks/useNodeTopologyForm';
import { isReverseTunnelNode } from '../model/nodeValidation';
import { AddNodeProvidersSection } from './AddNodeProvidersSection';

export interface EditNodeDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  node: NodeDTO;
}

export function EditNodeDrawer({ open, onOpenChange, node }: EditNodeDrawerProps) {
  if (!open) return null;
  return (
    <EditNodeDrawerBody
      key={`${node.id}-${node.updated_at}`}
      open={open}
      onOpenChange={onOpenChange}
      node={node}
    />
  );
}

function EditNodeDrawerBody({ open, onOpenChange, node }: EditNodeDrawerProps) {
  const { t } = useI18n();
  const form = useNodeTopologyForm(node, {
    onSaved: () => onOpenChange(false),
  });
  const { fields, providers } = form;
  const isReverse = isReverseTunnelNode(node);

  return (
    <Drawer
      open={open}
      onOpenChange={onOpenChange}
      width={560}
      title={t('nodes.editDrawer.title', { name: node.name })}
      subtitle={t('nodes.chainsTab.hostSettingsSubtitle')}
      dirty={form.isDirty}
      dirtyMessage={t('nodes.editDrawer.dirtyConfirm')}
      keepEditingLabel={t('settings.dirtyTabDialog.cancelLabel')}
      discardLabel={t('settings.discardChanges')}
      closeLabel={t('common.dialog.closeAria')}
      footer={({ requestClose }) => (
        <div className="flex w-full items-center justify-end gap-2">
          <Button type="button" variant="ghost" onClick={requestClose}>
            {t('nodes.dialogs.cancel')}
          </Button>
          <Button
            type="submit"
            form="edit-node-form"
            variant="primary"
            loading={form.isSaving}
            data-testid="edit-node-save-btn"
          >
            {t('nodes.chainsTab.saveSettings')}
          </Button>
        </div>
      )}
    >
      <form
        id="edit-node-form"
        data-testid="node-host-network-settings"
        className="flex flex-col gap-5"
        onSubmit={(e) => {
          e.preventDefault();
          form.handleSave();
        }}
      >
        <div className="flex flex-col gap-3.5">
          <h3 className="type-heading text-fg">{t('nodes.addDrawer.sectionIdentity')}</h3>
          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
            <FormField id="edit-node-name" label={t('nodes.addDrawer.nodeName')} required>
              <TextInput
                id="edit-node-name"
                monospace
                value={fields.name}
                onChange={(e) => fields.setName(e.target.value)}
              />
            </FormField>
            <FormField id="edit-node-label" label={t('nodes.addDrawer.hostLabelBase')}>
              <TextInput
                id="edit-node-label"
                value={fields.hostLabelBase}
                onChange={(e) => fields.setHostLabelBase(e.target.value)}
              />
            </FormField>
          </div>

          <div className="flex items-center justify-between gap-3 rounded-md border border-line-hairline bg-input/60 px-3.5 py-2.5">
            <div className="flex flex-col gap-0.5">
              <span className="type-table text-fg">{t('nodes.chainsTab.nodeEnabled')}</span>
              <span className="type-meta text-fg-muted">{t('nodes.decommissionedHint')}</span>
            </div>
            <Switch
              id="edit-node-enabled"
              aria-label={t('nodes.chainsTab.nodeEnabled')}
              checked={fields.enabled}
              onCheckedChange={fields.setEnabled}
            />
          </div>
        </div>

        <div className="border-t border-line-divider pt-5">
          <AddNodeProvidersSection
            idPrefix="edit-node-providers"
            embedded
            showIpMatchActions
            showManualOverride
            disabled={form.isSaving}
            allProviders={providers.allProviders}
            descriptorByKind={providers.descriptorByKind}
            ipProviderId={fields.ipProviderId}
            dnsProviderId={fields.dnsProviderId}
            ipProviderMeta={fields.ipProviderMeta}
            dnsProviderMeta={fields.dnsProviderMeta}
            selectedIpProvider={providers.selectedIpProvider}
            selectedDnsProvider={providers.selectedDnsProvider}
            selectedIpDescriptor={providers.selectedIpDescriptor}
            selectedDnsDescriptor={providers.selectedDnsDescriptor}
            nodeNameHint={fields.name}
            nodePublicDomain={fields.publicDomain}
            nodePublicIpv4={fields.publicIpv4}
            nodePublicIpv6={fields.publicIpv6}
            serverDiscovery={providers.serverDiscovery}
            dnsZones={providers.dnsZones}
            onIpProviderChange={fields.setIpProviderId}
            onDnsProviderChange={fields.setDnsProviderId}
            onIpMetaChange={fields.setIpProviderMeta}
            onDnsMetaChange={fields.setDnsProviderMeta}
            syncDnsOnSave={providers.syncDnsOnSave}
            onSyncDnsOnSaveChange={providers.setSyncDnsOnSave}
            syncDnsDisabledReason={providers.syncDnsDisabledReason}
          />
        </div>

        <div className="flex flex-col gap-3.5 border-t border-line-divider pt-5">
          <h3 className="type-heading text-fg">{t('nodes.addDrawer.sectionNetwork')}</h3>

          {isReverse ? (
            <FormField id="edit-node-agent" label={t('nodes.tunnel.headerLabel')}>
              <TextInput
                id="edit-node-agent"
                monospace
                readOnly
                disabled
                value={node.agent_id || t('nodes.tunnel.modeReverse')}
              />
            </FormField>
          ) : (
            <FormField id="edit-node-agent" label={t('nodes.addDrawer.agentAddr')} required>
              <TextInput
                id="edit-node-agent"
                monospace
                value={fields.agentAddr}
                onChange={(e) => fields.setAgentAddr(e.target.value)}
              />
            </FormField>
          )}

          <FormField
            id="edit-node-domain"
            label={t('nodes.addDrawer.publicHostname')}
            helperText={
              providers.isDnsLockedByProvider ? t('nodes.addDrawer.publicHostnameSyncedHelper') : undefined
            }
          >
            <TextInput
              id="edit-node-domain"
              monospace
              disabled={form.isSaving || providers.isDnsLockedByProvider}
              placeholder={
                providers.isDnsLockedByProvider
                  ? t('nodes.addDrawer.publicHostnameManagedPlaceholder')
                  : undefined
              }
              value={fields.publicDomain}
              onChange={(e) => fields.setPublicDomain(e.target.value)}
            />
          </FormField>

          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
            <FormField
              id="edit-node-ipv4"
              label={t('nodes.addDrawer.publicIpv4')}
              helperText={
                providers.isIpLockedByProvider ? t('nodes.addDrawer.publicIpManagedHelper') : undefined
              }
            >
              <TextInput
                id="edit-node-ipv4"
                monospace
                disabled={form.isSaving || providers.isIpLockedByProvider}
                placeholder={
                  providers.isIpLockedByProvider
                    ? providers.hasSelectedVmServer
                      ? t('nodes.addDrawer.publicIpNotAssignedPlaceholder')
                      : t('nodes.addDrawer.publicIpManagedPlaceholder')
                    : undefined
                }
                value={fields.publicIpv4}
                onChange={(e) => fields.setPublicIpv4(e.target.value)}
              />
            </FormField>
            <FormField
              id="edit-node-ipv6"
              label={t('nodes.addDrawer.publicIpv6')}
              helperText={
                providers.isIpLockedByProvider ? t('nodes.addDrawer.publicIpManagedHelper') : undefined
              }
            >
              <TextInput
                id="edit-node-ipv6"
                monospace
                disabled={form.isSaving || providers.isIpLockedByProvider}
                placeholder={
                  providers.isIpLockedByProvider
                    ? providers.hasSelectedVmServer
                      ? t('nodes.addDrawer.publicIpNotAssignedPlaceholder')
                      : t('nodes.addDrawer.publicIpManagedPlaceholder')
                    : undefined
                }
                value={fields.publicIpv6}
                onChange={(e) => fields.setPublicIpv6(e.target.value)}
              />
            </FormField>
          </div>

          <div className="flex items-center justify-between gap-3 rounded-md border border-line-hairline bg-input/60 px-3.5 py-2.5">
            <span className="type-table text-fg">{t('nodes.addDrawer.publishIpv6')}</span>
            <Switch
              id="edit-node-publish-ipv6"
              aria-label={t('nodes.addDrawer.publishIpv6')}
              checked={fields.publishIpv6}
              onCheckedChange={fields.setPublishIpv6}
            />
          </div>

          <FormField
            id="edit-node-wg"
            label={t('nodes.addDrawer.wgIp')}
            helperText={t('nodes.addDrawer.wgIpHelper')}
          >
            <TextInput
              id="edit-node-wg"
              monospace
              value={fields.wgIp}
              onChange={(e) => fields.setWgIp(e.target.value)}
            />
          </FormField>
        </div>
      </form>
    </Drawer>
  );
}
