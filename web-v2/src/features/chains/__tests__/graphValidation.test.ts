import { describe, expect, it } from 'vitest';
import type { ChainDTO, GatewayDTO, NodeDTO } from '../../../api/types';
import {
  MAX_CHAIN_HOPS,
  analyzeChainDraft,
  buildCreateChainPayload,
  buildPatchChainPayload,
  createEmptyDraft,
  draftFromChain,
  getHopGatewayOptions,
  getHopNodeOptions,
  type ChainDraft,
} from '../graphValidation';

function makeNode(overrides: Partial<NodeDTO> & { id: number; name: string }): NodeDTO {
  return {
    agent_addr: `10.250.0.${overrides.id}:9223`,
    behind_sni_mux: false,
    client_transport: 'xhttp',
    config_mode: 'managed',
    core_config: {},
    core_type: 'xray',
    cover_tls_port: 9443,
    created_at: '2026-01-01T00:00:00Z',
    direct_port: 8443,
    dns_provider_id: null,
    dns_provider_meta: {},
    enabled: true,
    exit_sni_mux: false,
    host_label_base: overrides.name,
    ip_provider_id: null,
    ip_provider_meta: {},
    last_config_hash: 'abc123',
    last_error: '',
    last_seen_at: '2026-01-01T00:00:00Z',
    last_xray_version: '25.1.1',
    public_domain: `${overrides.name}.example.com`,
    public_ipv4: `192.0.2.${10 + overrides.id}`,
    public_ipv6: `2001:db8::${overrides.id}`,
    publish_ipv6: false,
    reality_dest: 'example.com:443',
    reality_mode: 'self_steal',
    reality_public_key: 'example-public-key',
    reality_short_id: '0123456789abcdef',
    reality_sni: `${overrides.name}.example.com`,
    transit_port: 8444,
    transit_transport: 'xhttp',
    updated_at: '2026-01-01T00:00:00Z',
    wg_ip: `10.250.0.${overrides.id}`,
    ...overrides,
  };
}

function makeGateway(overrides: Partial<GatewayDTO> & { id: number; name: string }): GatewayDTO {
  return {
    created_at: '2026-01-01T00:00:00Z',
    last_probe_at: null,
    last_probe_egress_ip: '',
    last_probe_error: '',
    last_probe_ok: null,
    last_probe_rtt_ms: 0,
    protocol: 'vless',
    summary: {
      host: `203.0.113.${50 + overrides.id}`,
      port: 443,
      protocol: 'vless',
      security: 'reality',
      sni: 'gw.example.com',
      transport: 'tcp',
    },
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

describe('graphValidation', () => {
  const haproxy1 = makeNode({
    id: 1,
    name: 'edge-eu-01',
    core_type: 'haproxy',
    core_config: {
      default_listen_port: 443,
      sni_routing_mode: 'auto',
      send_proxy_v2: false,
    },
  });
  const xray2 = makeNode({
    id: 2,
    name: 'core-de-02',
    core_type: 'xray',
    reality_sni: 'core-de.example.com',
  });
  const xray3 = makeNode({
    id: 3,
    name: 'exit-nl-03',
    core_type: 'xray',
    reality_sni: 'exit-nl.example.com',
  });
  const disabledNode4 = makeNode({
    id: 4,
    name: 'standby-04',
    core_type: 'xray',
    enabled: false,
  });
  const ipv4OnlyNode5 = makeNode({
    id: 5,
    name: 'v4-only-05',
    core_type: 'xray',
    public_ipv6: '',
    wg_ip: '',
  });

  const gw1 = makeGateway({ id: 10, name: 'gw-egress-01' });
  const gw2 = makeGateway({ id: 11, name: 'gw-transit-02' });

  const allNodes = [haproxy1, xray2, xray3, disabledNode4, ipv4OnlyNode5];
  const allGateways = [gw1, gw2];

  it('rejects 0 hops and >16 hops while accepting 1..16 hops', () => {
    const emptyDraft: ChainDraft = {
      name: 'zero-hops',
      label: '',
      entryPort: 443,
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: [],
    };
    const zeroResult = analyzeChainDraft(emptyDraft, {
      nodes: allNodes,
      gateways: allGateways,
    });
    expect(zeroResult.valid).toBe(false);
    expect(zeroResult.issues.some((i) => i.message.includes('between 1 and 16'))).toBe(true);

    const manyNodes = Array.from({ length: MAX_CHAIN_HOPS + 1 }, (_, idx) =>
      makeNode({ id: 100 + idx, name: `node-${idx}` }),
    );
    const seventeenDraft: ChainDraft = {
      name: 'too-many-hops',
      label: '',
      entryPort: 443,
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: manyNodes.map((n, idx) => ({
        clientKey: `k-${idx}`,
        kind: 'node',
        nodeId: n.id,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitUuid: '',
      })),
    };
    const overResult = analyzeChainDraft(seventeenDraft, {
      nodes: manyNodes,
      gateways: allGateways,
    });
    expect(overResult.valid).toBe(false);
    expect(overResult.issues.some((i) => i.message.includes('between 1 and 16'))).toBe(true);

    const sixteenDraft: ChainDraft = {
      ...seventeenDraft,
      name: 'max-sixteen-hops',
      hops: seventeenDraft.hops.slice(0, MAX_CHAIN_HOPS),
    };
    const validResult = analyzeChainDraft(sixteenDraft, {
      nodes: manyNodes,
      gateways: allGateways,
    });
    expect(validResult.valid).toBe(true);
    expect(validResult.terminatingHopIdx).toBe(0);
  });

  it('rejects Hop 0 with kind gateway', () => {
    const draft: ChainDraft = {
      name: 'gw-first',
      label: '',
      entryPort: 443,
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'gateway',
          nodeId: null,
          gatewayId: gw1.id,
          transitFamily: 'auto',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
      ],
    };

    const res = analyzeChainDraft(draft, { nodes: allNodes, gateways: allGateways });
    expect(res.valid).toBe(false);
    expect(res.issues.some((i) => i.message.includes('Hop 0 must be a managed node'))).toBe(true);
  });

  it('rejects duplicate node_id, duplicate gateway_id, and hop gateway duplicating egress gateway', () => {
    const dupNodeDraft: ChainDraft = {
      name: 'dup-node',
      label: '',
      entryPort: 443,
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
      ],
    };
    const dupNodeRes = analyzeChainDraft(dupNodeDraft, {
      nodes: allNodes,
      gateways: allGateways,
    });
    expect(dupNodeRes.valid).toBe(false);
    expect(dupNodeRes.issues.some((i) => i.message.includes('Duplicate node_id'))).toBe(true);

    const dupGwDraft: ChainDraft = {
      name: 'dup-gw',
      label: '',
      entryPort: 443,
      egressMode: 'gateway',
      gatewayId: gw1.id,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'gateway',
          nodeId: null,
          gatewayId: gw1.id,
          transitFamily: 'auto',
          transitUuid: '',
        },
      ],
    };
    const dupGwRes = analyzeChainDraft(dupGwDraft, {
      nodes: allNodes,
      gateways: allGateways,
    });
    expect(dupGwRes.valid).toBe(false);
    expect(dupGwRes.issues.some((i) => i.message.includes('cannot duplicate the chain egress gateway'))).toBe(
      true,
    );
  });

  it('enforces egress_mode gateway_id rules and wg0 after gateway restriction', () => {
    const invalidDirectGw: ChainDraft = {
      name: 'bad-direct',
      label: '',
      entryPort: 443,
      egressMode: 'direct',
      gatewayId: gw1.id,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
      ],
    };
    expect(analyzeChainDraft(invalidDirectGw, { nodes: allNodes, gateways: allGateways }).valid).toBe(false);

    const wg0AfterGw: ChainDraft = {
      name: 'wg0-after-gw',
      label: '',
      entryPort: 443,
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'gateway',
          nodeId: null,
          gatewayId: gw2.id,
          transitFamily: 'auto',
          transitUuid: '',
        },
        {
          clientKey: 'h2',
          kind: 'node',
          nodeId: xray3.id,
          gatewayId: null,
          transitFamily: 'wg0',
          transitUuid: '',
        },
      ],
    };
    const wg0Res = analyzeChainDraft(wg0AfterGw, { nodes: allNodes, gateways: allGateways });
    expect(wg0Res.valid).toBe(false);
    expect(
      wg0Res.issues.some((i) => i.message.includes('wg0 transit cannot immediately follow a gateway hop')),
    ).toBe(true);
  });

  it('enforces ipv6 on both target and preceding node when enabled, and relaxes for disabled/blackhole', () => {
    const badIpv6: ChainDraft = {
      name: 'ipv6-check',
      label: '',
      entryPort: 443,
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: ipv4OnlyNode5.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv6',
          transitUuid: '',
        },
      ],
    };
    const resEnabled = analyzeChainDraft(badIpv6, { nodes: allNodes, gateways: allGateways });
    expect(resEnabled.valid).toBe(false);
    expect(resEnabled.issues.some((i) => i.message.includes('requires public_ipv6 on preceding node'))).toBe(
      true,
    );

    // Disabled chain allows disabled node and missing IPv6
    const disabledDraft: ChainDraft = {
      ...badIpv6,
      enabled: false,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: disabledNode4.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
        ...badIpv6.hops.slice(1),
      ],
    };
    expect(analyzeChainDraft(disabledDraft, { nodes: allNodes, gateways: allGateways }).valid).toBe(true);

    // Blackhole mode allows HAProxy-only chain without terminating Xray hop
    const blackholeDraft: ChainDraft = {
      name: 'sink-drop',
      label: 'Blackhole',
      entryPort: 443,
      egressMode: 'blackhole',
      gatewayId: null,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: haproxy1.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
      ],
    };
    expect(analyzeChainDraft(blackholeDraft, { nodes: allNodes, gateways: allGateways }).valid).toBe(true);
  });

  it('enforces HAProxy placement rules and computes exact terminatingHopIdx', () => {
    const validHaChain: ChainDraft = {
      name: 'eu-xhttp-relay',
      label: 'EU Relay',
      entryPort: 443,
      egressMode: 'gateway',
      gatewayId: gw1.id,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: haproxy1.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'wg0',
          transitUuid: '',
        },
      ],
    };
    const validRes = analyzeChainDraft(validHaChain, {
      nodes: allNodes,
      gateways: allGateways,
    });
    expect(validRes.valid).toBe(true);
    expect(validRes.terminatingHopIdx).toBe(1);
    expect(validRes.hopRoles).toEqual(['entry_relay', 'client_termination']);

    // HAProxy after Xray is rejected
    const haAfterXray: ChainDraft = {
      ...validHaChain,
      hops: [validHaChain.hops[1]!, validHaChain.hops[0]!],
    };
    const afterRes = analyzeChainDraft(haAfterXray, {
      nodes: allNodes,
      gateways: allGateways,
    });
    expect(afterRes.valid).toBe(false);
    expect(afterRes.issues.some((i) => i.message.includes('cannot be the egress/last hop'))).toBe(true);
    expect(afterRes.issues.some((i) => i.message.includes('cannot follow terminating hop'))).toBe(true);

    // HAProxy before gateway hop is rejected
    const haBeforeGw: ChainDraft = {
      name: 'ha-before-gw',
      label: '',
      entryPort: 443,
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: haproxy1.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'gateway',
          nodeId: null,
          gatewayId: gw2.id,
          transitFamily: 'auto',
          transitUuid: '',
        },
        {
          clientKey: 'h2',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
      ],
    };
    const gwRes = analyzeChainDraft(haBeforeGw, { nodes: allNodes, gateways: allGateways });
    expect(gwRes.valid).toBe(false);
    expect(
      gwRes.issues.some((i) => i.message.includes('Gateway hop cannot immediately follow an HAProxy node')),
    ).toBe(true);

    // getHopNodeOptions marks unused HAProxy disabled on last hop
    const haproxyUnused = makeNode({
      id: 6,
      name: 'edge-us-06',
      core_type: 'haproxy',
    });
    const lastHopOptions = getHopNodeOptions(1, validHaChain, [...allNodes, haproxyUnused]);
    const haOpt = lastHopOptions.find((o) => o.item.id === haproxyUnused.id);
    expect(haOpt?.disabled).toBe(true);
    expect(haOpt?.reason).toContain('HAProxy cannot be last hop');

    // getHopNodeOptions still marks currently selected HAProxy disabled when in an ineligible position
    const selectedLastHopOpts = getHopNodeOptions(1, haAfterXray, allNodes);
    const selectedLastHaOpt = selectedLastHopOpts.find((o) => o.item.id === haproxy1.id);
    expect(selectedLastHaOpt?.disabled).toBe(true);
    expect(selectedLastHaOpt?.reason).toContain('HAProxy cannot be last hop');

    const haMiddleAfterXray: ChainDraft = {
      ...validHaChain,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: haproxy1.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
        {
          clientKey: 'h2',
          kind: 'node',
          nodeId: xray3.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
      ],
    };
    const middleHaOpts = getHopNodeOptions(1, haMiddleAfterXray, allNodes);
    const middleHaOpt = middleHaOpts.find((o) => o.item.id === haproxy1.id);
    expect(middleHaOpt?.disabled).toBe(true);
    expect(middleHaOpt?.reason).toContain('HAProxy cannot follow terminating Xray Hop 0');

    const haBeforeGwOpts = getHopNodeOptions(0, haBeforeGw, allNodes);
    const haBeforeGwOpt = haBeforeGwOpts.find((o) => o.item.id === haproxy1.id);
    expect(haBeforeGwOpt?.disabled).toBe(true);
    expect(haBeforeGwOpt?.reason).toContain('HAProxy cannot precede gateway hop');
  });

  it('enforces HAProxy shared (nodeId, port) SNI uniqueness and sni_routing_mode=off conflict', () => {
    const existingChain: ChainDTO = {
      id: 99,
      name: 'existing-ha-chain',
      label: 'Existing',
      entry_port: 443,
      egress_mode: 'direct',
      gateway_id: null,
      enabled: true,
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: 'node',
          node_id: haproxy1.id,
          node_name: haproxy1.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_uuid: '',
        },
        {
          id: 2,
          hop_order: 1,
          kind: 'node',
          node_id: xray2.id,
          node_name: xray2.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4',
          transit_uuid: 'uuid-1',
        },
      ],
    };

    // Duplicate SNI on shared HAProxy port 443
    const collidingSniDraft = draftFromChain({
      ...existingChain,
      id: 100,
      name: 'new-colliding-chain',
    });
    const dupSniRes = analyzeChainDraft(collidingSniDraft, {
      nodes: allNodes,
      gateways: allGateways,
      existingChains: [existingChain],
      editingChainId: null,
    });
    expect(dupSniRes.valid).toBe(false);
    expect(dupSniRes.issues.some((i) => i.message.includes('Duplicate SNI'))).toBe(true);

    // Distinct SNI on shared HAProxy port passes when sni_routing_mode=auto
    const distinctSniDraft: ChainDraft = {
      ...collidingSniDraft,
      hops: [collidingSniDraft.hops[0]!, { ...collidingSniDraft.hops[1]!, nodeId: xray3.id }],
    };
    expect(
      analyzeChainDraft(distinctSniDraft, {
        nodes: allNodes,
        gateways: allGateways,
        existingChains: [existingChain],
        editingChainId: null,
      }).valid,
    ).toBe(true);

    // sni_routing_mode=off fails when sharing (nodeId, port)
    const haOffNode = makeNode({
      ...haproxy1,
      core_config: { default_listen_port: 443, sni_routing_mode: 'off' },
    });
    const offRes = analyzeChainDraft(distinctSniDraft, {
      nodes: [haOffNode, xray2, xray3],
      gateways: allGateways,
      existingChains: [existingChain],
      editingChainId: null,
    });
    expect(offRes.valid).toBe(false);
    expect(offRes.issues.some((i) => i.message.includes('sni_routing_mode=off'))).toBe(true);
  });

  it('allows HAProxy send_proxy_v2=false with behind_sni_mux Xray lacking explicit accept_proxy_protocol, while flagging explicit accept_proxy_protocol=true', () => {
    const xrayBehindMuxImplicit = makeNode({
      id: 20,
      name: 'core-mux-implicit-20',
      core_type: 'xray',
      behind_sni_mux: true,
      core_config: {},
    });

    const implicitDraft: ChainDraft = {
      name: 'ha-mux-implicit',
      label: '',
      entryPort: 443,
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: haproxy1.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xrayBehindMuxImplicit.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
      ],
    };

    const implicitRes = analyzeChainDraft(implicitDraft, {
      nodes: [haproxy1, xrayBehindMuxImplicit],
      gateways: allGateways,
    });
    expect(implicitRes.valid).toBe(true);
    expect(implicitRes.issues).toHaveLength(0);

    const xrayExplicitAcceptProxy = makeNode({
      id: 21,
      name: 'core-mux-explicit-21',
      core_type: 'xray',
      behind_sni_mux: true,
      core_config: {
        sockopt: {
          accept_proxy_protocol: true,
        },
      },
    });

    const explicitConflictDraft: ChainDraft = {
      ...implicitDraft,
      name: 'ha-mux-explicit-conflict',
      hops: [
        implicitDraft.hops[0]!,
        {
          ...implicitDraft.hops[1]!,
          nodeId: xrayExplicitAcceptProxy.id,
        },
      ],
    };

    const explicitRes = analyzeChainDraft(explicitConflictDraft, {
      nodes: [haproxy1, xrayExplicitAcceptProxy],
      gateways: allGateways,
    });
    expect(explicitRes.valid).toBe(false);
    expect(explicitRes.issues.some((i) => i.message.includes('requires accept_proxy_protocol=true'))).toBe(
      true,
    );
  });

  it('builds strict Create/Patch payloads omitting forbidden fields and preserving tri-state gateway_id: null', () => {
    const draft: ChainDraft = {
      name: 'strict-chain',
      label: 'Strict',
      entryPort: 0,
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: 'should-be-omitted-on-hop-0',
        },
        {
          clientKey: 'h1',
          kind: 'gateway',
          nodeId: null,
          gatewayId: gw2.id,
          transitFamily: 'auto',
          transitUuid: '',
        },
        {
          clientKey: 'h2',
          kind: 'node',
          nodeId: xray3.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
      ],
    };

    const createPayload = buildCreateChainPayload(draft);
    expect('gateway_id' in createPayload).toBe(false);
    expect(createPayload.hops[0]).toEqual({
      hop_order: 0,
      kind: 'node',
      node_id: xray2.id,
      transit_family: 'ipv4',
    });
    expect('gateway_id' in createPayload.hops[0]!).toBe(false);
    expect('transit_uuid' in createPayload.hops[0]!).toBe(false);

    expect(createPayload.hops[1]).toEqual({
      hop_order: 1,
      kind: 'gateway',
      gateway_id: gw2.id,
      transit_family: 'auto',
    });
    expect('node_id' in createPayload.hops[1]!).toBe(false);
    expect('transit_uuid' in createPayload.hops[1]!).toBe(false);

    const existingGatewayChain: ChainDTO = {
      id: 55,
      name: 'strict-chain',
      label: 'Strict',
      entry_port: 443,
      egress_mode: 'gateway',
      gateway_id: gw1.id,
      enabled: true,
      hops: [],
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    };
    const patchPayload = buildPatchChainPayload(draft, existingGatewayChain);
    expect(patchPayload.gateway_id).toBeNull();
    expect(Object.prototype.hasOwnProperty.call(patchPayload, 'gateway_id')).toBe(true);
  });

  it('createEmptyDraft selects an enabled xray node when available and leaves Hop 0 null in HAProxy-only or disabled clusters', () => {
    const mixedDraft = createEmptyDraft([haproxy1, xray2], 1);
    expect(mixedDraft.hops[0]?.nodeId).toBe(xray2.id);

    const haproxyOnlyDraft = createEmptyDraft([haproxy1], 2);
    expect(haproxyOnlyDraft.hops[0]?.nodeId).toBeNull();

    const disabledAndHaproxyDraft = createEmptyDraft([disabledNode4, haproxy1], 3);
    expect(disabledAndHaproxyDraft.hops[0]?.nodeId).toBeNull();

    const emptyClusterDraft = createEmptyDraft([], 4);
    expect(emptyClusterDraft.hops[0]?.nodeId).toBeNull();
  });

  it('getHopGatewayOptions disables currentGatewayId when it matches the chain egress gateway or another hop', () => {
    const collidingEgressDraft: ChainDraft = {
      name: 'gw-collision',
      label: '',
      entryPort: 443,
      egressMode: 'gateway',
      gatewayId: gw1.id,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'gateway',
          nodeId: null,
          gatewayId: gw1.id,
          transitFamily: 'auto',
          transitUuid: '',
        },
      ],
    };

    const egressCollisionOpts = getHopGatewayOptions(1, collidingEgressDraft, allGateways);
    const gw1EgressOpt = egressCollisionOpts.find((o) => o.item.id === gw1.id);
    const gw2EgressOpt = egressCollisionOpts.find((o) => o.item.id === gw2.id);
    expect(gw1EgressOpt?.disabled).toBe(true);
    expect(gw1EgressOpt?.reason).toBe('Selected as chain egress gateway');
    expect(gw2EgressOpt?.disabled).toBe(false);

    const dupHopGwDraft: ChainDraft = {
      ...collidingEgressDraft,
      egressMode: 'direct',
      gatewayId: null,
      hops: [
        ...collidingEgressDraft.hops,
        {
          clientKey: 'h2',
          kind: 'gateway',
          nodeId: null,
          gatewayId: gw1.id,
          transitFamily: 'auto',
          transitUuid: '',
        },
      ],
    };
    const dupHopOpts = getHopGatewayOptions(1, dupHopGwDraft, allGateways);
    const gw1DupOpt = dupHopOpts.find((o) => o.item.id === gw1.id);
    expect(gw1DupOpt?.disabled).toBe(true);
    expect(gw1DupOpt?.reason).toBe('Already used at Hop 2');
  });
});
