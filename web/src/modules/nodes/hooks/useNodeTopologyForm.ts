import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { NodeDTO, PatchNodeRequest } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesApi, nodesKeys } from '../api/nodes.queries';
import { isReverseTunnelNode, validateAgentAddr, validateSafeName } from '../model/nodeValidation';

export function useNodeTopologyForm(node: NodeDTO) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const isReverse = isReverseTunnelNode(node);

  const [name, setName] = useState(node.name);
  const [hostLabelBase, setHostLabelBase] = useState(node.host_label_base);
  const [enabled, setEnabled] = useState(node.enabled);
  const [agentAddr, setAgentAddr] = useState(node.agent_addr);
  const [wgIp, setWgIp] = useState(node.wg_ip);
  const [publicIpv4, setPublicIpv4] = useState(node.public_ipv4);
  const [publicIpv6, setPublicIpv6] = useState(node.public_ipv6);
  const [publishIpv6, setPublishIpv6] = useState(node.publish_ipv6);
  const [publicDomain, setPublicDomain] = useState(node.public_domain);
  const [formError, setFormError] = useState<string | null>(null);

  const patchMutation = useMutation({
    mutationFn: () => {
      const trimmedAgentAddr = agentAddr.trim();
      const patch: PatchNodeRequest = {
        name: name.trim(),
        host_label_base: hostLabelBase.trim(),
        enabled,
        ...(isReverse && trimmedAgentAddr === '' ? {} : { agent_addr: trimmedAgentAddr }),
        wg_ip: wgIp.trim(),
        public_ipv4: publicIpv4.trim(),
        public_ipv6: publicIpv6.trim(),
        publish_ipv6: publishIpv6,
        public_domain: publicDomain.trim(),
      };
      return nodesApi.patch(node.id, patch);
    },
    onSuccess: (updated) => {
      setFormError(null);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      toast({ severity: 'success', title: t('nodes.chainsTab.settingsSaved', { name: updated.name }) });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setFormError(`${err.code} (${err.status}): ${err.error}`);
      } else {
        setFormError(err instanceof Error ? err.message : 'Failed to update node.');
      }
    },
  });

  const handleSave = () => {
    const vName = validateSafeName(name);
    const vAgent = isReverse && agentAddr.trim() === '' ? null : validateAgentAddr(agentAddr);
    const firstError = vName || vAgent;
    if (firstError) {
      setFormError(firstError);
      return;
    }
    setFormError(null);
    patchMutation.mutate();
  };

  return {
    fields: {
      name,
      setName: (val: string) => {
        setFormError(null);
        setName(val);
      },
      hostLabelBase,
      setHostLabelBase,
      enabled,
      setEnabled,
      agentAddr,
      setAgentAddr: (val: string) => {
        setFormError(null);
        setAgentAddr(val);
      },
      wgIp,
      setWgIp,
      publicIpv4,
      setPublicIpv4,
      publicIpv6,
      setPublicIpv6,
      publishIpv6,
      setPublishIpv6,
      publicDomain,
      setPublicDomain,
    },
    errors: {
      formError,
    },
    isSaving: patchMutation.isPending,
    handleSave,
  };
}
