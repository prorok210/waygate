import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { nodesApi, providersApi, queryKeys } from '../../api/queries';
import type {
  ClientTransport,
  CreateNodeRequest,
  NodeDTO,
  ProviderDTO,
  RealityMode,
  TransitTransport,
} from '../../api/types';
import { CoreHaproxy, CoreXray, Key } from '../../components/icons';
import {
  Button,
  FormField,
  InlineAlertBanner,
  SecretInput,
  Select,
  SlideOverInspector,
  TextInput,
  useToast,
} from '../../components/ui';
import { parseStrictPort } from '../../lib/parsePort';
import { KeyValueMetaEditor } from './KeyValueMetaEditor';
import {
  validateAgentAddr,
  validateProviderMetaEntry,
  validateSafeName,
  validateShortId,
} from './nodeValidation';

export interface AddNodeDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated?: (node: NodeDTO) => void;
}

const DEFAULT_EXTENDED_TRANSPORTS: ReadonlyArray<{ value: ClientTransport; label: string; note?: string }> = [
  { value: 'xhttp', label: 'xhttp (Native Create)' },
  { value: 'vision', label: 'vision (Native Create)' },
  { value: 'ws', label: 'ws (Extended via Core Config)' },
  { value: 'grpc', label: 'grpc (Extended via Core Config)' },
  { value: 'httpupgrade', label: 'httpupgrade (Extended via Core Config)' },
];

function isExtendedTransport(transport: ClientTransport): boolean {
  return transport === 'ws' || transport === 'grpc' || transport === 'httpupgrade';
}

export function AddNodeDrawer({ open, onOpenChange, onCreated }: AddNodeDrawerProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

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

  const coresQuery = useQuery({
    queryKey: queryKeys.cores(),
    queryFn: () => nodesApi.listCores(),
    enabled: open,
  });

  const providersQuery = useQuery({
    queryKey: queryKeys.providers.list(),
    queryFn: () => providersApi.list(),
    enabled: open,
  });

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
        title: 'REALITY keypair generated',
        description: 'Private key, public key, and short ID populated.',
      });
    },
    onError: (err) => {
      setSubmitError(err instanceof Error ? err.message : 'Failed to generate REALITY keypair.');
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
      ? 'External REALITY destination (host:port) is required when mode is External.'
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

      // POST /api/v1/nodes only accepts 'xhttp' | 'vision'.
      // Extended transports ('ws' | 'grpc' | 'httpupgrade') are chained via PUT /nodes/{id}/config.
      const createTransport: ClientTransport =
        coreType === 'xray' && isExtendedTransport(clientTransport) ? 'xhttp' : clientTransport;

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

      if (coreType === 'xray' && isExtendedTransport(clientTransport)) {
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
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      if (chainedWarning) {
        toast({
          severity: 'warning',
          title: `Node ${node.name} created with config warning`,
          description: `Node was created, but applying extended transport "${clientTransport}" failed: ${chainedWarning}`,
        });
      } else {
        toast({
          severity: 'success',
          title: `Node ${node.name} created`,
          description: isExtendedTransport(clientTransport)
            ? `Extended transport "${clientTransport}" staged in core config.`
            : 'Ready for first agent poll.',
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
        ? 'External REALITY destination is required.'
        : null;

    if (vName || vAgent || vDirect || vTransit || vCover || vShort || vDest || metaError) {
      setSubmitError(vName || vAgent || vDirect || vTransit || vCover || vShort || vDest || metaError);
      return;
    }

    createMutation.mutate();
  };

  const availableCores = coresQuery.data?.items ?? [];

  return (
    <SlideOverInspector
      open={open}
      onOpenChange={(next) => {
        if (!next) resetForm();
        onOpenChange(next);
      }}
      width={520}
      title="Add Cluster Node"
      subtitle="Register an Xray or HAProxy node over mTLS"
      dirty={isDirty}
      footer={
        <>
          <Button
            variant="secondary"
            size="md"
            onClick={() => {
              resetForm();
              onOpenChange(false);
            }}
          >
            Cancel
          </Button>
          <Button variant="primary" size="md" loading={createMutation.isPending} onClick={handleSubmit}>
            Create Node
          </Button>
        </>
      }
    >
      <form
        className="flex flex-col gap-5"
        onSubmit={(e) => {
          e.preventDefault();
          handleSubmit();
        }}
      >
        {submitError ? <InlineAlertBanner severity="error" message={submitError} /> : null}

        <div className="flex flex-col gap-3">
          <span className="type-header text-[#8B8FA3]">Core Driver &amp; Identity</span>
          <div className="grid grid-cols-2 gap-2" role="radiogroup" aria-label="Core driver type">
            {(['xray', 'haproxy'] as const).map((type) => {
              const spec = availableCores.find((c) => c.type === type);
              const selected = coreType === type;
              return (
                <button
                  key={type}
                  type="button"
                  role="radio"
                  aria-checked={selected}
                  onClick={() => setCoreType(type)}
                  className={
                    selected
                      ? 'waygate-pill-active flex items-center gap-2.5 rounded-[12px] border border-[#9D86FF]/50 px-3.5 py-3 text-left'
                      : 'flex items-center gap-2.5 rounded-[12px] border border-white/8 bg-[#0D0D14] px-3.5 py-3 text-left hover:border-[#626780]'
                  }
                >
                  <span className={type === 'xray' ? 'text-[#4FD1C5]' : 'text-[#D67BE8]'}>
                    {type === 'xray' ? <CoreXray size={18} /> : <CoreHaproxy size={18} />}
                  </span>
                  <span className="flex flex-col">
                    <span className="type-table text-[#F8FAFC]">
                      {spec?.display_name ?? (type === 'xray' ? 'Xray (VLESS)' : 'HAProxy')}
                    </span>
                    <span className="type-meta text-[#8B8FA3]">
                      {type === 'xray' ? 'Client termination & transit' : 'Transit relay passthrough'}
                    </span>
                  </span>
                </button>
              );
            })}
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField id="add-node-name" label="Node Name" required error={nameError ?? undefined}>
              <TextInput
                id="add-node-name"
                placeholder="edge-eu-01"
                monospace
                value={name}
                hasError={Boolean(nameError)}
                onChange={(e) => setName(e.target.value)}
              />
            </FormField>

            <FormField id="add-node-label-base" label="Host Label Base" optional>
              <TextInput
                id="add-node-label-base"
                placeholder="DE Edge"
                value={hostLabelBase}
                onChange={(e) => setHostLabelBase(e.target.value)}
              />
            </FormField>
          </div>
        </div>

        <div className="flex flex-col gap-3">
          <span className="type-header text-[#8B8FA3]">Agent &amp; Network Endpoints</span>
          <FormField
            id="add-node-agent-addr"
            label="mTLS Agent Address (ip:port)"
            required
            helperText="Raw loopback, RFC 1918, or ULA ip:port without https:// scheme."
            error={agentAddrError ?? undefined}
          >
            <TextInput
              id="add-node-agent-addr"
              placeholder="10.250.0.11:9223"
              monospace
              value={agentAddr}
              hasError={Boolean(agentAddrError)}
              onChange={(e) => setAgentAddr(e.target.value)}
            />
          </FormField>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField id="add-node-wg-ip" label="WireGuard IP (wg0)" optional>
              <TextInput
                id="add-node-wg-ip"
                placeholder="10.250.0.11"
                monospace
                value={wgIp}
                onChange={(e) => setWgIp(e.target.value)}
              />
            </FormField>
            <FormField id="add-node-domain" label="Public Hostname" optional>
              <TextInput
                id="add-node-domain"
                placeholder="edge-eu-01.example.com"
                monospace
                value={publicDomain}
                onChange={(e) => setPublicDomain(e.target.value)}
              />
            </FormField>
            <FormField id="add-node-ipv4" label="Public IPv4" optional>
              <TextInput
                id="add-node-ipv4"
                placeholder="198.51.100.11"
                monospace
                value={publicIpv4}
                onChange={(e) => setPublicIpv4(e.target.value)}
              />
            </FormField>
            <FormField id="add-node-ipv6" label="Public IPv6" optional>
              <TextInput
                id="add-node-ipv6"
                placeholder="2001:db8::11"
                monospace
                value={publicIpv6}
                onChange={(e) => setPublicIpv6(e.target.value)}
              />
            </FormField>
          </div>

          <div className="grid grid-cols-3 gap-3">
            <FormField id="add-node-direct-port" label="Direct Port" error={directPortError ?? undefined}>
              <TextInput
                id="add-node-direct-port"
                type="text"
                inputMode="numeric"
                monospace
                hasError={Boolean(directPortError)}
                value={directPort}
                onChange={(e) => {
                  setSubmitError(null);
                  setDirectPort(e.target.value);
                }}
              />
            </FormField>
            <FormField id="add-node-transit-port" label="Transit Port" error={transitPortError ?? undefined}>
              <TextInput
                id="add-node-transit-port"
                type="text"
                inputMode="numeric"
                monospace
                hasError={Boolean(transitPortError)}
                value={transitPort}
                onChange={(e) => {
                  setSubmitError(null);
                  setTransitPort(e.target.value);
                }}
              />
            </FormField>
            <FormField id="add-node-cover-port" label="Cover TLS Port" error={coverTlsPortError ?? undefined}>
              <TextInput
                id="add-node-cover-port"
                type="text"
                inputMode="numeric"
                monospace
                hasError={Boolean(coverTlsPortError)}
                value={coverTlsPort}
                onChange={(e) => {
                  setSubmitError(null);
                  setCoverTlsPort(e.target.value);
                }}
              />
            </FormField>
          </div>

          <div className="flex flex-wrap gap-4 pt-1">
            <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-[#F8FAFC]">
              <input
                type="checkbox"
                checked={enabled}
                onChange={(e) => setEnabled(e.target.checked)}
                className="size-4 accent-[#7B61FF]"
              />
              <span>Enabled on creation</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-[#F8FAFC]">
              <input
                type="checkbox"
                checked={behindSniMux}
                onChange={(e) => setBehindSniMux(e.target.checked)}
                className="size-4 accent-[#7B61FF]"
              />
              <span>Behind SNI Mux</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-[#F8FAFC]">
              <input
                type="checkbox"
                checked={publishIpv6}
                onChange={(e) => setPublishIpv6(e.target.checked)}
                className="size-4 accent-[#7B61FF]"
              />
              <span>Advertise IPv6 in subscriptions</span>
            </label>
          </div>
        </div>

        {coreType === 'xray' ? (
          <div className="flex flex-col gap-3 rounded-[16px] border border-white/8 bg-[#111118] p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="type-header text-[#4FD1C5]">Xray VLESS &amp; REALITY</span>
              <Button
                variant="secondary"
                size="sm"
                leftIcon={<Key size={14} />}
                loading={keygenMutation.isPending}
                onClick={() => keygenMutation.mutate()}
              >
                Generate REALITY Keypair
              </Button>
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <FormField
                id="add-node-client-transport"
                label="Client Transport"
                helperText={
                  isExtendedTransport(clientTransport)
                    ? 'Creates node with xhttp and chains PUT /config to stage extended transport.'
                    : 'Supported directly on POST /nodes.'
                }
              >
                <Select
                  id="add-node-client-transport"
                  value={clientTransport}
                  onChange={(e) => setClientTransport(e.target.value as ClientTransport)}
                >
                  {DEFAULT_EXTENDED_TRANSPORTS.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </Select>
              </FormField>

              <FormField id="add-node-transit-transport" label="Transit Transport">
                <Select
                  id="add-node-transit-transport"
                  value={transitTransport}
                  onChange={(e) => setTransitTransport(e.target.value as TransitTransport)}
                >
                  <option value="xhttp">xhttp</option>
                  <option value="vision">vision</option>
                </Select>
              </FormField>

              <FormField id="add-node-reality-mode" label="REALITY Mode">
                <Select
                  id="add-node-reality-mode"
                  value={realityMode}
                  onChange={(e) => setRealityMode(e.target.value as RealityMode)}
                >
                  <option value="self_steal">Self-Steal (cover_site)</option>
                  <option value="external">External Dest</option>
                </Select>
              </FormField>

              <FormField id="add-node-reality-sni" label="REALITY SNI" optional>
                <TextInput
                  id="add-node-reality-sni"
                  placeholder="edge-eu-01.example.com"
                  monospace
                  value={realitySni}
                  onChange={(e) => setRealitySni(e.target.value)}
                />
              </FormField>
            </div>

            {realityMode === 'external' ? (
              <FormField
                id="add-node-reality-dest"
                label="External REALITY Destination"
                required
                error={realityDestError ?? undefined}
              >
                <TextInput
                  id="add-node-reality-dest"
                  placeholder="cdn.example.com:443"
                  monospace
                  value={realityDest}
                  hasError={Boolean(realityDestError)}
                  onChange={(e) => setRealityDest(e.target.value)}
                />
              </FormField>
            ) : null}

            <FormField id="add-node-reality-privkey" label="REALITY Private Key" optional>
              <SecretInput
                id="add-node-reality-privkey"
                placeholder="43-char base64url X25519 private key"
                value={realityPrivateKey}
                onChange={(e) => setRealityPrivateKey(e.target.value)}
              />
            </FormField>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <FormField id="add-node-reality-pubkey" label="REALITY Public Key" optional>
                <TextInput
                  id="add-node-reality-pubkey"
                  placeholder="Derived or generated"
                  monospace
                  value={realityPublicKey}
                  onChange={(e) => setRealityPublicKey(e.target.value)}
                />
              </FormField>
              <FormField
                id="add-node-reality-shortid"
                label="REALITY Short ID"
                optional
                error={shortIdError ?? undefined}
              >
                <TextInput
                  id="add-node-reality-shortid"
                  placeholder="a1b2c3d4"
                  monospace
                  value={realityShortId}
                  hasError={Boolean(shortIdError)}
                  onChange={(e) => setRealityShortId(e.target.value)}
                />
              </FormField>
            </div>
          </div>
        ) : null}

        <div className="flex flex-col gap-3">
          <span className="type-header text-[#8B8FA3]">Cloud &amp; DNS Providers (Optional)</span>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField id="add-node-ip-provider" label="VM / IP Provider" optional>
              <Select
                id="add-node-ip-provider"
                value={ipProviderId}
                onChange={(e) => setIpProviderId(e.target.value)}
              >
                <option value="">Unbound</option>
                {vmProviders.map((p) => (
                  <option key={p.id} value={String(p.id)}>
                    {p.name} ({p.kind})
                  </option>
                ))}
              </Select>
            </FormField>
            <FormField id="add-node-dns-provider" label="DNS Provider" optional>
              <Select
                id="add-node-dns-provider"
                value={dnsProviderId}
                onChange={(e) => setDnsProviderId(e.target.value)}
              >
                <option value="">Unbound</option>
                {dnsProviders.map((p) => (
                  <option key={p.id} value={String(p.id)}>
                    {p.name} ({p.kind})
                  </option>
                ))}
              </Select>
            </FormField>
          </div>

          {ipProviderId ? (
            <KeyValueMetaEditor
              idPrefix="add-ip-meta"
              label="IP Provider Metadata"
              entries={ipProviderMeta}
              onChange={setIpProviderMeta}
            />
          ) : null}

          {dnsProviderId ? (
            <KeyValueMetaEditor
              idPrefix="add-dns-meta"
              label="DNS Provider Metadata"
              entries={dnsProviderMeta}
              onChange={setDnsProviderMeta}
            />
          ) : null}
        </div>
      </form>
    </SlideOverInspector>
  );
}
