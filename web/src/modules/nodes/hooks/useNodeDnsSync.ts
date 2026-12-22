import { useMemo, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesApi, nodesKeys } from '../api/nodes.queries';
import {
  formatDnsSyncErrorMessage,
  formatDnsSyncSuccessDescription,
  resolveDnsSyncPreviewForForm,
} from './dnsSyncMessages';

export function useNodeDnsSync(params: {
  node: Schemas['NodeDTO'];
  editingProviders: boolean;
  canManageDns: boolean;
  dnsMeta: Record<string, string>;
}) {
  const { node, editingProviders, canManageDns, dnsMeta } = params;
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [syncDnsOnSave, setSyncDnsOnSave] = useState(false);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [lastResult, setLastResult] = useState<Schemas['NodeDNSSyncResponse'] | null>(null);
  const [lastError, setLastError] = useState<string | null>(null);

  const syncDnsPreview = useMemo(
    () =>
      resolveDnsSyncPreviewForForm({
        canManageDns,
        publicDomain: node.public_domain,
        publicIpv4: node.public_ipv4,
        publicIpv6: node.public_ipv6,
        publishIpv6: node.publish_ipv6,
        dnsMeta: editingProviders ? dnsMeta : node.dns_provider_meta,
        t,
      }),
    [
      canManageDns,
      dnsMeta,
      editingProviders,
      node.dns_provider_meta,
      node.public_domain,
      node.public_ipv4,
      node.public_ipv6,
      node.publish_ipv6,
      t,
    ],
  );

  const syncDnsMutation = useMutation({
    mutationFn: () => nodesApi.syncDns(node.id),
    onSuccess: (res) => {
      setDialogOpen(false);
      setLastError(null);
      setLastResult(res);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
      toast({
        severity: 'success',
        title: t('nodes.dnsSync.toastSuccessTitle'),
        description: formatDnsSyncSuccessDescription(res, t),
      });
    },
    onError: (err) => {
      const description = formatDnsSyncErrorMessage(err, t);
      setDialogOpen(false);
      setLastResult(null);
      setLastError(description);
      toast({
        severity: 'error',
        title: t('nodes.dnsSync.toastFailedTitle'),
        description,
      });
    },
  });

  return {
    syncDnsPreview,
    syncDnsOnSave,
    setSyncDnsOnSave,
    syncDnsMutation,
    setLastResult,
    setLastError,
    state: {
      preview: syncDnsPreview.preview,
      disabledReason: syncDnsPreview.disabledReason,
      dialogOpen,
      isPending: syncDnsMutation.isPending,
      lastResult,
      lastError,
      syncOnSave: syncDnsOnSave,
      onSyncOnSaveChange: setSyncDnsOnSave,
      onOpenDialog: () => setDialogOpen(true),
      onDialogOpenChange: setDialogOpen,
      onConfirmSync: () => syncDnsMutation.mutate(),
      onDismissResult: () => {
        setLastResult(null);
        setLastError(null);
      },
    },
  };
}
