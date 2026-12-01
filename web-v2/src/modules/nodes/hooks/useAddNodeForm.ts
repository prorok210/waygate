import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type {
  ClientTransport,
  CreateNodeRequest,
  NodeDTO,
  ProviderDTO,
  RealityMode,
  TransitTransport,
} from '@/api/types';
import { parseStrictPort } from '@/common/parsePort';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { providersQueries } from '@/modules/providers';
import { nodesApi, nodesKeys, nodesQueries } from '../api/nodes.queries';
import {
  validateAgentAddr,
  validateProviderMetaEntry,
  validateSafeName,
  validateShortId,
} from '../model/nodeValidation';

export const EXTENDED_CLIENT_TRANSPORTS: ReadonlyArray<{ value: ClientTransport; label: string }> = [
  { value: 'xhttp', label: 'xhttp (Native Create)' },
  { value: 'vision', label: 'vision (Native Create)' },
  { value: 'ws', label: 'ws (Extended via Core Config)' },
  { value: 'grpc', label: 'grpc (Extended via Core Config)' },
  { value: 'httpupgrade', label: 'httpupgrade (Extended via Core Config)' },
];

export function isExtendedClientTransport(transport: ClientTransport): boolean {
  return transport === 'ws' || transport === 'grpc' || transport === 'httpupgrade';
}

export interface UseAddNodeFormOptions {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated?: (node: NodeDTO) => void;
}

export function useAddNodeForm({ open, onOpenChange, onCreated }: UseAddNodeFormOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [name, setName] = useState('');
  const [hostLabelBase, setHostLabelBase] = useState('');
  const [coreType, setCoreType] = useState<'xray' | 'haproxy'>('xray');
  const [agentAddr, setAgentAddr] = useState('');
  const [wgIp, setWgIp] = useState('');
  const [publicIpv4, setPublicIpv4] = useState('');
  const [publicIpv6, setPublicIpv6] = useState('');
  const [publishIpv6, setPublishIpv6] = useState(false);
  const [publicDomain, setPublicDomain] = useState('');
  const [directPort, setDirectPort] = useState('8443');
  const [transitPort, setTransitPort] = useState('8444');
  const [coverTlsPort, setCoverTlsPort] = useState('9443');
  const [behindSniMux, setBehindSniMux] = useState(false);
  const [enabled, setEnabled] = useState(true);

  const [clientTransport, setClientTransport] = useState<ClientTransport>('xhttp');
  const [transitTransport, setTransitTransport] = useState<TransitTransport>('xhttp');
  const [realityMode, setRealityMode] = useState<RealityMode>('self_steal');
  const [realityDest, setRealityDest] = useState('');
  const [realitySni, setRealitySni] = useState('');
  const [realityPrivateKey, setRealityPrivateKey] = useState('');
  const [realityPublicKey, setRealityPublicKey] = useState('');
  const [realityShortId, setRealityShortId] = useState('');

  const [ipProviderId, setIpProviderId] = useState('');
  const [dnsProviderId, setDnsProviderId] = useState('');
  const [ipProviderMeta, setIpProviderMeta] = useState<Record<string, string>>({});
  const [dnsProviderMeta, setDnsProviderMeta] = useState<Record<string, string>>({});

  const [submitError, setSubmitError] = useState<string | null>(null);
  const [submittedOnce, setSubmittedOnce] = useState(false);

  const coresQuery = useQuery({ ...nodesQueries.cores(), enabled: open });
  const providersQuery = useQuery({ ...providersQueries.list(), enabled: open });

  const vmProviders = useMemo<ProviderDTO[]>(
    () => (providersQuery.data?.items ?? []).filter((p) => p.category === 'vm'),
    [providersQuery.data],
  );
  const dnsProviders = useMemo<ProviderDTO[]>(
    () => (providersQuery.data?.items ?? []).filter((p) => p.category === 'dns'),
    [providersQuery.data],
  );

  const keygenMutation = useMutation({
    mutationFn: () => nodesApi.realityKeygen(),
    onSuccess: (pair) => {
      setRealityPrivateKey(pair.private_key);
      setRealityPublicKey(pair.public_key);
      if (pair.short_id) {
        setRealityShortId(pair.short_id);
      }
      toast({
        severity: 'success',
        title: t('nodes.toasts.keygenTitle'),
        description: t('nodes.toasts.keygenDescription'),
      });
    },
    onError: (err) => {
      setSubmitError(err instanceof Error ? err.message : t('cores.xrayForm.keygenError'));
    },
  });

  const resetForm = () => {
    setName('');
    setHostLabelBase('');
    setCoreType('xray');
    setAgentAddr('');
    setWgIp('');
    setPublicIpv4('');
    setPublicIpv6('');
    setPublishIpv6(false);
    setPublicDomain('');
    setDirectPort('8443');
    setTransitPort('8444');
    setCoverTlsPort('9443');
    setBehindSniMux(false);
    setEnabled(true);
    setClientTransport('xhttp');
    setTransitTransport('xhttp');
    setRealityMode('self_steal');
    setRealityDest('');
    setRealitySni('');
    setRealityPrivateKey('');
    setRealityPublicKey('');
    setRealityShortId('');
    setIpProviderId('');
    setDnsProviderId('');
    setIpProviderMeta({});
    setDnsProviderMeta({});
    setSubmitError(null);
    setSubmittedOnce(false);
  };

  const nameError = submittedOnce || name ? validateSafeName(name) : null;
  const agentAddrError = submittedOnce || agentAddr ? validateAgentAddr(agentAddr) : null;
  const shortIdError = submittedOnce || realityShortId ? validateShortId(realityShortId) : null;
  const directPortCheck = parseStrictPort(directPort, { label: 'Direct Port', allowZero: false });
  const transitPortCheck = parseStrictPort(transitPort, { label: 'Transit Port', allowZero: false });
  const coverTlsPortCheck = parseStrictPort(coverTlsPort, { label: 'Cover TLS Port', allowZero: false });
  const directPortError = submittedOnce || directPort !== '8443' ? directPortCheck.error : null;
  const transitPortError = submittedOnce || transitPort !== '8444' ? transitPortCheck.error : null;
  const coverTlsPortError = submittedOnce || coverTlsPort !== '9443' ? coverTlsPortCheck.error : null;
  const realityDestError =
    submittedOnce && coreType === 'xray' && realityMode === 'external' && !realityDest.trim()
      ? t('nodes.addDrawer.externalDestRequired')
      : null;

  const metaError = useMemo(() => {
    for (const [k, v] of Object.entries(ipProviderMeta)) {
      const err = validateProviderMetaEntry(k, v);
      if (err) return err;
    }
    for (const [k, v] of Object.entries(dnsProviderMeta)) {
      const err = validateProviderMetaEntry(k, v);
      if (err) return err;
    }
    return null;
  }, [ipProviderMeta, dnsProviderMeta]);

  const isDirty = Boolean(
    name ||
    agentAddr ||
    wgIp ||
    publicIpv4 ||
    publicIpv6 ||
    publicDomain ||
    realityPrivateKey ||
    realityPublicKey ||
    realityShortId ||
    Object.keys(ipProviderMeta).length > 0 ||
    Object.keys(dnsProviderMeta).length > 0,
  );

  const createMutation = useMutation({
    mutationFn: async () => {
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

      const createTransport: ClientTransport =
        coreType === 'xray' && isExtendedClientTransport(clientTransport) ? 'xhttp' : clientTransport;

      const payload: CreateNodeRequest = {
        name: name.trim(),
        core_type: coreType,
        agent_addr: agentAddr.trim(),
        enabled,
        behind_sni_mux: behindSniMux,
        publish_ipv6: publishIpv6,
        direct_port: directPortCheck.value,
        transit_port: transitPortCheck.value,
        cover_tls_port: coverTlsPortCheck.value,
      };

      if (hostLabelBase.trim()) payload.host_label_base = hostLabelBase.trim();
      if (wgIp.trim()) payload.wg_ip = wgIp.trim();
      if (publicIpv4.trim()) payload.public_ipv4 = publicIpv4.trim();
      if (publicIpv6.trim()) payload.public_ipv6 = publicIpv6.trim();
      if (publicDomain.trim()) payload.public_domain = publicDomain.trim();

      if (coreType === 'xray') {
        payload.client_transport = createTransport;
        payload.transit_transport = transitTransport;
        payload.reality_mode = realityMode;
        if (realityMode === 'external' && realityDest.trim()) {
          payload.reality_dest = realityDest.trim();
        }
        if (realitySni.trim()) payload.reality_sni = realitySni.trim();
        if (realityPrivateKey.trim()) payload.reality_private_key = realityPrivateKey.trim();
        if (realityPublicKey.trim()) payload.reality_public_key = realityPublicKey.trim();
        if (realityShortId.trim()) payload.reality_short_id = realityShortId.trim();
      }

      if (/^\d+$/.test(ipProviderId.trim())) payload.ip_provider_id = Number(ipProviderId.trim());
      if (/^\d+$/.test(dnsProviderId.trim())) payload.dns_provider_id = Number(dnsProviderId.trim());
      if (Object.keys(ipProviderMeta).length > 0) payload.ip_provider_meta = ipProviderMeta;
      if (Object.keys(dnsProviderMeta).length > 0) payload.dns_provider_meta = dnsProviderMeta;

      const created = await nodesApi.create(payload);

      if (coreType === 'xray' && isExtendedClientTransport(clientTransport)) {
        try {
          const updated = await nodesApi.updateConfig(created.id, {
            core_type: 'xray',
            config_mode: 'managed',
            core_config: {
              ...(created.core_config ?? {}),
              client_transport: clientTransport,
            },
            apply: false,
          });
          return { node: updated.node, chainedWarning: null as string | null };
        } catch (err) {
          const msg = err instanceof Error ? err.message : 'Extended transport config update failed.';
          return { node: created, chainedWarning: msg };
        }
      }

      return { node: created, chainedWarning: null as string | null };
    },
    onSuccess: ({ node, chainedWarning }) => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      if (chainedWarning) {
        toast({
          severity: 'warning',
          title: t('nodes.toasts.createdWarningTitle', { name: node.name }),
          description: t('nodes.toasts.createdWarningDescription', {
            transport: clientTransport,
            error: chainedWarning,
          }),
        });
      } else {
        toast({
          severity: 'success',
          title: t('nodes.toasts.createdTitle', { name: node.name }),
          description: isExtendedClientTransport(clientTransport)
            ? t('nodes.toasts.createdExtendedDescription', { transport: clientTransport })
            : t('nodes.toasts.createdReadyDescription'),
        });
      }
      onCreated?.(node);
      resetForm();
      onOpenChange(false);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setSubmitError(`${err.code}: ${err.error}`);
      } else {
        setSubmitError(err instanceof Error ? err.message : 'Failed to create node.');
      }
    },
  });

  const handleSubmit = () => {
    setSubmittedOnce(true);
    setSubmitError(null);

    const vName = validateSafeName(name);
    const vAgent = validateAgentAddr(agentAddr);
    const vDirect = directPortCheck.error;
    const vTransit = transitPortCheck.error;
    const vCover = coverTlsPortCheck.error;
    const vShort = coreType === 'xray' ? validateShortId(realityShortId) : null;
    const vDest =
      coreType === 'xray' && realityMode === 'external' && !realityDest.trim()
        ? t('nodes.addDrawer.externalDestRequired')
        : null;

    if (vName || vAgent || vDirect || vTransit || vCover || vShort || vDest || metaError) {
      setSubmitError(vName || vAgent || vDirect || vTransit || vCover || vShort || vDest || metaError);
      return;
    }

    createMutation.mutate();
  };

  return {
    availableCores: coresQuery.data?.items ?? [],
    vmProviders,
    dnsProviders,
    fields: {
      name,
      setName,
      hostLabelBase,
      setHostLabelBase,
      coreType,
      setCoreType,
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
        setSubmitError(null);
        setDirectPort(val);
      },
      transitPort,
      setTransitPort: (val: string) => {
        setSubmitError(null);
        setTransitPort(val);
      },
      coverTlsPort,
      setCoverTlsPort: (val: string) => {
        setSubmitError(null);
        setCoverTlsPort(val);
      },
      behindSniMux,
      setBehindSniMux,
      enabled,
      setEnabled,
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
      realityPrivateKey,
      setRealityPrivateKey,
      realityPublicKey,
      setRealityPublicKey,
      realityShortId,
      setRealityShortId,
      ipProviderId,
      setIpProviderId,
      dnsProviderId,
      setDnsProviderId,
      ipProviderMeta,
      setIpProviderMeta,
      dnsProviderMeta,
      setDnsProviderMeta,
    },
    errors: {
      submitError,
      nameError,
      agentAddrError,
      shortIdError,
      directPortError,
      transitPortError,
      coverTlsPortError,
      realityDestError,
    },
    isDirty,
    isSubmitting: createMutation.isPending,
    isKeygenPending: keygenMutation.isPending,
    generateKeypair: () => keygenMutation.mutate(),
    resetForm,
    handleSubmit,
  };
}
