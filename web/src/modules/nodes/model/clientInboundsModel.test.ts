import { describe, expect, it } from 'vitest';
import type { ChainDTO, NodeDTO, XrayClientInboundConfig } from '@/api/types';
import { translate, type TranslateFn } from '@/i18n';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import {
  MAX_XRAY_CLIENT_INBOUNDS,
  createEmptyInboundDraft,
  draftFromInboundConfig,
  inboundConfigFromDraft,
  parseXrayClientInbounds,
  suggestNextInboundPort,
  writeXrayClientInbounds,
} from './clientInboundsModel';
import {
  countBoundChainsByInboundTag,
  validateAllClientInbounds,
  validateInboundDraft,
} from './clientInboundsValidation';

const t: TranslateFn = (key, vars) => translate('en', key, vars);

const BASE_NODE: NodeDTO = {
  ...MOCK_NODES[0]!,
  id: 10,
  name: 'xray-eu-10',
  behind_sni_mux: false,
  exit_sni_mux: false,
  direct_port: 8443,
  transit_port: 8444,
  cover_tls_port: 9443,
  core_config: {
    client_transport: 'xhttp',
    transit_transport: 'xhttp',
    direct_port: 8443,
    transit_port: 8444,
    cover_tls_port: 9443,
  },
};

describe('clientInboundsModel & validation', () => {
  it('omits client_inbounds key when writing an empty list for zero config drift', () => {
    const base = {
      client_transport: 'xhttp',
      client_inbounds: [{ tag: 'a', port: 2443, transport: 'vision' }],
    };
    const cleared = writeXrayClientInbounds(base, []);
    expect('client_inbounds' in cleared).toBe(false);
    expect(parseXrayClientInbounds(cleared)).toEqual([]);
  });

  it('suggests the next free port skipping primary, transit, cover, 10085, and existing inbounds', () => {
    const cfg: Record<string, unknown> = {
      direct_port: 8443,
      transit_port: 8444,
      cover_tls_port: 9443,
      client_inbounds: [
        { tag: 'in-a', enabled: true, behind_sni_mux: false, port: 2443, transport: 'vision' },
        { tag: 'in-b', enabled: true, behind_sni_mux: false, port: 2053, transport: 'ws' },
      ],
    };
    expect(suggestNextInboundPort(cfg, BASE_NODE)).toBe(2083);
  });

  it('rejects invalid tags, reserved names/prefixes, double hyphens, and duplicate tags', () => {
    const coreConfig: Record<string, unknown> = {
      client_inbounds: [
        { tag: 'existing-tag', enabled: true, behind_sni_mux: false, port: 2443, transport: 'vision' },
      ],
    };
    const checkTag = (tag: string) =>
      validateInboundDraft({
        draft: { ...createEmptyInboundDraft(2053), tag },
        coreConfig,
        node: BASE_NODE,
        t,
      }).tag;

    expect(checkTag('')).toMatch(/required/i);
    expect(checkTag('bad--slug')).toMatch(/1–32 chars/i);
    expect(checkTag('client-custom')).toMatch(/reserved/i);
    expect(checkTag('default')).toMatch(/reserved/i);
    expect(checkTag('existing-tag')).toMatch(/already used/i);
    expect(checkTag('vision-2053')).toBeUndefined();
  });

  it('rejects port collisions with 10085, primary, transit, cover, and existing inbounds (even disabled)', () => {
    const coreConfig: Record<string, unknown> = {
      direct_port: 8443,
      transit_port: 8444,
      cover_tls_port: 9443,
      client_inbounds: [
        { tag: 'off-inb', enabled: false, behind_sni_mux: false, port: 2443, transport: 'vision' },
      ],
    };
    const checkPort = (port: string) =>
      validateInboundDraft({
        draft: { ...createEmptyInboundDraft(2053), tag: 'ok-inb', port },
        coreConfig,
        node: BASE_NODE,
        t,
      }).port;

    expect(checkPort('10085')).toMatch(/10085/);
    expect(checkPort('443')).toMatch(/primary/i);
    expect(checkPort('8444')).toMatch(/transit/i);
    expect(checkPort('9443')).toMatch(/cover/i);
    expect(checkPort('2443')).toMatch(/already used/i);
    expect(checkPort('2053')).toBeUndefined();
  });

  it('enforces vision+none, behind_sni_mux+none/443, TLS cert inheritance, and split xhttp rules', () => {
    const noneVision = validateInboundDraft({
      draft: {
        ...createEmptyInboundDraft(2443),
        tag: 'v-none',
        transport: 'vision',
        security_mode: 'none',
      },
      coreConfig: {},
      node: BASE_NODE,
      t,
    });
    expect(noneVision.transport).toMatch(/vision/i);

    const mux443 = validateInboundDraft({
      draft: {
        ...createEmptyInboundDraft(443),
        tag: 'mux-443',
        port: '443',
        behind_sni_mux: true,
      },
      coreConfig: { exit_sni_mux: true, direct_port: 8443 },
      node: { ...BASE_NODE, behind_sni_mux: true, exit_sni_mux: true },
      t,
    });
    expect(mux443.behind_sni_mux).toMatch(/443/);

    const tlsMissingCert = validateInboundDraft({
      draft: { ...createEmptyInboundDraft(2443), tag: 'tls-in', security_mode: 'tls' },
      coreConfig: {},
      node: BASE_NODE,
      t,
    });
    expect(tlsMissingCert.tls_cert_file).toBeDefined();
    expect(tlsMissingCert.tls_key_file).toBeDefined();

    const tlsInherited = validateInboundDraft({
      draft: { ...createEmptyInboundDraft(2443), tag: 'tls-in', security_mode: 'tls' },
      coreConfig: { tls_cert_file: '/etc/ssl/a.pem', tls_key_file: '/etc/ssl/a.key' },
      node: BASE_NODE,
      t,
    });
    expect(tlsInherited.tls_cert_file).toBeUndefined();
    expect(tlsInherited.tls_key_file).toBeUndefined();
  });

  it('rejects more than 16 additional client inbounds', () => {
    const seventeen: XrayClientInboundConfig[] = Array.from(
      { length: MAX_XRAY_CLIENT_INBOUNDS + 1 },
      (_, i) => ({
        tag: `inb-${i + 1}`,
        enabled: true,
        behind_sni_mux: false,
        port: 2500 + i,
        transport: 'xhttp',
        security_mode: 'reality',
      }),
    );
    const err = validateAllClientInbounds({ client_inbounds: seventeen }, BASE_NODE, t);
    expect(err).toMatch(/16/);
  });

  it('round-trips draft <-> XrayClientInboundConfig and counts bound chains (enabled + disabled)', () => {
    const draft = {
      ...createEmptyInboundDraft(2443),
      tag: 'Vision-2443',
      label: 'Vision Backup',
      transport: 'vision' as const,
      security_mode: 'reality' as const,
      reality_sni: 'Vision.Example.com',
      accept_proxy_mode: 'on' as const,
    };
    const cfg = inboundConfigFromDraft(draft);
    expect(cfg.tag).toBe('vision-2443');
    expect(cfg.reality_sni).toBe('vision.example.com');
    expect(cfg.accept_proxy_protocol).toBe(true);
    expect(draftFromInboundConfig(cfg).accept_proxy_mode).toBe('on');

    const chains: ChainDTO[] = [
      {
        id: 1,
        name: 'disabled-vision',
        label: '',
        entry_port: 0,
        client_inbound_tag: 'vision-2443',
        egress_mode: 'direct',
        gateway_id: null,
        enabled: false,
        hops: [
          {
            id: 1,
            hop_order: 0,
            kind: 'node',
            node_id: BASE_NODE.id,
            node_name: BASE_NODE.name,
            gateway_id: null,
            gateway_name: '',
            transit_family: 'ipv4',
            transit_inbound_tag: '',
            fallback_transit_inbound_tag: '',
            transit_uuid: '',
          },
        ],
        created_at: '',
        updated_at: '',
      },
    ];
    const counts = countBoundChainsByInboundTag(BASE_NODE.id, chains, [BASE_NODE]);
    expect(counts.get('vision-2443')?.map((c) => c.name)).toEqual(['disabled-vision']);
  });

  it('allows named inbound on port 443 when primary_inbound_enabled is false', () => {
    const errs = validateInboundDraft({
      draft: {
        ...createEmptyInboundDraft(443),
        tag: 'ws-443',
        transport: 'ws',
        security_mode: 'tls',
        tls_cert_file: '/etc/ssl/ws.pem',
        tls_key_file: '/etc/ssl/ws.key',
      },
      coreConfig: { primary_inbound_enabled: false, transit_port: 8444 },
      node: BASE_NODE,
      t,
    });
    expect(errs.port).toBeUndefined();
  });
});
