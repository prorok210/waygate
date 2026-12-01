import { useState } from 'react';
import { Link } from 'react-router-dom';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { nodesApi, queryKeys } from '../../api/queries';
import type {
  ChainDTO,
  ClientTransport,
  NodeDTO,
  PatchNodeRequest,
  RealityMode,
  TransitTransport,
} from '../../api/types';
import { Key } from '../../components/icons';
import {
  Button,
  DataTable,
  FormField,
  InlineAlertBanner,
  SecretInput,
  Select,
  StatusBadge,
  TextInput,
  useToast,
} from '../../components/ui';
import type { DataTableColumn } from '../../components/ui';
import { parseStrictPort } from '../../lib/parsePort';
import { validateAgentAddr, validateSafeName, validateShortId } from './nodeValidation';

type ExtendedClientTransport = 'ws' | 'grpc' | 'httpupgrade';

function isExtendedClientTransport(value: unknown): value is ExtendedClientTransport {
  return value === 'ws' || value === 'grpc' || value === 'httpupgrade';
}

function resolveInitialClientTransport(node: NodeDTO): ClientTransport {
  const coreCfgTransport =
    typeof node.core_config?.client_transport === 'string' ? node.core_config.client_transport : undefined;
  if (isExtendedClientTransport(coreCfgTransport)) {
    return coreCfgTransport;
  }
  if (isExtendedClientTransport(node.client_transport)) {
    return node.client_transport;
  }
  if (coreCfgTransport === 'vision' || node.client_transport === 'vision') {
    return 'vision';
  }
  return 'xhttp';
}

export interface NodeChainsAndTopologyTabProps {
  node: NodeDTO;
  chains: ChainDTO[];
}

export function NodeChainsAndTopologyTab({ node, chains }: NodeChainsAndTopologyTabProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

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
        title: 'New REALITY keypair staged',
        description: 'Save topology to apply.',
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
        if (!isExtendedClientTransport(clientTransport) && clientTransport !== initialClientTransport) {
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
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.detail(node.id) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      toast({ severity: 'success', title: `Topology saved for ${updated.name}` });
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

  const chainColumns: DataTableColumn<ChainDTO>[] = [
    {
      key: 'name',
      header: 'Chain',
      renderCell: (c) => (
        <Link to={`/chains?chain=${c.id}`} className="type-table text-[#9D86FF] hover:underline">
          {c.name}
        </Link>
      ),
    },
    {
      key: 'label',
      header: 'Label',
      renderCell: (c) => <span className="type-table text-[#F8FAFC]">{c.label || '—'}</span>,
    },
    {
      key: 'egress',
      header: 'Egress Mode',
      renderCell: (c) => (
        <span translate="no" className="type-mono-sm text-[#A0A4B8]">
          {c.egress_mode}
        </span>
      ),
    },
    {
      key: 'hops',
      header: 'Hops',
      renderCell: (c) => <span className="type-mono-sm text-[#F8FAFC]">{c.hops.length}</span>,
    },
    {
      key: 'status',
      header: 'State',
      renderCell: (c) => <StatusBadge variant={c.enabled ? 'active' : 'disabled'} size="sm" />,
    },
  ];

  return (
    <div className="flex flex-col gap-5">
      <DataTable
        title={`Referencing Chains (${chains.length})`}
        variant="dense"
        columns={chainColumns}
        rows={chains}
        getRowKey={(c) => c.id}
        emptyState={
          <p className="type-body text-[#8B8FA3]">
            No routing chains currently reference this node. Create a chain in Chains &amp; Topology to attach
            it.
          </p>
        }
      />

      <form
        className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5"
        onSubmit={(e) => {
          e.preventDefault();
          handleSave();
        }}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="type-heading text-[#F8FAFC]">Edit Topology &amp; REALITY Keys</h3>
            <p className="type-meta text-[#A0A4B8]">
              Updates apply via tri-state PATCH and fail-closed against active chain dependencies (409
              conflict).
            </p>
          </div>
          {node.core_type !== 'haproxy' ? (
            <Button
              variant="secondary"
              size="sm"
              leftIcon={<Key size={14} />}
              loading={keygenMutation.isPending}
              onClick={() => keygenMutation.mutate()}
            >
              Generate New Keypair
            </Button>
          ) : null}
        </div>

        {formError ? <InlineAlertBanner severity="error" message={formError} /> : null}

        <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
          <FormField id="topo-name" label="Node Name" required>
            <TextInput id="topo-name" monospace value={name} onChange={(e) => setName(e.target.value)} />
          </FormField>
          <FormField id="topo-label" label="Host Label Base">
            <TextInput
              id="topo-label"
              value={hostLabelBase}
              onChange={(e) => setHostLabelBase(e.target.value)}
            />
          </FormField>
          <FormField id="topo-agent" label="mTLS Agent Address" required>
            <TextInput
              id="topo-agent"
              monospace
              value={agentAddr}
              onChange={(e) => setAgentAddr(e.target.value)}
            />
          </FormField>
          <FormField id="topo-wg" label="WireGuard IP (wg0)">
            <TextInput id="topo-wg" monospace value={wgIp} onChange={(e) => setWgIp(e.target.value)} />
          </FormField>
          <FormField id="topo-ipv4" label="Public IPv4">
            <TextInput
              id="topo-ipv4"
              monospace
              value={publicIpv4}
              onChange={(e) => setPublicIpv4(e.target.value)}
            />
          </FormField>
          <FormField id="topo-ipv6" label="Public IPv6">
            <TextInput
              id="topo-ipv6"
              monospace
              value={publicIpv6}
              onChange={(e) => setPublicIpv6(e.target.value)}
            />
          </FormField>
          <FormField id="topo-domain" label="Public Domain">
            <TextInput
              id="topo-domain"
              monospace
              value={publicDomain}
              onChange={(e) => setPublicDomain(e.target.value)}
            />
          </FormField>
          <FormField id="topo-direct" label="Direct Port" error={directPortError ?? undefined}>
            <TextInput
              id="topo-direct"
              type="text"
              inputMode="numeric"
              monospace
              hasError={Boolean(directPortError)}
              value={directPort}
              onChange={(e) => {
                setFormError(null);
                setDirectPort(e.target.value);
              }}
            />
          </FormField>
          <FormField id="topo-transit" label="Transit Port" error={transitPortError ?? undefined}>
            <TextInput
              id="topo-transit"
              type="text"
              inputMode="numeric"
              monospace
              hasError={Boolean(transitPortError)}
              value={transitPort}
              onChange={(e) => {
                setFormError(null);
                setTransitPort(e.target.value);
              }}
            />
          </FormField>
          <FormField id="topo-cover" label="Cover TLS Port" error={coverTlsPortError ?? undefined}>
            <TextInput
              id="topo-cover"
              type="text"
              inputMode="numeric"
              monospace
              hasError={Boolean(coverTlsPortError)}
              value={coverTlsPort}
              onChange={(e) => {
                setFormError(null);
                setCoverTlsPort(e.target.value);
              }}
            />
          </FormField>
        </div>

        {node.core_type !== 'haproxy' ? (
          <div className="grid grid-cols-1 gap-3 border-t border-white/6 pt-4 md:grid-cols-3">
            <FormField
              id="topo-client-tr"
              label={
                isExtendedClientTransport(initialClientTransport)
                  ? 'Client Transport (Extended · Preserved)'
                  : 'Client Transport (PATCH)'
              }
              helperText={
                isExtendedClientTransport(initialClientTransport)
                  ? `Preserved from core config ("${initialClientTransport}"); unrelated topology edits will not overwrite it.`
                  : 'Sent on PATCH only when changed.'
              }
            >
              <Select
                id="topo-client-tr"
                value={clientTransport}
                onChange={(e) => setClientTransport(e.target.value as ClientTransport)}
              >
                {isExtendedClientTransport(initialClientTransport) ? (
                  <option value={initialClientTransport}>
                    {initialClientTransport} (extended · preserved)
                  </option>
                ) : null}
                <option value="xhttp">xhttp</option>
                <option value="vision">vision</option>
              </Select>
            </FormField>
            <FormField id="topo-transit-tr" label="Transit Transport">
              <Select
                id="topo-transit-tr"
                value={transitTransport}
                onChange={(e) => setTransitTransport(e.target.value as TransitTransport)}
              >
                <option value="xhttp">xhttp</option>
                <option value="vision">vision</option>
              </Select>
            </FormField>
            <FormField id="topo-reality-mode" label="REALITY Mode">
              <Select
                id="topo-reality-mode"
                value={realityMode}
                onChange={(e) => setRealityMode(e.target.value as RealityMode)}
              >
                <option value="self_steal">self_steal</option>
                <option value="external">external</option>
              </Select>
            </FormField>
            {realityMode === 'external' ? (
              <FormField id="topo-reality-dest" label="REALITY Dest">
                <TextInput
                  id="topo-reality-dest"
                  monospace
                  value={realityDest}
                  onChange={(e) => setRealityDest(e.target.value)}
                />
              </FormField>
            ) : null}
            <FormField id="topo-reality-sni" label="REALITY SNI">
              <TextInput
                id="topo-reality-sni"
                monospace
                value={realitySni}
                onChange={(e) => setRealitySni(e.target.value)}
              />
            </FormField>
            <FormField id="topo-reality-sid" label="REALITY Short ID">
              <TextInput
                id="topo-reality-sid"
                monospace
                value={realityShortId}
                onChange={(e) => setRealityShortId(e.target.value)}
              />
            </FormField>
            <FormField id="topo-reality-pub" label="REALITY Public Key">
              <TextInput
                id="topo-reality-pub"
                monospace
                value={realityPublicKey}
                onChange={(e) => setRealityPublicKey(e.target.value)}
              />
            </FormField>
            <FormField id="topo-reality-priv" label="New REALITY Private Key" optional>
              <SecretInput
                id="topo-reality-priv"
                placeholder="Leave blank to keep existing"
                value={realityPrivateKey}
                onChange={(e) => setRealityPrivateKey(e.target.value)}
              />
            </FormField>
          </div>
        ) : null}

        <div className="flex flex-wrap items-center justify-between gap-4 border-t border-white/6 pt-4">
          <div className="flex flex-wrap gap-4">
            <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-[#F8FAFC]">
              <input
                type="checkbox"
                checked={enabled}
                onChange={(e) => setEnabled(e.target.checked)}
                className="size-4 accent-[#7B61FF]"
              />
              <span>Node Enabled</span>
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
              <span>Publish IPv6</span>
            </label>
          </div>

          <Button type="submit" variant="primary" size="md" loading={patchMutation.isPending}>
            Save Topology
          </Button>
        </div>
      </form>
    </div>
  );
}
