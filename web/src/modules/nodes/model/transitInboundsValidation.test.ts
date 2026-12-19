import { describe, expect, it } from 'vitest';
import type { ChainDTO, NodeDTO } from '@/api/types';
import { translate, type TranslateFn } from '@/i18n';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import {
  createEmptyTransitInboundDraft,
  parseTransitInbounds,
  suggestNextTransitPort,
  writeTransitInbounds,
} from './transitInboundsModel';
import {
  countBoundChainsByTransitInboundTag,
  validateAllTransitInbounds,
  validateTransitInboundDraft,
} from './transitInboundsValidation';
import { hasNodeManagedAcmeTls } from './tlsCertsModel';

const t: TranslateFn = (key, vars) => translate('en', key, vars);

const XRAY_NODE: NodeDTO = {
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

const SINGBOX_NODE: NodeDTO = {
  ...MOCK_NODES[0]!,
  id: 22,
  core_type: 'singbox',
  transit_port: 8444,
  core_config: {
    transit_port: 8444,
    inbounds: [{ tag: 'sb-in', type: 'vless', listen_port: 2053, enabled: true }],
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

    const chains: ChainDTO[] = [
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
            transit_uuid: '',
          },
        ],
      },
    ];
    const counts = countBoundChainsByTransitInboundTag(21, chains);
    expect(counts.get('sb-vision')?.map((c) => c.name)).toEqual(['sb-to-xray-vision']);
  });

  it('detects Managed ACME TLS on named transit_inbounds in hasNodeManagedAcmeTls', () => {
    const plainNode: NodeDTO = {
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

    const inheritedNode: NodeDTO = {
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

    const projectedNode: NodeDTO = {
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
});
