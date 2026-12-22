import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import { MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import {
  type ChainDraft,
  buildCreateChainPayload,
  buildPatchChainPayload,
  draftFromChain,
  isDraftDirty,
} from '../model/chainDraft';
import { analyzeChainDraft } from '../model/graphValidation';
import { resolveHopDisplayPort } from '../model/chainEntryPort';
import {
  autoSelectCompatibleTransitInbounds,
  findFirstCompatibleTransitInboundTag,
  getNodeTransitInbounds,
  resolveEffectiveNodeTransitInbound,
  resolveNodeTransitInbound,
  sanitizeHopTransitInboundTags,
  selectBestCompatibleTransitInbound,
} from '../model/transitInboundValidation';

const singboxEntry: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  id: 101,
  name: 'sb-entry-01',
  core_type: 'singbox',
  public_ipv4: '198.51.100.11',
  public_ipv6: '2001:db8::11',
  wg_ip: '10.250.0.11',
  core_config: {
    transit_port: 8444,
    transit_transport: 'vision',
  },
  transit_inbounds: undefined,
};

const xrayPrimaryXhttpOnly: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  id: 102,
  name: 'xray-exit-xhttp',
  core_type: 'xray',
  public_ipv4: '198.51.100.12',
  public_ipv6: '2001:db8::12',
  wg_ip: '10.250.0.12',
  transit_port: 8444,
  transit_transport: 'xhttp',
  core_config: {
    transit_transport: 'xhttp',
    transit_port: 8444,
  },
  transit_inbounds: undefined,
};

const xrayMultiTransit: Schemas['NodeDTO'] = {
  ...xrayPrimaryXhttpOnly,
  id: 103,
  name: 'xray-exit-multi',
  transit_inbounds: [
    {
      tag: '',
      is_default: true,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: 'xhttp',
      security_mode: 'reality',
      listen_port: 8444,
      listen_scope: 'public',
      published_port: 8444,
      sni: 'exit.example.com',
      wire_tag_prefix: 'transit',
    },
    {
      tag: 'sb-off',
      is_default: false,
      enabled: false,
      protocol: 'vless',
      network: 'tcp',
      transport: 'vision',
      security_mode: 'reality',
      listen_port: 8445,
      listen_scope: 'public',
      published_port: 8445,
      sni: 'off.example.com',
      wire_tag_prefix: 'transit-sb-off',
    },
    {
      tag: 'sb-grpc',
      label: 'Singbox gRPC',
      is_default: false,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: 'grpc',
      security_mode: 'tls',
      listen_port: 8446,
      listen_scope: 'public',
      published_port: 8446,
      sni: 'grpc.example.com',
      wire_tag_prefix: 'transit-sb-grpc',
    },
  ],
};

function makeDraft(overrides: Partial<ChainDraft> = {}): ChainDraft {
  return {
    name: 'sb-to-xray',
    label: 'SB to Xray',
    entryPort: 0,
    clientInboundTag: '',
    egressMode: 'direct',
    gatewayId: null,
    enabled: true,
    hops: [
      {
        clientKey: 'h0',
        kind: 'node',
        nodeId: singboxEntry.id,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitInboundTag: '',
        fallbackTransitInboundTag: '',
        transitUuid: '',
      },
      {
        clientKey: 'h1',
        kind: 'node',
        nodeId: xrayPrimaryXhttpOnly.id,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitInboundTag: '',
        fallbackTransitInboundTag: '',
        transitUuid: '',
      },
    ],
    ...overrides,
  };
}

describe('transitInboundValidation & cross-core chain graph validation', () => {
  it('flags sing-box -> Xray (primary xhttp) as invalid with an actionable hint', () => {
    const analysis = analyzeChainDraft(makeDraft(), {
      nodes: [singboxEntry, xrayPrimaryXhttpOnly],
      gateways: MOCK_GATEWAYS,
      editingChainId: null,
    });

    expect(analysis.valid).toBe(false);
    const err = analysis.issues.find((i) => i.severity === 'error');
    expect(err).toBeDefined();
    expect(err?.message).toMatch(/xhttp/i);
    expect(err?.message).toMatch(/vision|ws|grpc/i);
    expect(err?.message).toMatch(/wg0/i);
  });

  it('accepts sing-box -> Xray when hop selects an enabled compatible named transit inbound', () => {
    const draft = makeDraft({
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: singboxEntry.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xrayMultiTransit.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: 'sb-grpc',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    });
    const analysis = analyzeChainDraft(draft, {
      nodes: [singboxEntry, xrayMultiTransit],
      gateways: MOCK_GATEWAYS,
      editingChainId: null,
    });

    expect(analysis.valid).toBe(true);
    expect(analysis.issues.filter((i) => i.severity === 'error')).toHaveLength(0);
  });

  it('auto-selects the first enabled compatible transit inbound for sing-box -> Xray(xhttp)', () => {
    expect(findFirstCompatibleTransitInboundTag(singboxEntry, xrayPrimaryXhttpOnly)).toBeNull();
    expect(findFirstCompatibleTransitInboundTag(singboxEntry, xrayMultiTransit)).toBe('sb-grpc');
    // Xray -> Xray keeps primary (returns null).
    expect(findFirstCompatibleTransitInboundTag(xrayPrimaryXhttpOnly, xrayMultiTransit)).toBeNull();
  });

  it('rejects unknown, disabled, hop0, wg0, and gateway transit_inbound_tag values', () => {
    const baseOpts = {
      nodes: [singboxEntry, xrayMultiTransit],
      gateways: MOCK_GATEWAYS,
      editingChainId: null,
    };

    const unknown = analyzeChainDraft(
      makeDraft({
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: singboxEntry.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: xrayMultiTransit.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: 'missing-inb',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      baseOpts,
    );
    expect(unknown.valid).toBe(false);
    expect(unknown.issues.some((i) => /missing-inb/i.test(i.message))).toBe(true);

    const disabled = analyzeChainDraft(
      makeDraft({
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: singboxEntry.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: xrayMultiTransit.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: 'sb-off',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      baseOpts,
    );
    expect(disabled.valid).toBe(false);
    expect(disabled.issues.some((i) => /disabled/i.test(i.message))).toBe(true);

    const onWg0 = analyzeChainDraft(
      makeDraft({
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: singboxEntry.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: xrayMultiTransit.id,
            gatewayId: null,
            transitFamily: 'wg0',
            transitInboundTag: 'sb-grpc',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      baseOpts,
    );
    expect(onWg0.valid).toBe(false);
    expect(onWg0.issues.some((i) => /wg0/i.test(i.message))).toBe(true);

    const onHop0 = analyzeChainDraft(
      makeDraft({
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: xrayMultiTransit.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: 'sb-grpc',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      baseOpts,
    );
    expect(onHop0.valid).toBe(false);
    expect(onHop0.issues.some((i) => /entry hop/i.test(i.message))).toBe(true);
  });

  it('synthesizes primary descriptor when NodeDTO.transit_inbounds is absent and round-trips draft payload', () => {
    const list = getNodeTransitInbounds(xrayPrimaryXhttpOnly);
    expect(list).toHaveLength(1);
    expect(resolveNodeTransitInbound(xrayPrimaryXhttpOnly, '')?.transport).toBe('xhttp');

    const chain = {
      id: 9,
      name: 'sb-grpc-chain',
      label: 'SB gRPC',
      entry_port: 0,
      client_inbound_tag: '',
      egress_mode: 'direct' as const,
      gateway_id: null,
      enabled: true,
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: 'node' as const,
          node_id: singboxEntry.id,
          node_name: singboxEntry.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4' as const,
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
        {
          id: 2,
          hop_order: 1,
          kind: 'node' as const,
          node_id: xrayMultiTransit.id,
          node_name: xrayMultiTransit.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4' as const,
          transit_inbound_tag: 'sb-grpc',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
      ],
    };
    const draft = draftFromChain(chain);
    expect(draft.hops[1]?.transitInboundTag).toBe('sb-grpc');
    expect(isDraftDirty(draft, draft)).toBe(false);

    const edited: ChainDraft = {
      ...draft,
      hops: [draft.hops[0]!, { ...draft.hops[1]!, transitInboundTag: '' }],
    };
    expect(isDraftDirty(edited, draft)).toBe(true);

    const payload = buildCreateChainPayload(draft);
    expect(payload.hops[1]?.transit_inbound_tag).toBe('sb-grpc');
  });

  it('rejects non-empty transit_inbound_tag on the terminating hop behind an HAProxy entry node', () => {
    const haEntry: Schemas['NodeDTO'] = {
      ...MOCK_NODES[1]!,
      id: 109,
      name: 'ha-entry-01',
      core_type: 'haproxy',
      public_ipv4: '198.51.100.19',
      wg_ip: '10.250.0.19',
      core_config: { default_listen_port: 443, sni_routing_mode: 'auto', send_proxy_v2: false },
    };
    const analysis = analyzeChainDraft(
      makeDraft({
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: haEntry.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: xrayMultiTransit.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: 'sb-grpc',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      {
        nodes: [haEntry, xrayMultiTransit],
        gateways: MOCK_GATEWAYS,
        editingChainId: null,
      },
    );
    expect(analysis.valid).toBe(false);
    expect(analysis.issues.some((i) => i.hopIndex === 1 && /client termination/i.test(i.message))).toBe(true);
  });

  it('clears stale transitInboundTag when a hop becomes hop 0 or moves into the terminating position', () => {
    const haEntry: Schemas['NodeDTO'] = {
      ...MOCK_NODES[1]!,
      id: 110,
      name: 'ha-entry-02',
      core_type: 'haproxy',
      public_ipv4: '198.51.100.20',
      wg_ip: '10.250.0.20',
      core_config: { default_listen_port: 443, sni_routing_mode: 'auto', send_proxy_v2: false },
    };
    const nodesById = new Map<number, Schemas['NodeDTO']>([
      [singboxEntry.id, singboxEntry],
      [xrayMultiTransit.id, xrayMultiTransit],
      [xrayPrimaryXhttpOnly.id, xrayPrimaryXhttpOnly],
      [haEntry.id, haEntry],
    ]);

    // Deleting hop 0 shifts the previously named hop to index 0; its tag must clear while hop 1 stays intact.
    const afterDeleteHop0 = sanitizeHopTransitInboundTags(
      [
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xrayMultiTransit.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: 'sb-grpc',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h2',
          kind: 'node',
          nodeId: xrayPrimaryXhttpOnly.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: 'alt-in',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
      nodesById,
    );
    expect(afterDeleteHop0[0]?.transitInboundTag).toBe('');
    expect(afterDeleteHop0[1]?.transitInboundTag).toBe('alt-in');

    // Selecting/inserting HAProxy at hop 0 makes hop 1 the terminating hop; its tag must clear while hop 2 stays intact.
    const afterHAProxyAtHop0 = sanitizeHopTransitInboundTags(
      [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: haEntry.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: xrayMultiTransit.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: 'sb-grpc',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h2',
          kind: 'node',
          nodeId: xrayMultiTransit.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: 'sb-grpc',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
      nodesById,
    );
    expect(afterHAProxyAtHop0[1]?.transitInboundTag).toBe('');
    expect(afterHAProxyAtHop0[2]?.transitInboundTag).toBe('sb-grpc');
  });

  it('auto-selects compatible transit inbound on reverse assembly order without overriding explicit Primary', () => {
    const haEntry: Schemas['NodeDTO'] = {
      ...MOCK_NODES[1]!,
      id: 111,
      name: 'ha-entry-03',
      core_type: 'haproxy',
      public_ipv4: '198.51.100.21',
      wg_ip: '10.250.0.21',
      core_config: { default_listen_port: 443, sni_routing_mode: 'auto', send_proxy_v2: false },
    };
    const nodesById = new Map<number, Schemas['NodeDTO']>([
      [singboxEntry.id, singboxEntry],
      [xrayMultiTransit.id, xrayMultiTransit],
      [xrayPrimaryXhttpOnly.id, xrayPrimaryXhttpOnly],
      [haEntry.id, haEntry],
    ]);

    const hXray = {
      clientKey: 'h-xray',
      kind: 'node' as const,
      nodeId: xrayMultiTransit.id,
      gatewayId: null,
      transitFamily: 'ipv4' as const,
      transitInboundTag: '',
      fallbackTransitInboundTag: '',
      transitUuid: '',
    };
    const hSb = {
      clientKey: 'h-sb',
      kind: 'node' as const,
      nodeId: singboxEntry.id,
      gatewayId: null,
      transitFamily: 'ipv4' as const,
      transitInboundTag: '',
      fallbackTransitInboundTag: '',
      transitUuid: '',
    };

    // 1. Reorder [xray, singbox] -> [singbox, xray]
    const reordered = autoSelectCompatibleTransitInbounds([hXray, hSb], [hSb, hXray], nodesById);
    expect(reordered.hops[1]?.transitInboundTag).toBe('sb-grpc');
    expect(reordered.autoSelected).toEqual([{ hopIndex: 1, tag: 'sb-grpc', transport: 'grpc' }]);

    // 2. Replace Hop 0 (haproxy -> singbox) when Hop 1 is already xray(xhttp)
    const hHa = { ...hSb, clientKey: 'h-ha', nodeId: haEntry.id };
    const hop0Replaced = autoSelectCompatibleTransitInbounds([hHa, hXray], [hSb, hXray], nodesById);
    expect(hop0Replaced.hops[1]?.transitInboundTag).toBe('sb-grpc');
    expect(hop0Replaced.autoSelected).toHaveLength(1);

    // 3. Insert singbox at index 0 before [xray]
    const insertedBefore = autoSelectCompatibleTransitInbounds([hXray], [hSb, hXray], nodesById);
    expect(insertedBefore.hops[1]?.transitInboundTag).toBe('sb-grpc');
    expect(insertedBefore.autoSelected).toHaveLength(1);

    // 4. Delete intermediate xray hop in [singbox, xrayMid, xrayMulti]
    const hMid = { ...hXray, clientKey: 'h-mid', nodeId: xrayPrimaryXhttpOnly.id };
    const deletedMid = autoSelectCompatibleTransitInbounds([hSb, hMid, hXray], [hSb, hXray], nodesById);
    expect(deletedMid.hops[1]?.transitInboundTag).toBe('sb-grpc');

    // 5. Switch Hop 1 transitFamily from wg0 to ipv4 / ipv6 / ipv6_prefer
    for (const nextFamily of ['ipv4', 'ipv6', 'ipv6_prefer'] as const) {
      const wg0Edge = [hSb, { ...hXray, transitFamily: 'wg0' as const }];
      const nextEdge = [hSb, { ...hXray, transitFamily: nextFamily }];
      const res = autoSelectCompatibleTransitInbounds(wg0Edge, nextEdge, nodesById);
      expect(res.hops[1]?.transitInboundTag).toBe('sb-grpc');
      expect(res.autoSelected).toEqual([{ hopIndex: 1, tag: 'sb-grpc', transport: 'grpc' }]);
    }

    // 6. Explicit user switch back to Primary ('') on the same singbox -> xray non-wg0 edge is preserved
    const prevSelected = [hSb, { ...hXray, transitInboundTag: 'sb-grpc' }];
    const userChosePrimary = [hSb, { ...hXray, transitInboundTag: '' }];
    const preserved = autoSelectCompatibleTransitInbounds(prevSelected, userChosePrimary, nodesById);
    expect(preserved.hops[1]?.transitInboundTag).toBe('');
    expect(preserved.autoSelected).toHaveLength(0);

    // 7. Changing ipv4 -> ipv6 while already explicitly on Primary keeps Primary
    const familyWhilePrimary = autoSelectCompatibleTransitInbounds(
      [hSb, { ...hXray, transitFamily: 'ipv4', transitInboundTag: '' }],
      [hSb, { ...hXray, transitFamily: 'ipv6', transitInboundTag: '' }],
      nodesById,
    );
    expect(familyWhilePrimary.hops[1]?.transitInboundTag).toBe('');
    expect(familyWhilePrimary.autoSelected).toHaveLength(0);
  });

  it('resolves auto mode in grpc -> ws -> vision priority with lexical tag tie-break and updates display port', () => {
    const xrayPriority: Schemas['NodeDTO'] = {
      ...xrayPrimaryXhttpOnly,
      id: 120,
      name: 'xray-exit-prio',
      transit_inbounds: [
        ...getNodeTransitInbounds(xrayPrimaryXhttpOnly),
        {
          tag: 'z-vision',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'vision',
          security_mode: 'reality',
          listen_port: 8445,
          listen_scope: 'public',
          published_port: 8445,
          wire_tag_prefix: 'transit-z-vision',
        },
        {
          tag: 'a-ws',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'ws',
          security_mode: 'reality',
          listen_port: 8446,
          listen_scope: 'public',
          published_port: 8446,
          wire_tag_prefix: 'transit-a-ws',
        },
        {
          tag: 'grpc-b',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'grpc',
          security_mode: 'reality',
          listen_port: 8447,
          listen_scope: 'public',
          published_port: 8447,
          wire_tag_prefix: 'transit-grpc-b',
        },
        {
          tag: 'grpc-a',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'grpc',
          security_mode: 'reality',
          listen_port: 8448,
          listen_scope: 'public',
          published_port: 8448,
          wire_tag_prefix: 'transit-grpc-a',
        },
      ],
    };

    expect(selectBestCompatibleTransitInbound(xrayPriority)?.tag).toBe('grpc-a');
    expect(findFirstCompatibleTransitInboundTag(singboxEntry, xrayPriority)).toBe('grpc-a');

    const effective = resolveEffectiveNodeTransitInbound({
      prevNode: singboxEntry,
      targetNode: xrayPriority,
      transitFamily: 'ipv4',
      tag: '',
    });
    expect(effective.isAutoMode).toBe(true);
    expect(effective.isAutoFallback).toBe(true);
    expect(effective.hasCompatibleTransit).toBe(true);
    expect(effective.descriptor?.tag).toBe('grpc-a');

    // Chain draft left in Auto mode (transitInboundTag = '') validates cleanly.
    const analysis = analyzeChainDraft(
      makeDraft({
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: singboxEntry.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: xrayPriority.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      {
        nodes: [singboxEntry, xrayPriority],
        gateways: MOCK_GATEWAYS,
        editingChainId: null,
      },
    );
    expect(analysis.valid).toBe(true);
    expect(
      resolveHopDisplayPort({
        node: xrayPriority,
        hopIndex: 1,
        entryPort: 0,
        role: 'egress',
        prevNode: singboxEntry,
        transitFamily: 'ipv4',
        transitInboundTag: '',
      }),
    ).toEqual({ port: 8448, isDefault: false });

    // wg0 ignores auto fallback and keeps primary.
    const wg0Eff = resolveEffectiveNodeTransitInbound({
      prevNode: singboxEntry,
      targetNode: xrayPriority,
      transitFamily: 'wg0',
      tag: '',
    });
    expect(wg0Eff.isAutoFallback).toBe(false);
    expect(wg0Eff.descriptor?.is_default).toBe(true);

    // Primary compatible skips fallback even if grpc exists.
    const xrayPrimaryVision: Schemas['NodeDTO'] = {
      ...xrayPriority,
      transit_transport: 'vision',
      core_config: { transit_transport: 'vision', transit_port: 8444 },
      transit_inbounds: [
        {
          ...xrayPriority.transit_inbounds![0]!,
          transport: 'vision',
        },
        xrayPriority.transit_inbounds![3]!,
      ],
    };
    const primaryOkEff = resolveEffectiveNodeTransitInbound({
      prevNode: singboxEntry,
      targetNode: xrayPrimaryVision,
      transitFamily: 'ipv4',
      tag: '',
    });
    expect(primaryOkEff.isAutoFallback).toBe(false);
    expect(primaryOkEff.descriptor?.is_default).toBe(true);

    // Explicit incompatible tag stays fail-closed.
    const xrayAltXhttp: Schemas['NodeDTO'] = {
      ...xrayPrimaryXhttpOnly,
      id: 121,
      transit_inbounds: [
        ...getNodeTransitInbounds(xrayPrimaryXhttpOnly),
        {
          tag: 'alt-xhttp',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'xhttp',
          security_mode: 'reality',
          listen_port: 8449,
          listen_scope: 'public',
          published_port: 8449,
          wire_tag_prefix: 'transit-alt-xhttp',
        },
        xrayPriority.transit_inbounds![4]!,
      ],
    };
    const badExplicit = analyzeChainDraft(
      makeDraft({
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: singboxEntry.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: xrayAltXhttp.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: 'alt-xhttp',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
        ],
      }),
      {
        nodes: [singboxEntry, xrayAltXhttp],
        gateways: MOCK_GATEWAYS,
        editingChainId: null,
      },
    );
    expect(badExplicit.valid).toBe(false);
    expect(badExplicit.issues.some((i) => /alt-xhttp/i.test(i.message))).toBe(true);
  });

  it('validates, sanitizes, and round-trips fallbackTransitInboundTag across all constraints', () => {
    const xrayEntry: Schemas['NodeDTO'] = {
      ...MOCK_NODES[0]!,
      id: 201,
      name: 'xray-entry-fb',
      core_type: 'xray',
      public_ipv4: '198.51.100.21',
      public_ipv6: '2001:db8::21',
      wg_ip: '10.250.0.21',
      transit_port: 8444,
      transit_transport: 'xhttp',
      core_config: { transit_port: 8444, transit_transport: 'xhttp' },
      transit_inbounds: undefined,
    };
    const xrayExitWithBackup: Schemas['NodeDTO'] = {
      ...xrayPrimaryXhttpOnly,
      id: 202,
      name: 'xray-exit-fb',
      public_domain: 'exit-fb.example.com',
      transit_inbounds: [
        ...getNodeTransitInbounds(xrayPrimaryXhttpOnly),
        {
          tag: 'ws-cdn',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'ws',
          security_mode: 'none',
          cdn_host: 'cdn.example.com',
          cdn_port: 443,
          listen_port: 8445,
          listen_scope: 'public',
          published_port: 443,
          wire_tag_prefix: 'transit-ws-cdn',
        },
        {
          tag: 'sb-grpc',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'grpc',
          security_mode: 'reality',
          listen_port: 8446,
          listen_scope: 'public',
          published_port: 8446,
          wire_tag_prefix: 'transit-sb-grpc',
        },
        {
          tag: 'ws-off',
          is_default: false,
          enabled: false,
          protocol: 'vless',
          network: 'tcp',
          transport: 'ws',
          security_mode: 'none',
          cdn_host: 'off.example.com',
          cdn_port: 443,
          listen_port: 8447,
          listen_scope: 'public',
          published_port: 443,
          wire_tag_prefix: 'transit-ws-off',
        },
        {
          tag: 'ws-no-host',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'ws',
          security_mode: 'none',
          listen_port: 8448,
          listen_scope: 'public',
          published_port: 8448,
          wire_tag_prefix: 'transit-ws-no-host',
        },
        {
          tag: 'alt-xhttp',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'xhttp',
          security_mode: 'reality',
          listen_port: 8449,
          listen_scope: 'public',
          published_port: 8449,
          wire_tag_prefix: 'transit-alt-xhttp',
        },
      ],
    };
    const xrayNoDomain: Schemas['NodeDTO'] = {
      ...xrayExitWithBackup,
      id: 203,
      name: 'xray-no-domain',
      public_domain: '',
    };

    const twoHop = (
      entry: Schemas['NodeDTO'],
      exit: Schemas['NodeDTO'],
      overrides: Partial<ChainDraft['hops'][number]> = {},
    ): ChainDraft =>
      makeDraft({
        hops: [
          {
            clientKey: 'h0',
            kind: 'node',
            nodeId: entry.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            fallbackTransitInboundTag: '',
            transitUuid: '',
          },
          {
            clientKey: 'h1',
            kind: 'node',
            nodeId: exit.id,
            gatewayId: null,
            transitFamily: 'ipv4',
            transitInboundTag: '',
            fallbackTransitInboundTag: 'ws-cdn',
            transitUuid: '',
            ...overrides,
          },
        ],
      });

    // Valid Xray -> Xray with Auto primary (xhttp) and ws-cdn backup.
    expect(
      analyzeChainDraft(twoHop(xrayEntry, xrayExitWithBackup), {
        nodes: [xrayEntry, xrayExitWithBackup],
        gateways: MOCK_GATEWAYS,
        editingChainId: null,
      }).valid,
    ).toBe(true);

    // Valid sing-box -> Xray with Auto primary (picks sb-grpc) and ws-cdn backup.
    expect(
      analyzeChainDraft(twoHop(singboxEntry, xrayExitWithBackup), {
        nodes: [singboxEntry, xrayExitWithBackup],
        gateways: MOCK_GATEWAYS,
        editingChainId: null,
      }).valid,
    ).toBe(true);

    // Rejects explicit primary == fallback.
    const sameExplicit = analyzeChainDraft(
      twoHop(xrayEntry, xrayExitWithBackup, {
        transitInboundTag: 'ws-cdn',
        fallbackTransitInboundTag: 'ws-cdn',
      }),
      { nodes: [xrayEntry, xrayExitWithBackup], gateways: MOCK_GATEWAYS, editingChainId: null },
    );
    expect(sameExplicit.valid).toBe(false);
    expect(sameExplicit.issues.some((i) => /must differ/i.test(i.message))).toBe(true);

    // Rejects auto-resolved primary == fallback on sing-box -> Xray (auto picks sb-grpc).
    const sameAuto = analyzeChainDraft(
      twoHop(singboxEntry, xrayExitWithBackup, {
        transitInboundTag: '',
        fallbackTransitInboundTag: 'sb-grpc',
      }),
      { nodes: [singboxEntry, xrayExitWithBackup], gateways: MOCK_GATEWAYS, editingChainId: null },
    );
    expect(sameAuto.valid).toBe(false);
    expect(sameAuto.issues.some((i) => /must differ/i.test(i.message))).toBe(true);

    // Rejects unknown, disabled, missing endpoint host, and incompatible sing-box -> Xray fallback.
    for (const [entry, exit, ov, pattern] of [
      [xrayEntry, xrayExitWithBackup, { fallbackTransitInboundTag: 'no-such' }, /does not exist/i],
      [xrayEntry, xrayExitWithBackup, { fallbackTransitInboundTag: 'ws-off' }, /disabled/i],
      [xrayEntry, xrayNoDomain, { fallbackTransitInboundTag: 'ws-no-host' }, /public_domain/i],
      [singboxEntry, xrayExitWithBackup, { fallbackTransitInboundTag: 'alt-xhttp' }, /alt-xhttp/i],
      [xrayEntry, xrayExitWithBackup, { transitFamily: 'wg0', fallbackTransitInboundTag: 'ws-cdn' }, /wg0/i],
    ] as const) {
      const res = analyzeChainDraft(twoHop(entry, exit, ov), {
        nodes: [entry, exit],
        gateways: MOCK_GATEWAYS,
        editingChainId: null,
      });
      expect(res.valid).toBe(false);
      expect(res.issues.some((i) => pattern.test(i.message))).toBe(true);
    }

    // Rejects fallback on hop 0.
    const hop0Draft = makeDraft({
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: xrayEntry.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: 'ws-cdn',
          transitUuid: '',
        },
      ],
    });
    const hop0Res = analyzeChainDraft(hop0Draft, {
      nodes: [xrayEntry],
      gateways: MOCK_GATEWAYS,
      editingChainId: null,
    });
    expect(hop0Res.valid).toBe(false);
    expect(hop0Res.issues.some((i) => /entry hop/i.test(i.message))).toBe(true);

    // sanitizeHopTransitInboundTags clears fallback on hop 0 and wg0.
    const sanitized = sanitizeHopTransitInboundTags(
      [
        { ...hop0Draft.hops[0]!, fallbackTransitInboundTag: 'ws-cdn' },
        { ...twoHop(xrayEntry, xrayExitWithBackup).hops[1]!, transitFamily: 'wg0' },
      ],
      new Map([
        [xrayEntry.id, xrayEntry],
        [xrayExitWithBackup.id, xrayExitWithBackup],
      ]),
    );
    expect(sanitized[0]?.fallbackTransitInboundTag).toBe('');
    expect(sanitized[1]?.fallbackTransitInboundTag).toBe('');

    // draftFromChain / buildCreateChainPayload / buildPatchChainPayload / isDraftDirty round-trip.
    const initialChain = {
      id: 77,
      name: 'xray-fb-chain',
      label: 'Xray Backup',
      entry_port: 0,
      client_inbound_tag: '',
      egress_mode: 'direct' as const,
      gateway_id: null,
      enabled: true,
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
      hops: [
        {
          id: 1,
          hop_order: 0,
          kind: 'node' as const,
          node_id: xrayEntry.id,
          node_name: xrayEntry.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4' as const,
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: '',
          transit_uuid: '',
        },
        {
          id: 2,
          hop_order: 1,
          kind: 'node' as const,
          node_id: xrayExitWithBackup.id,
          node_name: xrayExitWithBackup.name,
          gateway_id: null,
          gateway_name: '',
          transit_family: 'ipv4' as const,
          transit_inbound_tag: '',
          fallback_transit_inbound_tag: 'ws-cdn',
          transit_uuid: '11111111-1111-4111-8111-111111111111',
        },
      ],
    };
    const persisted = draftFromChain(initialChain);
    expect(persisted.hops[1]?.fallbackTransitInboundTag).toBe('ws-cdn');
    expect(isDraftDirty(persisted, persisted)).toBe(false);
    const cleared: ChainDraft = {
      ...persisted,
      hops: [persisted.hops[0]!, { ...persisted.hops[1]!, fallbackTransitInboundTag: '' }],
    };
    expect(isDraftDirty(cleared, persisted)).toBe(true);
    expect(buildCreateChainPayload(persisted).hops[1]?.fallback_transit_inbound_tag).toBe('ws-cdn');
    expect(
      buildPatchChainPayload(cleared, initialChain).hops?.[1]?.fallback_transit_inbound_tag,
    ).toBeUndefined();
    expect(
      buildPatchChainPayload(persisted, {
        ...initialChain,
        hops: [initialChain.hops[0]!, { ...initialChain.hops[1]!, fallback_transit_inbound_tag: '' }],
      }).hops?.[1]?.fallback_transit_inbound_tag,
    ).toBe('ws-cdn');
  });

  it('allows anytls transit only on sing-box -> sing-box and never auto-selects it cross-core', () => {
    const sbExitAnytls: Schemas['NodeDTO'] = {
      ...singboxEntry,
      id: 301,
      name: 'sb-exit-anytls',
      public_ipv4: '198.51.100.31',
      transit_inbounds: [
        {
          tag: '',
          is_default: true,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'vision',
          security_mode: 'reality',
          listen_port: 8444,
          listen_scope: 'public',
          published_port: 8444,
          wire_tag_prefix: 'transit',
        },
        {
          tag: 'anytls-8445',
          is_default: false,
          enabled: true,
          protocol: 'anytls',
          network: 'tcp',
          transport: 'anytls',
          security_mode: 'tls',
          listen_port: 8445,
          listen_scope: 'public',
          published_port: 8445,
          sni: 'anytls.example.com',
          wire_tag_prefix: 'transit-anytls-8445',
        },
      ],
    };
    const sbExitOnlyAnytls: Schemas['NodeDTO'] = {
      ...sbExitAnytls,
      id: 302,
      name: 'sb-exit-only-anytls',
      transit_inbounds: [sbExitAnytls.transit_inbounds![1]!],
    };
    const xrEntry: Schemas['NodeDTO'] = {
      ...xrayPrimaryXhttpOnly,
      id: 303,
      name: 'xray-entry-anytls',
    };

    // sing-box -> sing-box allows primary and fallback anytls.
    const sbToSb = makeDraft({
      hops: [
        {
          clientKey: 'h0',
          kind: 'node',
          nodeId: singboxEntry.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: '',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
        {
          clientKey: 'h1',
          kind: 'node',
          nodeId: sbExitAnytls.id,
          gatewayId: null,
          transitFamily: 'ipv4',
          transitInboundTag: 'anytls-8445',
          fallbackTransitInboundTag: '',
          transitUuid: '',
        },
      ],
    });
    expect(
      analyzeChainDraft(sbToSb, {
        nodes: [singboxEntry, sbExitAnytls],
        gateways: MOCK_GATEWAYS,
        editingChainId: null,
      }).valid,
    ).toBe(true);

    const sbToSbFallback = makeDraft({
      hops: [
        sbToSb.hops[0]!,
        { ...sbToSb.hops[1]!, transitInboundTag: '', fallbackTransitInboundTag: 'anytls-8445' },
      ],
    });
    expect(
      analyzeChainDraft(sbToSbFallback, {
        nodes: [singboxEntry, sbExitAnytls],
        gateways: MOCK_GATEWAYS,
        editingChainId: null,
      }).valid,
    ).toBe(true);

    // xray -> sing-box rejects anytls for both primary and fallback.
    const xrPrimary = analyzeChainDraft(
      makeDraft({
        hops: [
          { ...sbToSb.hops[0]!, nodeId: xrEntry.id },
          { ...sbToSb.hops[1]!, transitInboundTag: 'anytls-8445' },
        ],
      }),
      { nodes: [xrEntry, sbExitAnytls], gateways: MOCK_GATEWAYS, editingChainId: null },
    );
    expect(xrPrimary.valid).toBe(false);
    expect(xrPrimary.issues.some((i) => /anytls/i.test(i.message))).toBe(true);

    const xrFallback = analyzeChainDraft(
      makeDraft({
        hops: [
          { ...sbToSb.hops[0]!, nodeId: xrEntry.id },
          { ...sbToSb.hops[1]!, transitInboundTag: '', fallbackTransitInboundTag: 'anytls-8445' },
        ],
      }),
      { nodes: [xrEntry, sbExitAnytls], gateways: MOCK_GATEWAYS, editingChainId: null },
    );
    expect(xrFallback.valid).toBe(false);
    expect(xrFallback.issues.some((i) => /anytls/i.test(i.message))).toBe(true);

    // Auto selection never picks anytls across cores.
    expect(selectBestCompatibleTransitInbound(sbExitOnlyAnytls)).toBeNull();
    expect(findFirstCompatibleTransitInboundTag(xrEntry, sbExitAnytls)).toBeNull();
    const xrToAnytlsOnly = analyzeChainDraft(
      makeDraft({
        hops: [
          { ...sbToSb.hops[0]!, nodeId: xrEntry.id },
          { ...sbToSb.hops[1]!, nodeId: sbExitOnlyAnytls.id, transitInboundTag: '' },
        ],
      }),
      { nodes: [xrEntry, sbExitOnlyAnytls], gateways: MOCK_GATEWAYS, editingChainId: null },
    );
    expect(xrToAnytlsOnly.valid).toBe(false);
  });
});
