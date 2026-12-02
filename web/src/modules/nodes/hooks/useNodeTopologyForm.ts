import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { ClientTransport, NodeDTO, PatchNodeRequest, RealityMode, TransitTransport } from '@/api/types';
import { parseStrictPort } from '@/common/parsePort';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesApi, nodesKeys } from '../api/nodes.queries';
import { validateAgentAddr, validateSafeName, validateShortId } from '../model/nodeValidation';

type ExtendedClientTransport = 'ws' | 'grpc' | 'httpupgrade';

export function isExtendedTopologyTransport(value: unknown): value is ExtendedClientTransport {
  return value === 'ws' || value === 'grpc' || value === 'httpupgrade';
}

function resolveInitialClientTransport(node: NodeDTO): ClientTransport {
  const coreCfgTransport =
    typeof node.core_config?.client_transport === 'string' ? node.core_config.client_transport : undefined;
  if (isExtendedTopologyTransport(coreCfgTransport)) {
    return coreCfgTransport;
  }
  if (isExtendedTopologyTransport(node.client_transport)) {
    return node.client_transport;
  }
  if (coreCfgTransport === 'vision' || node.client_transport === 'vision') {
    return 'vision';
  }
  return 'xhttp';
}

export function useNodeTopologyForm(node: NodeDTO) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [name, setName] = useState(node.name);
  const [hostLabelBase, setHostLabelBase] = useState(node.host_label_base);
  const [enabled, setEnabled] = useState(node.enabled);
  const [agentAddr, setAgentAddr] = useState(node.agent_addr);
  const [wgIp, setWgIp] = useState(node.wg_ip);
  const [publicIpv4, setPublicIpv4] = useState(node.public_ipv4);
  const [publicIpv6, setPublicIpv6] = useState(node.public_ipv6);
  const [publishIpv6, setPublishIpv6] = useState(node.publish_ipv6);
  const [publicDomain, setPublicDomain] = useState(node.public_domain);
  const [directPort, setDirectPort] = useState(String(node.direct_port));
  const [transitPort, setTransitPort] = useState(String(node.transit_port));
  const [coverTlsPort, setCoverTlsPort] = useState(String(node.cover_tls_port));
  const [behindSniMux, setBehindSniMux] = useState(node.behind_sni_mux);

  const initialClientTransport = resolveInitialClientTransport(node);
  const [clientTransport, setClientTransport] = useState<ClientTransport>(initialClientTransport);
  const [transitTransport, setTransitTransport] = useState<TransitTransport>(node.transit_transport);
  const [realityMode, setRealityMode] = useState<RealityMode>(node.reality_mode);
  const [realityDest, setRealityDest] = useState(node.reality_dest);
  const [realitySni, setRealitySni] = useState(node.reality_sni);
  const [realityShortId, setRealityShortId] = useState(node.reality_short_id);
  const [realityPublicKey, setRealityPublicKey] = useState(node.reality_public_key);
  const [realityPrivateKey, setRealityPrivateKey] = useState('');

  const [formError, setFormError] = useState<string | null>(null);
  const [submittedOnce, setSubmittedOnce] = useState(false);

  const directPortCheck = parseStrictPort(directPort, { label: 'Direct Port', allowZero: false });
  const transitPortCheck = parseStrictPort(transitPort, { label: 'Transit Port', allowZero: false });
  const coverTlsPortCheck = parseStrictPort(coverTlsPort, { label: 'Cover TLS Port', allowZero: false });

  const directPortError =
    submittedOnce || directPort !== String(node.direct_port) ? directPortCheck.error : null;
  const transitPortError =
    submittedOnce || transitPort !== String(node.transit_port) ? transitPortCheck.error : null;
  const coverTlsPortError =
    submittedOnce || coverTlsPort !== String(node.cover_tls_port) ? coverTlsPortCheck.error : null;

  const keygenMutation = useMutation({
    mutationFn: () => nodesApi.realityKeygen(),
    onSuccess: (pair) => {
      setRealityPrivateKey(pair.private_key);
      setRealityPublicKey(pair.public_key);
      if (pair.short_id) setRealityShortId(pair.short_id);
      toast({
        severity: 'info',
        title: t('nodes.chainsTab.keygenStagedTitle'),
        description: t('nodes.chainsTab.keygenStagedDescription'),
      });
    },
    onError: (err) => {
      setFormError(err instanceof Error ? err.message : 'Keygen failed.');
    },
  });

  const patchMutation = useMutation({
    mutationFn: () => {
      if (
        directPortCheck.value === null ||
        transitPortCheck.value === null ||
        coverTlsPortCheck.value === null
      ) {
        return Promise.reject(
          new Error(
            directPortCheck.error ??
              transitPortCheck.error ??
              coverTlsPortCheck.error ??
              'Invalid port number.',
          ),
        );
      }

      const patch: PatchNodeRequest = {
        name: name.trim(),
        host_label_base: hostLabelBase.trim(),
        enabled,
        agent_addr: agentAddr.trim(),
        wg_ip: wgIp.trim(),
        public_ipv4: publicIpv4.trim(),
        public_ipv6: publicIpv6.trim(),
        publish_ipv6: publishIpv6,
        public_domain: publicDomain.trim(),
        direct_port: directPortCheck.value,
        transit_port: transitPortCheck.value,
        cover_tls_port: coverTlsPortCheck.value,
        behind_sni_mux: behindSniMux,
      };
      if (node.core_type !== 'haproxy') {
        if (!isExtendedTopologyTransport(clientTransport) && clientTransport !== initialClientTransport) {
          patch.client_transport = clientTransport;
        }
        patch.transit_transport = transitTransport;
        patch.reality_mode = realityMode;
        patch.reality_dest = realityMode === 'external' ? realityDest.trim() : '';
        patch.reality_sni = realitySni.trim();
        patch.reality_short_id = realityShortId.trim();
        if (realityPublicKey.trim()) patch.reality_public_key = realityPublicKey.trim();
        if (realityPrivateKey.trim()) patch.reality_private_key = realityPrivateKey.trim();
      }
      return nodesApi.patch(node.id, patch);
    },
    onSuccess: (updated) => {
      setFormError(null);
      setRealityPrivateKey('');
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      toast({ severity: 'success', title: t('nodes.chainsTab.topologySaved', { name: updated.name }) });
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
    setSubmittedOnce(true);
    const vName = validateSafeName(name);
    const vAgent = validateAgentAddr(agentAddr);
    const vShort = node.core_type !== 'haproxy' ? validateShortId(realityShortId) : null;
    const vDirect = directPortCheck.error;
    const vTransit = transitPortCheck.error;
    const vCover = coverTlsPortCheck.error;
    const firstError = vName || vAgent || vDirect || vTransit || vCover || vShort;
    if (firstError) {
      setFormError(firstError);
      return;
    }
    setFormError(null);
    patchMutation.mutate();
  };

  return {
    initialClientTransport,
    fields: {
      name,
      setName,
      hostLabelBase,
      setHostLabelBase,
      enabled,
      setEnabled,
      agentAddr,
      setAgentAddr,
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
      directPort,
      setDirectPort: (val: string) => {
        setFormError(null);
        setDirectPort(val);
      },
      transitPort,
      setTransitPort: (val: string) => {
        setFormError(null);
        setTransitPort(val);
      },
      coverTlsPort,
      setCoverTlsPort: (val: string) => {
        setFormError(null);
        setCoverTlsPort(val);
      },
      behindSniMux,
      setBehindSniMux,
      clientTransport,
      setClientTransport,
      transitTransport,
      setTransitTransport,
      realityMode,
      setRealityMode,
      realityDest,
      setRealityDest,
      realitySni,
      setRealitySni,
      realityShortId,
      setRealityShortId,
      realityPublicKey,
      setRealityPublicKey,
      realityPrivateKey,
      setRealityPrivateKey,
    },
    errors: {
      formError,
      directPortError,
      transitPortError,
      coverTlsPortError,
    },
    isKeygenPending: keygenMutation.isPending,
    isSaving: patchMutation.isPending,
    generateKeypair: () => keygenMutation.mutate(),
    handleSave,
  };
}
