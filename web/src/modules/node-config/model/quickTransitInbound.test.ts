import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { buildQuickCompatibleTransitInbound } from './quickTransitInbound';
import { MAX_TRANSIT_INBOUNDS } from './transitInboundsModel';

const XRAY_REALITY_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  id: 301,
  name: 'xray-exit-reality',
  core_type: 'xray',
  public_domain: 'exit.example.com',
  reality_mode: 'self_steal',
  reality_sni: 'exit.example.com',
  reality_public_key: 'pubkey-placeholder',
  cover_tls_port: 9443,
  transit_port: 8444,
  transit_transport: 'xhttp',
};

describe('buildQuickCompatibleTransitInbound', () => {
  it('allocates free port and unique tag while inheriting REALITY settings', () => {
    const coreConfig: Record<string, unknown> = {
      transit_port: 8444,
      transit_transport: 'xhttp',
      reality_mode: 'self_steal',
      reality_sni: 'custom.example.com',
      cover_tls_port: 9443,
      client_inbounds: [{ tag: 'extra', port: 8445, transport: 'vision' }],
      transit_inbounds: [{ tag: 'sb-grpc', port: 8446, transport: 'grpc', security_mode: 'reality' }],
    };

    const result = buildQuickCompatibleTransitInbound({
      coreConfig,
      node: XRAY_REALITY_NODE,
    });

    expect(result.inbound).toEqual({
      tag: 'sb-grpc-2',
      label: 'sing-box gRPC',
      enabled: true,
      port: 8447,
      transport: 'grpc',
      security_mode: 'reality',
      reality_mode: 'self_steal',
      reality_sni: 'custom.example.com',
      cover_tls_port: 9443,
    });
    expect(result.nextCoreConfig.transit_inbounds).toHaveLength(2);
    expect(result.nextCoreConfig.transit_transport).toBe('xhttp');
  });

  it('inherits TLS settings when transit_security_mode is tls', () => {
    const result = buildQuickCompatibleTransitInbound({
      coreConfig: {
        transit_port: 8444,
        transit_security_mode: 'tls',
        transit_tls_cert_source: 'managed_acme',
        transit_tls_acme_challenge: 'dns01',
        transit_sni: 'tr.example.com',
        transit_alpn: ['h2', 'http/1.1'],
      },
      node: XRAY_REALITY_NODE,
    });

    expect(result.inbound.security_mode).toBe('tls');
    expect(result.inbound.tls_cert_source).toBe('managed_acme');
    expect(result.inbound.tls_acme_challenge).toBe('dns01');
    expect(result.inbound.tls_sni).toBe('tr.example.com');
    expect(result.inbound.tls_alpn).toEqual(['h2', 'http/1.1']);
  });

  it('inherits custom TLS cert/key files when node transit uses custom TLS', () => {
    const result = buildQuickCompatibleTransitInbound({
      coreConfig: {
        transit_port: 8444,
        transit_security_mode: 'tls',
        transit_tls_cert_source: 'custom',
        transit_tls_cert_file: '/etc/ssl/example/fullchain.pem',
        transit_tls_key_file: '/etc/ssl/example/privkey.pem',
      },
      node: XRAY_REALITY_NODE,
    });

    expect(result.inbound.security_mode).toBe('tls');
    expect(result.inbound.tls_cert_source).toBe('custom');
    expect(result.inbound.tls_cert_file).toBe('/etc/ssl/example/fullchain.pem');
    expect(result.inbound.tls_key_file).toBe('/etc/ssl/example/privkey.pem');
    expect(result.inbound.tls_sni).toBe('exit.example.com');
  });

  it('fails closed when node reaches MAX_TRANSIT_INBOUNDS', () => {
    const full = Array.from({ length: MAX_TRANSIT_INBOUNDS }, (_, idx) => ({
      tag: `in-${idx}`,
      port: 12000 + idx,
      transport: 'grpc',
      security_mode: 'reality',
    }));

    expect(() =>
      buildQuickCompatibleTransitInbound({
        coreConfig: { transit_inbounds: full },
        node: XRAY_REALITY_NODE,
      }),
    ).toThrow(`LIMIT_REACHED:${MAX_TRANSIT_INBOUNDS}`);
  });
});
