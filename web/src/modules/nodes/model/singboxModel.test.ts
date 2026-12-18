import { describe, expect, it } from 'vitest';
import type { TranslateFn } from '@/i18n';
import {
  createDefaultSingboxInbound,
  parseSingboxClientInbounds,
  resolveSingboxGlobalValues,
  validateSingboxConfig,
} from './singboxModel';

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
      domain_strategy: 'auto',
      block_private_ips: 'auto',
      sniff: true,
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
});
