import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import { translate, type TranslateFn } from '@/i18n';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import {
  createEmptyTransitInboundDraft,
  draftFromTransitInboundConfig,
  parseTransitInbounds,
  resolveTransitInboundEffectiveTlsCertSource,
  suggestNextTransitPort,
  transitInboundConfigFromDraft,
  writeTransitInbounds,
} from './transitInboundsModel';
import {
  countBoundChainsByTransitInboundTag,
  validateAllTransitInbounds,
  validateTransitInboundDraft,
} from './transitInboundsValidation';
import { hasNodeManagedAcmeTls } from './tlsCertsModel';

const t: TranslateFn = (key, vars) => translate('en', key, vars);

const XRAY_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  id: 21,
  core_type: 'xray',
  direct_port: 8443,
  transit_port: 8444,
  cover_tls_port: 9443,
  core_config: {
    client_transport: 'xhttp',
    transit_transport: 'xhttp',
    direct_port: 8443,
    transit_port: 8444,
    cover_tls_port: 9443,
    client_inbounds: [{ tag: 'cli-alt', port: 2443, transport: 'vision', enabled: true }],
  },
};

const SINGBOX_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  id: 22,
  core_type: 'singbox',
  transit_port: 8444,
  reality_mode: 'self_steal',
  cover_tls_port: 9443,
  core_config: {
    transit_port: 8444,
    client_inbounds: [
      {
        tag: 'sb-in',
        protocol: 'vless',
        port: 2053,
        security_mode: 'reality',
        cover_tls_port: 9447,
        enabled: true,
      },
    ],
  },
};

describe('transitInboundsModel & validation', () => {
  it('omits transit_inbounds key when writing an empty array', () => {
    const base = {
      transit_transport: 'xhttp',
      transit_inbounds: [{ tag: 'sb-vision', port: 8445, transport: 'vision' }],
    };
    const cleared = writeTransitInbounds(base, []);
    expect('transit_inbounds' in cleared).toBe(false);
    expect(parseTransitInbounds(cleared, 'xray')).toEqual([]);
  });

  it('rejects invalid, reserved exact, prefix, suffix, and duplicate transit inbound tags', () => {
    const coreConfig: Record<string, unknown> = {
      ...XRAY_NODE.core_config,
      transit_inbounds: [{ tag: 'sb-vision', port: 8445, transport: 'vision', enabled: true }],
    };
    const checkTag = (tag: string) =>
      validateTransitInboundDraft({
        draft: { ...createEmptyTransitInboundDraft(8446), tag },
        coreConfig,
        coreKind: 'xray',
        node: XRAY_NODE,
        t,
      }).tag;

    expect(checkTag('')).toMatch(/required/i);
    expect(checkTag('foo--bar')).toMatch(/1–32 chars/i);
    expect(checkTag('v4')).toMatch(/reserved/i);
    expect(checkTag('wg-tcp')).toMatch(/reserved/i);
    expect(checkTag('alt-v4')).toMatch(/reserved/i);
    expect(checkTag('alt-v6')).toMatch(/reserved/i);
    expect(checkTag('alt-wg')).toMatch(/reserved/i);
    expect(checkTag('alt-wg-tcp')).toMatch(/reserved/i);
    expect(checkTag('client-x')).toMatch(/reserved/i);
    expect(checkTag('transit2')).toMatch(/reserved/i);
    expect(checkTag('sb-vision')).toMatch(/already exists/i);
    expect(checkTag('sb-grpc')).toBeUndefined();
  });

  it('rejects port collisions across 10085, 9090 (singbox), primary transit, client, sibling, and cover ports', () => {
    const xrayCfg: Record<string, unknown> = {
      ...XRAY_NODE.core_config,
      transit_inbounds: [{ tag: 'sb-vision', port: 8445, transport: 'vision', enabled: true }],
    };
    const checkXrayPort = (port: string) =>
      validateTransitInboundDraft({
        draft: { ...createEmptyTransitInboundDraft(8446), tag: 'sb-grpc', port },
        coreConfig: xrayCfg,
        coreKind: 'xray',
        node: XRAY_NODE,
        t,
      }).port;

    expect(checkXrayPort('10085')).toMatch(/10085/);
    expect(checkXrayPort('8444')).toMatch(/primary transit/i);
    expect(checkXrayPort('2443')).toMatch(/client inbound/i);
    expect(checkXrayPort('8445')).toMatch(/another transit inbound/i);
    expect(checkXrayPort('9443')).toMatch(/cover/i);
    expect(checkXrayPort('8446')).toBeUndefined();

    const sbCfg: Record<string, unknown> = { ...SINGBOX_NODE.core_config };
    const sbErr = validateTransitInboundDraft({
      draft: { ...createEmptyTransitInboundDraft(9090), tag: 'sb-alt', port: '9090' },
      coreConfig: sbCfg,
      coreKind: 'singbox',
      node: SINGBOX_NODE,
      t,
    });
    expect(sbErr.port).toMatch(/9090/);

    // Explicit sing-box TCP client port, client cover_tls_port, and node cover_tls_port collisions.
    expect(
      validateTransitInboundDraft({
        draft: { ...createEmptyTransitInboundDraft(2053), tag: 'sb-c', port: '2053' },
        coreConfig: sbCfg,
        coreKind: 'singbox',
        node: SINGBOX_NODE,
        t,
      }).port,
    ).toMatch(/client inbound/i);
    expect(
      validateTransitInboundDraft({
        draft: { ...createEmptyTransitInboundDraft(9447), tag: 'sb-cov', port: '9447' },
        coreConfig: sbCfg,
        coreKind: 'singbox',
        node: SINGBOX_NODE,
        t,
      }).port,
    ).toMatch(/cover/i);
    expect(
      validateTransitInboundDraft({
        draft: { ...createEmptyTransitInboundDraft(9443), tag: 'sb-ncov', port: '9443' },
        coreConfig: sbCfg,
        coreKind: 'singbox',
        node: SINGBOX_NODE,
        t,
      }).port,
    ).toMatch(/cover/i);

    // Implicit :443 sing-box client inbound collision when client_inbounds is omitted.
    expect(
      validateTransitInboundDraft({
        draft: { ...createEmptyTransitInboundDraft(443), tag: 'sb-443', port: '443' },
        coreConfig: { transit_port: 8444 },
        coreKind: 'singbox',
        node: { ...SINGBOX_NODE, core_config: { transit_port: 8444 } },
        t,
      }).port,
    ).toMatch(/client inbound/i);

    // Draft coreConfig overrides stale node reality_mode / cover_tls_port.
    const externalDraftCfg: Record<string, unknown> = {
      ...SINGBOX_NODE.core_config,
      reality_mode: 'external',
      reality_dest: 'cdn.example.com:443',
      cover_tls_port: 0,
    };
    expect(
      validateTransitInboundDraft({
        draft: { ...createEmptyTransitInboundDraft(9443), tag: 'sb-ext-9443', port: '9443' },
        coreConfig: externalDraftCfg,
        coreKind: 'singbox',
        node: { ...SINGBOX_NODE, reality_mode: 'self_steal', cover_tls_port: 9443 },
        t,
      }).port,
    ).toBeUndefined();

    const freshNode: typeof SINGBOX_NODE = {
      ...SINGBOX_NODE,
      reality_mode: 'self_steal',
      cover_tls_port: 0,
      core_config: { transit_port: 8444, client_inbounds: [] },
    };
    const draftCoverCfg: Record<string, unknown> = {
      transit_port: 8444,
      reality_mode: 'self_steal',
      cover_tls_port: 8445,
      client_inbounds: [],
    };
    expect(
      validateTransitInboundDraft({
        draft: { ...createEmptyTransitInboundDraft(8445), tag: 'sb-cov-draft', port: '8445' },
        coreConfig: draftCoverCfg,
        coreKind: 'singbox',
        node: freshNode,
        t,
      }).port,
    ).toMatch(/cover/i);
    expect(suggestNextTransitPort(draftCoverCfg, 'singbox', freshNode)).not.toBe(8445);

    expect(suggestNextTransitPort(xrayCfg, 'xray', XRAY_NODE)).toBe(8446);
  });

  it('rejects none security combined with vision transport and counts bound chains by hop tag', () => {
    const err = validateTransitInboundDraft({
      draft: {
        ...createEmptyTransitInboundDraft(8446),
        tag: 'plain-vision',
        security_mode: 'none',
        transport: 'vision',
      },
      coreConfig: XRAY_NODE.core_config ?? {},
      coreKind: 'xray',
      node: XRAY_NODE,
      t,
    });
    expect(err.transport).toMatch(/loopback/i);

    const allErrs = validateAllTransitInbounds(
      {
        ...XRAY_NODE.core_config,
        transit_inbounds: [{ tag: 'bad-v4', port: 8446, transport: 'vision', security_mode: 'reality' }],
      },
      'xray',
      XRAY_NODE,
      t,
    );
    expect(allErrs).not.toBeNull();

    const chains: Schemas['ChainDTO'][] = [
      {
        id: 1,
        name: 'sb-to-xray-vision',
        label: 'SB Vision',
        entry_port: 0,
        client_inbound_tag: '',
        egress_mode: 'direct',
        gateway_id: null,
        enabled: true,
        created_at: '2026-12-01T00:00:00Z',
        updated_at: '2026-12-01T00:00:00Z',
        hops: [
          {
            id: 1,
            hop_order: 0,
            kind: 'node',
            node_id: 22,
            node_name: 'sb-entry',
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
            node_id: 21,
            node_name: 'xray-exit',
            gateway_id: null,
            gateway_name: '',
            transit_family: 'ipv4',
            transit_inbound_tag: 'sb-vision',
            fallback_transit_inbound_tag: '',
            transit_uuid: '',
          },
        ],
      },
    ];
    const counts = countBoundChainsByTransitInboundTag(21, chains);
    expect(counts.get('sb-vision')?.map((c) => c.name)).toEqual(['sb-to-xray-vision']);

    const fallbackChains: Schemas['ChainDTO'][] = [
      {
        ...chains[0]!,
        id: 2,
        name: 'xray-to-xray-backup',
        hops: [
          chains[0]!.hops[0]!,
          {
            ...chains[0]!.hops[1]!,
            transit_inbound_tag: '',
            fallback_transit_inbound_tag: 'ws-cdn',
          },
        ],
      },
      {
        ...chains[0]!,
        id: 3,
        name: 'xray-dup-tag',
        hops: [
          chains[0]!.hops[0]!,
          {
            ...chains[0]!.hops[1]!,
            transit_inbound_tag: 'ws-cdn',
            fallback_transit_inbound_tag: 'ws-cdn',
          },
        ],
      },
    ];
    const fbCounts = countBoundChainsByTransitInboundTag(21, fallbackChains);
    expect(fbCounts.get('ws-cdn')?.map((c) => c.name)).toEqual(['xray-to-xray-backup', 'xray-dup-tag']);
  });

  it('detects Managed ACME TLS on named transit_inbounds in hasNodeManagedAcmeTls', () => {
    const plainNode: Schemas['NodeDTO'] = {
      ...XRAY_NODE,
      client_inbounds: [],
      transit_inbounds: [],
      core_config: {
        security_mode: 'reality',
        transit_security_mode: 'reality',
        transit_inbounds: [
          {
            tag: 'sb-grpc',
            port: 8446,
            transport: 'grpc',
            security_mode: 'tls',
            tls_cert_source: 'managed_acme',
            tls_sni: 'grpc-tr.example.com',
          },
        ],
      },
    };
    expect(hasNodeManagedAcmeTls(plainNode)).toBe(true);

    const inheritedNode: Schemas['NodeDTO'] = {
      ...XRAY_NODE,
      client_inbounds: [],
      transit_inbounds: [],
      core_config: {
        security_mode: 'reality',
        transit_security_mode: 'reality',
        transit_tls_cert_source: 'managed_acme',
        transit_inbounds: [{ tag: 'sb-ws', port: 8447, transport: 'ws', security_mode: 'tls' }],
      },
    };
    expect(hasNodeManagedAcmeTls(inheritedNode)).toBe(true);

    const projectedNode: Schemas['NodeDTO'] = {
      ...XRAY_NODE,
      client_inbounds: [],
      core_config: { security_mode: 'reality', transit_security_mode: 'reality' },
      transit_inbounds: [
        {
          tag: 'sb-grpc',
          is_default: false,
          enabled: true,
          protocol: 'vless',
          network: 'tcp',
          transport: 'grpc',
          security_mode: 'tls',
          tls_cert_source: 'managed_acme',
          listen_port: 8446,
          listen_scope: 'public',
          published_port: 8446,
          wire_tag_prefix: 'transit-sb-grpc',
        },
      ],
    };
    expect(hasNodeManagedAcmeTls(projectedNode)).toBe(true);
  });

  it('preserves advanced non-drawer fields (short_ids, spider_x, xmux, client_fingerprint, none tls_sni/tls_alpn) on edit', () => {
    const existingRealityXhttp = {
      tag: 'adv-xh',
      port: 8446,
      enabled: true,
      transport: 'xhttp' as const,
      security_mode: 'reality' as const,
      reality_sni: 'r.example.com',
      short_ids: ['a1b2c3d4'],
      spider_x: '/custom-spider',
      client_fingerprint: 'firefox',
      xmux: { maxConcurrency: '4-8' },
    };
    const draftReality = draftFromTransitInboundConfig(existingRealityXhttp, 'xray');
    const savedReality = transitInboundConfigFromDraft(
      { ...draftReality, port: '8448' },
      'xray',
      existingRealityXhttp,
    );
    expect(savedReality.port).toBe(8448);
    expect(savedReality.short_ids).toEqual(['a1b2c3d4']);
    expect((savedReality as { spider_x?: string }).spider_x).toBe('/custom-spider');
    expect(savedReality.client_fingerprint).toBe('firefox');
    expect((savedReality as { xmux?: Record<string, unknown> }).xmux).toEqual({ maxConcurrency: '4-8' });

    // Switching away from reality/xhttp drops incompatible advanced fields cleanly.
    const switchedToNone = transitInboundConfigFromDraft(
      {
        ...draftReality,
        security_mode: 'none',
        transport: 'ws',
        tls_sni: 'edge-cdn.example.com',
        tls_alpn: ['h2'],
      },
      'xray',
      existingRealityXhttp,
    );
    expect(switchedToNone.short_ids).toBeUndefined();
    expect((switchedToNone as { spider_x?: string }).spider_x).toBeUndefined();
    expect((switchedToNone as { xmux?: unknown }).xmux).toBeUndefined();
    expect(switchedToNone.tls_sni).toBe('edge-cdn.example.com');
    expect(switchedToNone.tls_alpn).toEqual(['h2']);
    expect(switchedToNone.client_fingerprint).toBe('firefox');
  });

  it('inherits managed_acme from Xray transit_tls_cert_source when tls_cert_source is empty and preserves tls_acme_challenge', () => {
    const parentCoreCfg: Record<string, unknown> = {
      ...XRAY_NODE.core_config,
      transit_tls_cert_source: 'managed_acme',
    };
    const draft = {
      ...createEmptyTransitInboundDraft(8446),
      tag: 'inh-acme',
      transport: 'grpc' as const,
      security_mode: 'tls' as const,
      tls_cert_source: '' as const,
      tls_acme_challenge: 'dns01' as const,
      tls_sni: 'tr.example.com',
    };
    expect(resolveTransitInboundEffectiveTlsCertSource(draft, 'xray', parentCoreCfg)).toBe('managed_acme');
    expect(resolveTransitInboundEffectiveTlsCertSource(draft, 'singbox', parentCoreCfg)).toBe('custom');

    const saved = transitInboundConfigFromDraft(draft, 'xray', undefined, parentCoreCfg);
    expect(saved.tls_cert_source).toBeUndefined();
    expect(saved.tls_acme_challenge).toBe('dns01');
    expect(saved.tls_cert_file).toBeUndefined();
    expect(saved.tls_key_file).toBeUndefined();
  });
});
