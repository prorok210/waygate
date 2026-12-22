import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import {
  type ChainDraft,
  MAX_CHAIN_HOPS,
  buildCreateChainPayload,
  buildPatchChainPayload,
  draftFromChain,
  filterCatalogGateways,
  filterCatalogNodes,
  isDropInvalidForIndex,
} from '../model/chainDraft';
import {
  analyzeChainDraft,
  createEmptyDraft,
  getHopGatewayOptions,
  getHopNodeOptions,
} from '../model/graphValidation';
import { makeGateway, makeNode } from './fixtures';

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
    last_seen_at: null,
  });
  const ipv4OnlyNode5 = makeNode({
    id: 5,
    name: 'v4-only-05',
    core_type: 'xray',
    public_ipv6: '',
    wg_ip: '',
  });

  const gw1 = makeGateway({ id: 10, name: 'gw-egress-01', last_probe_ok: true });
  const gw2 = makeGateway({ id: 11, name: 'gw-transit-02', last_probe_ok: false });

  const allNodes = [haproxy1, xray2, xray3, disabledNode4, ipv4OnlyNode5];
  const allGateways = [gw1, gw2];

  it('rejects 0 hops and >16 hops while accepting 1..16 hops with plain operator summary', () => {
    const emptyDraft: ChainDraft = {
      name: 'zero-hops',
      label: '',
      entryPort: 443,
      clientInboundTag: '',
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
      clientInboundTag: '',
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: manyNodes.map((n, idx) => ({
        clientKey: `k-${idx}`,
        kind: 'node',
        nodeId: n.id,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitInboundTag: '',
        fallbackTransitInboundTag: '',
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
    expect(validResult.summary).not.toMatch(
      /FAIL-CLOSED GRAPH VERIFIED|TerminatingHopIdx|\[TERM\]|Reverse-topological|\bL4\b/i,
    );
  });

  it('rejects Hop 0 with kind gateway', () => {
    const draft: ChainDraft = {
      name: 'gw-first',
      label: '',
      entryPort: 443,
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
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
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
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
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'gateway',
          nodeId: null,
          gatewayId: gw1.id,
          transitFamily: 'auto',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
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
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    };
    expect(analyzeChainDraft(invalidDirectGw, { nodes: allNodes, gateways: allGateways }).valid).toBe(false);

    const wg0AfterGw: ChainDraft = {
      name: 'wg0-after-gw',
      label: '',
      entryPort: 443,
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'gateway',
          nodeId: null,
          gatewayId: gw2.id,
          transitFamily: 'auto',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h2',
          kind: 'node',
          nodeId: xray3.id,
          gatewayId: null,
          transitFamily: 'wg0',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    };
    const wg0Res = analyzeChainDraft(wg0AfterGw, { nodes: allNodes, gateways: allGateways });
    expect(wg0Res.valid).toBe(false);
    expect(
      wg0Res.issues.some((i) =>
        i.message.includes('Private / Overlay transit cannot immediately follow a gateway hop'),
      ),
    ).toBe(true);
  });

  it('enforces ipv6 on both target and preceding node when enabled, and relaxes for disabled/blackhole', () => {
    const badIpv6: ChainDraft = {
      name: 'ipv6-check',
      label: '',
      entryPort: 443,
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv6',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    };
    const resEnabled = analyzeChainDraft(badIpv6, { nodes: allNodes, gateways: allGateways });
    expect(resEnabled.valid).toBe(false);
    expect(resEnabled.issues.some((i) => i.message.includes('requires public_ipv6 on preceding node'))).toBe(
      true,
    );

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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        ...badIpv6.hops.slice(1),
      ],
    };
    expect(analyzeChainDraft(disabledDraft, { nodes: allNodes, gateways: allGateways }).valid).toBe(true);

    const blackholeDraft: ChainDraft = {
      name: 'sink-drop',
      label: 'Blackhole',
      entryPort: 443,
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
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
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'wg0',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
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

    const haAfterXray: ChainDraft = {
      ...validHaChain,
      hops: [validHaChain.hops[1]!, validHaChain.hops[0]!],
    };
    const afterRes = analyzeChainDraft(haAfterXray, {
      nodes: allNodes,
      gateways: allGateways,
    });
    expect(afterRes.valid).toBe(false);
    expect(afterRes.hopRoles).toEqual(['client_termination', 'egress']);
    expect(afterRes.issues.some((i) => i.message.includes('cannot be the egress/last hop'))).toBe(true);
    expect(afterRes.issues.some((i) => i.message.includes('cannot follow terminating hop'))).toBe(true);

    const haBeforeGw: ChainDraft = {
      name: 'ha-before-gw',
      label: '',
      entryPort: 443,
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'gateway',
          nodeId: null,
          gatewayId: gw2.id,
          transitFamily: 'auto',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h2',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    };
    const gwRes = analyzeChainDraft(haBeforeGw, { nodes: allNodes, gateways: allGateways });
    expect(gwRes.valid).toBe(false);
    expect(
      gwRes.issues.some((i) => i.message.includes('Gateway hop cannot immediately follow an HAProxy node')),
    ).toBe(true);

    const haproxyUnused = makeNode({
      id: 6,
      name: 'edge-us-06',
      core_type: 'haproxy',
    });
    const lastHopOptions = getHopNodeOptions(1, validHaChain, [...allNodes, haproxyUnused]);
    const haOpt = lastHopOptions.find((o) => o.item.id === haproxyUnused.id);
    expect(haOpt?.disabled).toBe(true);
    expect(haOpt?.reason).toContain('HAProxy cannot be last hop');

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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: haproxy1.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h2',
          kind: 'node',
          nodeId: xray3.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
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

    const singboxTerm = makeNode({ id: 7, name: 'sb-term-07', core_type: 'singbox' });
    const haAfterSingboxDraft: ChainDraft = {
      ...validHaChain,
      hops: [
        { ...validHaChain.hops[0]!, nodeId: singboxTerm.id },
        { ...validHaChain.hops[1]!, nodeId: haproxy1.id },
        {
          clientKey: 'h2',
          kind: 'node',
          nodeId: xray3.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    };
    const haAfterSingboxOpt = getHopNodeOptions(1, haAfterSingboxDraft, [...allNodes, singboxTerm]).find(
      (o) => o.item.id === haproxy1.id,
    );
    expect(haAfterSingboxOpt?.disabled).toBe(true);
    expect(haAfterSingboxOpt?.reason).toContain('HAProxy cannot follow terminating sing-box Hop 0');
  });

  it('enforces HAProxy shared (nodeId, port) SNI uniqueness and sni_routing_mode=off conflict', () => {
    const existingChain: Schemas['ChainDTO'] = {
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
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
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
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: 'uuid-1',
        },
      ],
    };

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
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xrayBehindMuxImplicit.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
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
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: 'should-be-omitted-on-hop-0',
        },
        {
          clientKey: 'h1',
          kind: 'gateway',
          nodeId: null,
          gatewayId: gw2.id,
          transitFamily: 'auto',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h2',
          kind: 'node',
          nodeId: xray3.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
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
    });
    expect('gateway_id' in createPayload.hops[0]!).toBe(false);
    expect('transit_family' in createPayload.hops[0]!).toBe(false);
    expect('transit_uuid' in createPayload.hops[0]!).toBe(false);

    expect(createPayload.hops[1]).toEqual({
      hop_order: 1,
      kind: 'gateway',
      gateway_id: gw2.id,
      transit_family: 'auto',
    });
    expect('node_id' in createPayload.hops[1]!).toBe(false);
    expect('transit_uuid' in createPayload.hops[1]!).toBe(false);

    expect(createPayload.hops[2]).toEqual({
      hop_order: 2,
      kind: 'node',
      node_id: xray3.id,
      transit_family: 'ipv4',
    });

    // Even if hop 0 in draft carries a non-empty transitFamily (e.g. after dragging hop 1 to index 0),
    // both create and patch payloads omit transit_family on hop_order 0 while preserving it on hop_order >= 1.
    const reorderedDraft: ChainDraft = {
      ...draft,
      hops: [
        { ...draft.hops[0]!, transitFamily: 'ipv6_prefer' },
        { ...draft.hops[2]!, transitFamily: 'ipv6_prefer' },
      ],
    };
    const reorderedCreate = buildCreateChainPayload(reorderedDraft);
    expect('transit_family' in reorderedCreate.hops[0]!).toBe(false);
    expect(reorderedCreate.hops[1]?.transit_family).toBe('ipv6_prefer');

    const existingGatewayChain: Schemas['ChainDTO'] = {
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
    expect('transit_family' in patchPayload.hops![0]!).toBe(false);
    expect(patchPayload.hops![1]?.transit_family).toBe('auto');
    expect(patchPayload.hops![2]?.transit_family).toBe('ipv4');

    const reorderedPatch = buildPatchChainPayload(reorderedDraft, existingGatewayChain);
    expect('transit_family' in reorderedPatch.hops![0]!).toBe(false);
    expect(reorderedPatch.hops![1]?.transit_family).toBe('ipv6_prefer');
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
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'gateway',
          nodeId: null,
          gatewayId: gw1.id,
          transitFamily: 'auto',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    };
    const dupHopOpts = getHopGatewayOptions(1, dupHopGwDraft, allGateways);
    const gw1DupOpt = dupHopOpts.find((o) => o.item.id === gw1.id);
    expect(gw1DupOpt?.disabled).toBe(true);
    expect(gw1DupOpt?.reason).toBe('Already used at Hop 2');
  });

  it('filters resource catalog nodes and gateways and flags invalid drag targets', () => {
    expect(filterCatalogNodes(allNodes, 'core', 'all').map((n) => n.id)).toEqual([xray2.id]);
    expect(filterCatalogNodes(allNodes, '', 'online').some((n) => n.id === disabledNode4.id)).toBe(false);
    expect(filterCatalogNodes(allNodes, '', 'wg0').some((n) => n.id === ipv4OnlyNode5.id)).toBe(false);

    expect(filterCatalogGateways(allGateways, 'transit', 'all').map((g) => g.id)).toEqual([gw2.id]);
    expect(filterCatalogGateways(allGateways, '', 'online').map((g) => g.id)).toEqual([gw1.id]);

    const nodesById = new Map(allNodes.map((n) => [n.id, n]));
    const draft = createEmptyDraft([xray2], 1);
    expect(
      isDropInvalidForIndex({ source: 'palette', kind: 'gateway', id: gw1.id }, 0, draft, nodesById),
    ).toBe(true);
    expect(
      isDropInvalidForIndex({ source: 'palette', kind: 'node', id: haproxy1.id }, 0, draft, nodesById),
    ).toBe(false);
  });

  it('validates ipv6_prefer and ipv4_prefer requiring dual-stack IPv4+IPv6 on source and target nodes', () => {
    const validPreferDraft: ChainDraft = {
      name: 'prefer-dual-stack',
      label: 'Prefer V6',
      entryPort: 443,
      clientInboundTag: '',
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
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv6_prefer',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    };
    const validRes = analyzeChainDraft(validPreferDraft, { nodes: allNodes, gateways: allGateways });
    expect(validRes.valid).toBe(true);

    const missingTargetV6: ChainDraft = {
      ...validPreferDraft,
      hops: [
        validPreferDraft.hops[0]!,
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: ipv4OnlyNode5.id,
          gatewayId: null,
          transitFamily: 'ipv6_prefer',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    };
    const badTarget = analyzeChainDraft(missingTargetV6, { nodes: allNodes, gateways: allGateways });
    expect(badTarget.valid).toBe(false);
    expect(badTarget.issues.some((i) => i.message.includes('ipv6_prefer transit requires public_ipv6'))).toBe(
      true,
    );

    const missingSourceV6: ChainDraft = {
      ...validPreferDraft,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: ipv4OnlyNode5.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xray2.id,
          gatewayId: null,
          transitFamily: 'ipv4_prefer',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    };
    const badSource = analyzeChainDraft(missingSourceV6, { nodes: allNodes, gateways: allGateways });
    expect(badSource.valid).toBe(false);
    expect(
      badSource.issues.some((i) => i.message.includes('ipv4_prefer transit also requires public_ipv6')),
    ).toBe(true);
  });

  it('allows entryPort 0, 443, and custom non-direct ports on behind_sni_mux Xray entry node, while rejecting direct_port collision', () => {
    const muxNode = {
      ...xray2,
      id: 99,
      name: 'xray-mux',
      behind_sni_mux: true,
      exit_sni_mux: true,
      direct_port: 8443,
    };
    const makeDraft = (entryPort: number): ChainDraft => ({
      name: `mux-port-${entryPort}`,
      label: 'Mux Entry',
      entryPort,
      clientInboundTag: '',
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: muxNode.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    });

    for (const okPort of [0, 443, 4443]) {
      const res = analyzeChainDraft(makeDraft(okPort), { nodes: [muxNode], gateways: allGateways });
      expect(res.valid, `expected port ${okPort} to be valid`).toBe(true);
    }

    const collide = analyzeChainDraft(makeDraft(8443), { nodes: [muxNode], gateways: allGateways });
    expect(collide.valid).toBe(false);
    expect(
      collide.issues.some(
        (i) => i.field === 'entryPort' && i.message.includes('collides with direct_port (8443)'),
      ),
    ).toBe(true);

    const plainNode = { ...muxNode, behind_sni_mux: false, exit_sni_mux: false };
    const plainOk = analyzeChainDraft(makeDraft(8443), { nodes: [plainNode], gateways: allGateways });
    expect(plainOk.valid).toBe(true);
  });

  it('rejects core_type="none" nodes in hop options, createEmptyDraft, and analyzeChainDraft', () => {
    const unconfigured = makeNode({
      id: 77,
      name: 'agent-none-77',
      core_type: 'none',
      core_configured: false,
      core_running: false,
    });
    const draftEmpty = createEmptyDraft([unconfigured], 1);
    expect(draftEmpty.hops[0]?.nodeId).toBeNull();

    const opts = getHopNodeOptions(0, draftEmpty, [unconfigured, xray2]);
    const noneOpt = opts.find((o) => o.item.id === 77);
    expect(noneOpt?.disabled).toBe(true);
    expect(noneOpt?.reason).toMatch(/Configure a core on this node first/i);
    expect(opts.find((o) => o.item.id === xray2.id)?.disabled).toBe(false);

    const invalidDraft: ChainDraft = {
      name: 'uses-none-node',
      label: 'Invalid None',
      entryPort: 0,
      clientInboundTag: '',
      egressMode: 'direct',
      gatewayId: null,
      enabled: true,
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: unconfigured.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    };
    const res = analyzeChainDraft(invalidDraft, { nodes: [unconfigured], gateways: allGateways });
    expect(res.valid).toBe(false);
    expect(res.terminatingHopIdx).toBe(-1);
    expect(res.issues.some((i) => i.message.includes('Configure a core on this node first'))).toBe(true);
  });
});
