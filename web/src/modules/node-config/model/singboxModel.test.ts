import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import {
  draftFromSingboxInbound,
  singboxInboundFromDraft,
  switchSingboxDraftProtocol,
  validateSingboxInboundDraft,
} from './singboxInboundDraft';
import {
  createDefaultSingboxInbound,
  parseSingboxClientInbounds,
  resolveSingboxGlobalValues,
  validateSingboxConfig,
} from './singboxModel';
import { hasNodeManagedAcmeTls } from './tlsCertsModel';

const passthroughT = ((key: string, params?: Record<string, unknown>) =>
  params ? `${key}:${JSON.stringify(params)}` : key) as unknown as TranslateFn;

describe('singboxModel', () => {
  it('resolves global defaults and custom transit settings', () => {
    expect(resolveSingboxGlobalValues({})).toEqual({
      log_level: 'warn',
      transit_port: 8444,
      transit_transport: 'vision',
      transit_ws_path: '/transit-ws',
      transit_grpc_service_name: 'transit-grpc',
      reality_mode: 'self_steal',
      reality_sni: '',
      reality_dest: '',
      cover_tls_port: 0,
      domain_strategy: 'auto',
      block_private_ips: 'auto',
      sniff: true,
    });

    expect(
      resolveSingboxGlobalValues(
        {
          reality_sni: '',
          cover_tls_port: 0,
          reality_dest: '',
        },
        {
          reality_mode: 'external',
          reality_sni: 'old.example.com',
          reality_dest: 'old.example.com:443',
          cover_tls_port: 9443,
        },
      ),
    ).toMatchObject({
      reality_mode: 'external',
      reality_sni: '',
      reality_dest: '',
      cover_tls_port: 0,
    });

    expect(
      resolveSingboxGlobalValues(
        {},
        {
          reality_mode: 'external',
          reality_sni: 'node.example.com',
          reality_dest: 'cdn.example.com:443',
          cover_tls_port: 9443,
        },
      ),
    ).toMatchObject({
      reality_mode: 'external',
      reality_sni: 'node.example.com',
      reality_dest: 'cdn.example.com:443',
      cover_tls_port: 9443,
    });

    expect(
      resolveSingboxGlobalValues({
        log_level: 'info',
        transit_port: 9444,
        transit_transport: 'ws',
        block_private_ips: 'true',
        sniff: false,
      }),
    ).toMatchObject({
      log_level: 'info',
      transit_port: 9444,
      transit_transport: 'ws',
      block_private_ips: 'true',
      sniff: false,
    });
  });

  it('creates unique default tags and non-colliding ports per protocol', () => {
    const hy2 = createDefaultSingboxInbound('hysteria2', []);
    expect(hy2.tag).toBe('hy2-8443');
    expect(hy2.port).toBe(8443);
    expect(hy2.security_mode).toBe('tls');

    const hy2Second = createDefaultSingboxInbound('hysteria2', [hy2]);
    expect(hy2Second.tag).toBe('hy2-8444');
    expect(hy2Second.port).toBe(8444);

    const tuic = createDefaultSingboxInbound('tuic', [hy2]);
    expect(tuic.tag).toBe('tuic-9443');
    expect(tuic.congestion_control).toBe('bbr');

    const anytls = createDefaultSingboxInbound('anytls', [hy2, tuic]);
    expect(anytls.tag).toBe('anytls-10443');
    expect(anytls.min_idle_session).toBe(5);
  });

  it('validates tags, ports, TLS PEM paths, port hopping, and salamander password fail-closed', () => {
    const valid = {
      transit_port: 8444,
      client_inbounds: [
        {
          tag: 'hy2-8443',
          protocol: 'hysteria2',
          port: 8443,
          security_mode: 'tls',
          tls_cert_file: '/etc/sing-box/cert.pem',
          tls_key_file: '/etc/sing-box/key.pem',
          port_hopping: '20000-20020',
          obfs: 'salamander',
          obfs_password: 'secret-obfs-value',
        },
        {
          tag: 'tuic-8443',
          protocol: 'tuic',
          port: 9443,
          security_mode: 'tls',
          tls_cert_file: '/etc/sing-box/cert.pem',
          tls_key_file: '/etc/sing-box/key.pem',
        },
      ],
    };
    expect(parseSingboxClientInbounds(valid)).toHaveLength(2);
    expect(validateSingboxConfig(valid, passthroughT)).toBeNull();

    // Missing TLS key
    expect(
      validateSingboxConfig(
        {
          client_inbounds: [
            {
              tag: 'hy2-1',
              protocol: 'hysteria2',
              port: 8443,
              security_mode: 'tls',
              tls_cert_file: '/etc/sing-box/cert.pem',
            },
          ],
        },
        passthroughT,
      ),
    ).toContain('validationTlsKeyRequired');

    // Invalid port hopping syntax (non-numeric, reversed, out-of-range, multi-range, equal)
    for (const badPortHopping of [
      'bad-range',
      '20010-20000',
      '0-100',
      '65000-70000',
      '20000-20020,21000-21010',
      '8443-8443',
    ]) {
      expect(
        validateSingboxConfig(
          {
            client_inbounds: [
              {
                tag: 'hy2-1',
                protocol: 'hysteria2',
                port: 8443,
                security_mode: 'tls',
                tls_cert_file: '/etc/sing-box/cert.pem',
                tls_key_file: '/etc/sing-box/key.pem',
                port_hopping: badPortHopping,
              },
            ],
          },
          passthroughT,
        ),
      ).toContain('validationInvalidPortHopping');
    }

    // Valid colon port hopping range
    expect(
      validateSingboxConfig(
        {
          client_inbounds: [
            {
              tag: 'hy2-1',
              protocol: 'hysteria2',
              port: 8443,
              security_mode: 'tls',
              tls_cert_file: '/etc/sing-box/cert.pem',
              tls_key_file: '/etc/sing-box/key.pem',
              port_hopping: '20000:20020',
            },
          ],
        },
        passthroughT,
      ),
    ).toBeNull();

    // Salamander without password
    expect(
      validateSingboxConfig(
        {
          client_inbounds: [
            {
              tag: 'hy2-1',
              protocol: 'hysteria2',
              port: 8443,
              security_mode: 'tls',
              tls_cert_file: '/etc/sing-box/cert.pem',
              tls_key_file: '/etc/sing-box/key.pem',
              obfs: 'salamander',
            },
          ],
        },
        passthroughT,
      ),
    ).toContain('validationObfsPasswordRequired');

    // TCP inbound colliding with transit_port
    expect(
      validateSingboxConfig(
        {
          transit_port: 8444,
          client_inbounds: [
            {
              tag: 'any-8444',
              protocol: 'anytls',
              port: 8444,
              security_mode: 'tls',
              tls_cert_file: '/etc/sing-box/cert.pem',
              tls_key_file: '/etc/sing-box/key.pem',
            },
          ],
        },
        passthroughT,
      ),
    ).toContain('validationTransitPortCollision');
  });

  it('supports managed_acme TLS validation, draft round-trip, and node detection', () => {
    const zones: Schemas['ProviderZoneDTO'][] = [{ id: 'zone-1', name: 'example.com', status: 'active' }];
    const boundNode = {
      id: 5,
      name: 'sb-edge',
      core_type: 'singbox',
      public_domain: 'sb.example.com',
      dns_provider_id: 2,
      dns_provider_meta: { zone_id: 'zone-1', zone_name: 'example.com' },
    } as unknown as Schemas['NodeDTO'];
    const unboundNode = {
      ...boundNode,
      dns_provider_id: null,
      dns_provider_meta: {},
    } as unknown as Schemas['NodeDTO'];

    // Valid managed_acme across hysteria2 (dns01), anytls (tls_alpn01), and vless tls.
    expect(
      validateSingboxConfig(
        {
          client_inbounds: [
            {
              tag: 'hy2-acme',
              protocol: 'hysteria2',
              port: 443,
              security_mode: 'tls',
              tls_cert_source: 'managed_acme',
              tls_acme_challenge: 'dns01',
              tls_sni: 'hy2.example.com',
            },
            {
              tag: 'anytls-alpn',
              protocol: 'anytls',
              port: 9443,
              security_mode: 'tls',
              tls_cert_source: 'managed_acme',
              tls_acme_challenge: 'tls_alpn01',
            },
            {
              tag: 'vless-tls',
              protocol: 'vless',
              port: 10443,
              security_mode: 'tls',
              transport: 'ws',
              tls_cert_source: 'managed_acme',
              tls_acme_challenge: 'dns01',
              tls_sni: 'ws.example.com',
            },
          ],
        },
        passthroughT,
        { node: boundNode, dnsZones: zones },
      ),
    ).toBeNull();

    // Missing dns_provider_id on dns01 fails closed.
    expect(
      validateSingboxConfig(
        {
          client_inbounds: [
            {
              tag: 'hy2-acme',
              protocol: 'hysteria2',
              port: 443,
              tls_cert_source: 'managed_acme',
              tls_acme_challenge: 'dns01',
              tls_sni: 'hy2.example.com',
            },
          ],
        },
        passthroughT,
        { node: unboundNode },
      ),
    ).toContain('validationTlsAcmeDnsProviderRequired');

    // Domain outside owned DNS zones fails closed.
    expect(
      validateSingboxConfig(
        {
          client_inbounds: [
            {
              tag: 'hy2-acme',
              protocol: 'hysteria2',
              port: 443,
              tls_cert_source: 'managed_acme',
              tls_acme_challenge: 'dns01',
              tls_sni: 'evil.invalid.test',
            },
          ],
        },
        passthroughT,
        { node: boundNode, dnsZones: zones },
      ),
    ).toContain('validationTlsAcmeDomainOutsideZones');

    // Non-443 cdn_port with tls_alpn01 fails closed.
    expect(
      validateSingboxConfig(
        {
          client_inbounds: [
            {
              tag: 'hy2-alpn',
              protocol: 'hysteria2',
              port: 443,
              tls_cert_source: 'managed_acme',
              tls_acme_challenge: 'tls_alpn01',
              tls_sni: 'hy2.example.com',
              cdn_port: 8443,
            },
          ],
        },
        passthroughT,
        { node: boundNode, dnsZones: zones },
      ),
    ).toContain('validationTlsAlpnPort443Required');

    // Draft round-trip omits custom PEM paths for managed_acme and preserves legacy custom JSON.
    const managedDraft = draftFromSingboxInbound({
      tag: 'hy2-acme',
      enabled: true,
      protocol: 'hysteria2',
      port: 443,
      security_mode: 'tls',
      tls_cert_source: 'managed_acme',
      tls_acme_challenge: 'dns01',
      tls_sni: 'hy2.example.com',
    });
    const managedOut = singboxInboundFromDraft(managedDraft);
    expect(managedOut.tls_cert_source).toBe('managed_acme');
    expect(managedOut.tls_acme_challenge).toBe('dns01');
    expect(managedOut.tls_cert_file).toBeUndefined();
    expect(managedOut.tls_key_file).toBeUndefined();

    // Switching protocol preserves managed_acme without restoring default PEM paths.
    const switched = switchSingboxDraftProtocol(managedDraft, 'tuic', [], { tag: false, port: false });
    expect(switched.tls_cert_source).toBe('managed_acme');
    expect(switched.tls_cert_file).toBe('');
    expect(switched.tls_key_file).toBe('');

    const legacyDraft = draftFromSingboxInbound({
      tag: 'hy2-old',
      enabled: true,
      protocol: 'hysteria2',
      port: 8443,
      tls_cert_file: '/etc/sing-box/cert.pem',
      tls_key_file: '/etc/sing-box/key.pem',
    });
    const legacyOut = singboxInboundFromDraft(legacyDraft);
    expect(legacyOut.tls_cert_source).toBeUndefined();
    expect(legacyOut.tls_acme_challenge).toBeUndefined();
    expect(legacyOut.tls_cert_file).toBe('/etc/sing-box/cert.pem');

    expect(
      validateSingboxInboundDraft({
        draft: managedDraft,
        existingInbounds: [],
        transitPort: 8444,
        node: boundNode,
        dnsZones: zones,
        t: passthroughT,
      }),
    ).toEqual({});

    expect(
      validateSingboxInboundDraft({
        draft: { ...managedDraft, tls_sni: 'outside.other.test' },
        existingInbounds: [],
        transitPort: 8444,
        node: boundNode,
        dnsZones: zones,
        t: passthroughT,
      }).tls_sni,
    ).toContain('validationTlsAcmeDomainOutsideZones');

    // hasNodeManagedAcmeTls detects sing-box managed_acme even when security_mode is omitted.
    expect(
      hasNodeManagedAcmeTls(boundNode, {
        client_inbounds: [
          { tag: 'hy2-acme', protocol: 'hysteria2', port: 443, tls_cert_source: 'managed_acme' },
        ],
      }),
    ).toBe(true);
    expect(
      hasNodeManagedAcmeTls(boundNode, {
        client_inbounds: [
          {
            tag: 'hy2-custom',
            protocol: 'hysteria2',
            port: 443,
            tls_cert_file: '/etc/sing-box/cert.pem',
            tls_key_file: '/etc/sing-box/key.pem',
          },
        ],
      }),
    ).toBe(false);
    expect(
      hasNodeManagedAcmeTls(boundNode, {
        client_inbounds: [
          {
            tag: 'vless-reality',
            protocol: 'vless',
            port: 443,
            security_mode: 'reality',
            tls_cert_source: 'managed_acme',
          },
        ],
      }),
    ).toBe(false);
  });

  it('validates node-level REALITY SNI, dest, and cover_tls_port collisions', () => {
    expect(
      validateSingboxConfig(
        {
          reality_mode: 'self_steal',
          reality_sni: 'cdn.example.com',
          cover_tls_port: 9443,
          transit_port: 8444,
          client_inbounds: [
            {
              tag: 'hy2-9443',
              protocol: 'hysteria2',
              port: 9443,
              tls_cert_file: '/etc/sing-box/c.pem',
              tls_key_file: '/etc/sing-box/k.pem',
            },
          ],
        },
        passthroughT,
      ),
    ).toBeNull();

    expect(validateSingboxConfig({ reality_sni: '198.51.100.1' }, passthroughT)).toContain(
      'validationRealitySni',
    );

    expect(
      validateSingboxConfig(
        { reality_mode: 'external', reality_dest: 'cdn.example.com:443', cover_tls_port: 8444 },
        passthroughT,
      ),
    ).toBeNull();
    expect(
      validateSingboxConfig({ reality_mode: 'external', reality_dest: '[2001:db8::1]:443' }, passthroughT),
    ).toBeNull();
    expect(
      validateSingboxConfig({ reality_mode: 'external', reality_dest: 'cdn.example.com' }, passthroughT),
    ).toContain('validationRealityDest');

    for (const badPort of [70000, 10085, 9090, 8444]) {
      expect(
        validateSingboxConfig(
          { reality_mode: 'self_steal', transit_port: 8444, cover_tls_port: badPort },
          passthroughT,
        ),
      ).toMatch(/validationCoverTlsPort/);
    }

    expect(
      validateSingboxConfig(
        {
          reality_mode: 'self_steal',
          cover_tls_port: 9443,
          client_inbounds: [
            {
              tag: 'any-9443',
              protocol: 'anytls',
              port: 9443,
              tls_cert_file: '/etc/sing-box/c.pem',
              tls_key_file: '/etc/sing-box/k.pem',
            },
          ],
        },
        passthroughT,
      ),
    ).toContain('validationCoverTlsPortCollision');

    expect(
      validateSingboxConfig(
        {
          reality_mode: 'self_steal',
          cover_tls_port: 443,
        },
        passthroughT,
      ),
    ).toContain('validationCoverTlsPortCollision');

    expect(
      validateSingboxConfig(
        {
          reality_mode: 'external',
          cover_tls_port: 443,
        },
        passthroughT,
      ),
    ).toBeNull();

    expect(
      validateSingboxConfig(
        {
          reality_mode: 'self_steal',
          cover_tls_port: 8445,
          transit_inbounds: [{ tag: 'tr-8445', port: 8445, transport: 'vision' }],
        },
        passthroughT,
      ),
    ).toContain('validationCoverTlsPortCollision');
  });
});
