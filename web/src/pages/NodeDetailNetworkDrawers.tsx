import type { Schemas } from '@/api/types';
import { NodeTlsCertsDrawer } from '@/modules/node-config';
import {
  NodeDnsProviderDrawer,
  NodeDnsSyncDialog,
  NodeIpChecksDrawer,
  type useNodeIPAndProviders,
} from '@/modules/nodes';

export interface NodeDetailNetworkDrawersProps {
  detail: Schemas['NodeDetailDTO'];
  net: ReturnType<typeof useNodeIPAndProviders>;
  checksDrawerOpen: boolean;
  onChecksDrawerOpenChange: (open: boolean) => void;
  dnsDrawerOpen: boolean;
  onDnsDrawerOpenChange: (open: boolean) => void;
  tlsCertsDrawerOpen: boolean;
  onTlsCertsDrawerOpenChange: (open: boolean) => void;
  canMutate: boolean;
}

export function NodeDetailNetworkDrawers({
  detail,
  net,
  checksDrawerOpen,
  onChecksDrawerOpenChange,
  dnsDrawerOpen,
  onDnsDrawerOpenChange,
  tlsCertsDrawerOpen,
  onTlsCertsDrawerOpenChange,
  canMutate,
}: NodeDetailNetworkDrawersProps) {
  const { node, dns_provider } = detail;

  return (
    <>
      <NodeIpChecksDrawer
        open={checksDrawerOpen}
        onOpenChange={onChecksDrawerOpenChange}
        node={node}
        checks={net.checks}
        checksLoading={net.checksLoading}
        latestIpv4Check={net.latestIpv4Check}
        latestIpv6Check={net.latestIpv6Check}
        runCheckPending={net.runCheckMutation.isPending}
        applyDetectedPending={net.applyDetectedIpMutation.isPending}
        canSyncDnsAfterApply={net.canSyncDnsAfterApply}
        syncDnsReadyAfterApply={net.postApplyDnsReady}
        syncDnsDisabledReason={net.postApplyDnsDisabledReason}
        onRunCheck={() => net.runCheckMutation.mutate()}
        onApplyDetectedIp={
          canMutate ? (syncDnsAfter) => net.applyDetectedIpMutation.mutate(syncDnsAfter) : undefined
        }
        canMutate={canMutate}
      />

      <NodeDnsProviderDrawer
        open={dnsDrawerOpen}
        onOpenChange={onDnsDrawerOpenChange}
        node={node}
        boundDnsProvider={dns_provider}
        editing={net.editingProviders}
        saving={net.saveBindingsMutation.isPending}
        allProviders={net.allProviders}
        descriptorByKind={net.descriptorByKind}
        dnsProviderId={net.dnsProviderId}
        dnsMeta={net.dnsMeta}
        selectedDnsProvider={net.selectedDnsProvider}
        selectedDnsDescriptor={net.selectedDnsDescriptor}
        dnsZones={net.dnsZones}
        onStartEdit={net.startEditingProviders}
        onCancelEdit={net.cancelEditingProviders}
        onSave={() => net.saveBindingsMutation.mutate()}
        onDnsProviderChange={net.setDnsProviderId}
        onDnsMetaChange={net.setDnsMeta}
        dnsSync={net.dnsSync}
        canMutate={canMutate}
      />

      {dns_provider && dns_provider.capabilities.can_manage_dns ? (
        <NodeDnsSyncDialog
          open={net.dnsSync.dialogOpen}
          onOpenChange={net.dnsSync.onDialogOpenChange}
          providerName={dns_provider.name}
          providerKind={dns_provider.kind}
          preview={net.dnsSync.preview}
          loading={net.dnsSync.isPending}
          onConfirm={net.dnsSync.onConfirmSync}
        />
      ) : null}

      <NodeTlsCertsDrawer
        open={tlsCertsDrawerOpen}
        onOpenChange={onTlsCertsDrawerOpenChange}
        node={node}
        canMutate={canMutate}
      />
    </>
  );
}
