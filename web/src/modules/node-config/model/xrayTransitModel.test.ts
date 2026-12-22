import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import {
  findXrayTransitValidationCode,
  resolveXrayTransitValues,
  setXrayTransitSecurityModeConfig,
} from './xrayTransitModel';
import { hasNodeManagedAcmeTls } from './tlsCertsModel';

const baseNode = {
  id: 1,
  name: 'edge-1',
  enabled: true,
  core_type: 'xray',
  public_domain: 'edge1.example.com',
  dns_provider_id: 7,
  transit_transport: 'xhttp',
  transit_port: 8444,
} as unknown as Schemas['NodeDTO'];

const zones: Schemas['ProviderZoneDTO'][] = [{ id: 'z1', name: 'example.com', status: 'active' }];

describe('xrayTransitModel', () => {
  it('defaults to xhttp + reality and reads core_config transit overrides', () => {
    const def = resolveXrayTransitValues(baseNode, {});
    expect(def.transit_transport).toBe('xhttp');
    expect(def.transit_security_mode).toBe('reality');
    expect(def.transit_port).toBe(8444);
    expect(def.transit_none_listen_addr).toBe('127.0.0.1');

    const grpcTls = resolveXrayTransitValues(baseNode, {
      transit_transport: 'grpc',
      transit_grpc_service_name: 'FlexSvc',
      transit_security_mode: 'tls',
      transit_sni: 'tr.example.com',
      transit_alpn: ['h2'],
      transit_cdn_host: 'cdn-tr.example.com',
      transit_cdn_port: 2053,
    });
    expect(grpcTls.transit_transport).toBe('grpc');
    expect(grpcTls.transit_grpc_service_name).toBe('FlexSvc');
    expect(grpcTls.transit_security_mode).toBe('tls');
    expect(grpcTls.transit_sni).toBe('tr.example.com');
    expect(grpcTls.transit_alpn).toEqual(['h2']);
    expect(grpcTls.transit_cdn_host).toBe('cdn-tr.example.com');
    expect(grpcTls.transit_cdn_port).toBe(2053);
  });

  it('sets loopback listen addr when toggling transit_security_mode to none and clears it otherwise', () => {
    const noneCfg = setXrayTransitSecurityModeConfig({ transit_transport: 'ws' }, 'none');
    expect(noneCfg.transit_security_mode).toBe('none');
    expect(noneCfg.transit_none_listen_addr).toBe('127.0.0.1');

    const tlsCfg = setXrayTransitSecurityModeConfig(noneCfg, 'tls');
    expect(tlsCfg.transit_security_mode).toBe('tls');
    expect(tlsCfg.transit_none_listen_addr).toBeUndefined();
  });

  it('validates custom TLS, managed ACME DNS zone ownership, ALPN 443, and vision+none fail-closed', () => {
    expect(findXrayTransitValidationCode({ transit_security_mode: 'reality' })).toBeNull();
    expect(findXrayTransitValidationCode({ transit_security_mode: 'tls' })).toBe('transit_tls_cert_required');
    expect(
      findXrayTransitValidationCode({
        transit_security_mode: 'tls',
        transit_tls_cert_file: '/etc/ssl/c.pem',
      }),
    ).toBe('transit_tls_key_required');
    expect(
      findXrayTransitValidationCode({
        transit_security_mode: 'none',
        transit_transport: 'vision',
      }),
    ).toBe('transit_none_vision_incompatible');

    expect(
      findXrayTransitValidationCode(
        {
          transit_security_mode: 'tls',
          transit_tls_cert_source: 'managed_acme',
          transit_tls_acme_challenge: 'dns01',
          transit_sni: 'outside.invalid',
        },
        'grpc',
        baseNode.public_domain,
        baseNode,
        zones,
      ),
    ).toBe('transit_tls_acme_domain_outside_zones');

    expect(
      findXrayTransitValidationCode(
        {
          transit_security_mode: 'tls',
          transit_tls_cert_source: 'managed_acme',
          transit_tls_acme_challenge: 'tls_alpn01',
          transit_sni: 'tr.example.com',
          transit_cdn_port: 8443,
        },
        'grpc',
        baseNode.public_domain,
        baseNode,
        zones,
      ),
    ).toBe('transit_tls_alpn_port_443_required');

    expect(
      findXrayTransitValidationCode(
        {
          transit_security_mode: 'tls',
          transit_tls_cert_source: 'managed_acme',
          transit_tls_acme_challenge: 'dns01',
          transit_sni: 'tr.example.com',
        },
        'grpc',
        baseNode.public_domain,
        baseNode,
        zones,
      ),
    ).toBeNull();

    expect(
      hasNodeManagedAcmeTls(baseNode, {
        transit_security_mode: 'tls',
        transit_tls_cert_source: 'managed_acme',
      }),
    ).toBe(true);
  });
});
