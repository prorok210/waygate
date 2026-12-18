import { describe, expect, it } from 'vitest';
import {
  findXraySecurityValidationCode,
  normalizeXraySecurityMode,
  resolveXraySecurityValues,
  setXhttpDownloadEnabledConfig,
  setXhttpDownloadTargetModeConfig,
  setXraySecurityModeConfig,
  toggleAlpnList,
  updateXhttpDownloadFieldConfig,
} from './xraySecurityModel';

describe('xraySecurityModel', () => {
  it('normalizes security_mode with safe fallback to reality', () => {
    expect(normalizeXraySecurityMode(undefined)).toBe('reality');
    expect(normalizeXraySecurityMode('')).toBe('reality');
    expect(normalizeXraySecurityMode('REALITY')).toBe('reality');
    expect(normalizeXraySecurityMode(' tls ')).toBe('tls');
    expect(normalizeXraySecurityMode('NONE')).toBe('none');
    expect(normalizeXraySecurityMode('invalid')).toBe('reality');
  });

  it('resolves defaults and populated TLS/CDN/Split fields', () => {
    const defaults = resolveXraySecurityValues({});
    expect(defaults).toEqual({
      security_mode: 'reality',
      tls_cert_source: 'custom',
      tls_acme_challenge: '',
      tls_cert_file: '',
      tls_key_file: '',
      tls_sni: '',
      tls_alpn: [],
      tls_reject_unknown_sni: false,
      none_listen_addr: '127.0.0.1',
      cdn_host: '',
      cdn_port: undefined,
      xhttp_host: '',
      xhttp_download: {
        enabled: false,
        target_mode: 'explicit',
        node_id: undefined,
        address: '',
        port: undefined,
        security: 'tls',
        sni: '',
        alpn: [],
        fingerprint: '',
        reality_public_key: '',
        reality_short_id: '',
        reality_spider_x: '',
        xhttp_host: '',
        xhttp_path: '',
        xhttp_mode: '',
      },
    });

    const populated = resolveXraySecurityValues({
      security_mode: 'none',
      none_listen_addr: '::1',
      tls_sni: 'origin.example.com',
      tls_alpn: ['h2', 'http/1.1'],
      cdn_host: 'edge.example.com',
      cdn_port: 443,
      xhttp_host: 'cdn.example.com',
      xhttp_download: {
        enabled: true,
        target_mode: 'node',
        node_id: 3,
        port: 8443,
        sni: 'dl.example.com',
        alpn: ['h2'],
        fingerprint: 'firefox',
        xhttp_path: '/dl',
        xhttp_mode: 'stream-up',
      },
    });
    expect(populated.security_mode).toBe('none');
    expect(populated.none_listen_addr).toBe('::1');
    expect(populated.cdn_host).toBe('edge.example.com');
    expect(populated.cdn_port).toBe(443);
    expect(populated.xhttp_host).toBe('cdn.example.com');
    expect(populated.xhttp_download.enabled).toBe(true);
    expect(populated.xhttp_download.target_mode).toBe('node');
    expect(populated.xhttp_download.node_id).toBe(3);
    expect(populated.xhttp_download.security).toBe('');
    expect(populated.xhttp_download.xhttp_mode).toBe('stream-up');
  });

  it('toggles ALPN tokens in canonical order', () => {
    expect(toggleAlpnList([], 'h3')).toEqual(['h3']);
    expect(toggleAlpnList(['h3'], 'h2')).toEqual(['h2', 'h3']);
    expect(toggleAlpnList(['h2', 'h3'], 'http/1.1')).toEqual(['h2', 'http/1.1', 'h3']);
    expect(toggleAlpnList(['h2', 'http/1.1', 'h3'], 'http/1.1')).toEqual(['h2', 'h3']);
  });

  it('updates security_mode and initializes none_listen_addr without mutating input', () => {
    const initial = { client_transport: 'xhttp' };
    const noneCfg = setXraySecurityModeConfig(initial, 'none');
    expect(initial).toEqual({ client_transport: 'xhttp' });
    expect(noneCfg).toEqual({
      client_transport: 'xhttp',
      security_mode: 'none',
      none_listen_addr: '127.0.0.1',
    });

    const ipv6None = setXraySecurityModeConfig({ none_listen_addr: '::1' }, 'none');
    expect(ipv6None.none_listen_addr).toBe('::1');

    const tlsCfg = setXraySecurityModeConfig(noneCfg, 'tls');
    expect(tlsCfg.security_mode).toBe('tls');
  });

  it('handles XHTTP Split enable, disable, target mode switch, and field cleanup', () => {
    const enabled = setXhttpDownloadEnabledConfig({ client_transport: 'xhttp' }, true);
    expect(enabled.xhttp_download).toEqual({
      enabled: true,
      target_mode: 'explicit',
      security: 'tls',
    });

    const withAddr = updateXhttpDownloadFieldConfig(enabled, 'address', 'dl.example.com');
    const asNode = setXhttpDownloadTargetModeConfig(withAddr, 'node');
    expect(asNode.xhttp_download).toEqual({
      enabled: true,
      target_mode: 'node',
    });

    const withNodeId = updateXhttpDownloadFieldConfig(asNode, 'node_id', 5);
    const backToExplicit = setXhttpDownloadTargetModeConfig(withNodeId, 'explicit');
    expect(backToExplicit.xhttp_download).toEqual({
      enabled: true,
      target_mode: 'explicit',
      security: 'tls',
    });

    const withAlpn = updateXhttpDownloadFieldConfig(backToExplicit, 'alpn', ['h2']);
    const clearedAlpn = updateXhttpDownloadFieldConfig(withAlpn, 'alpn', []);
    expect(clearedAlpn.xhttp_download).not.toHaveProperty('alpn');

    const disabled = setXhttpDownloadEnabledConfig(withAlpn, false);
    expect(disabled).not.toHaveProperty('xhttp_download');
  });

  it('validates all fail-closed TLS, none, and XHTTP Split rules', () => {
    expect(findXraySecurityValidationCode({ security_mode: 'reality' })).toBeNull();
    expect(findXraySecurityValidationCode({ security_mode: 'tls' })).toBe('tls_cert_required');
    expect(
      findXraySecurityValidationCode({
        security_mode: 'tls',
        tls_cert_file: '/etc/ssl/certs/waygate.pem',
      }),
    ).toBe('tls_key_required');
    expect(
      findXraySecurityValidationCode({
        security_mode: 'tls',
        tls_cert_file: '/etc/ssl/certs/waygate.pem',
        tls_key_file: '/etc/ssl/private/waygate.key',
      }),
    ).toBeNull();

    expect(
      findXraySecurityValidationCode({
        security_mode: 'none',
        client_transport: 'vision',
      }),
    ).toBe('none_vision_incompatible');
    expect(findXraySecurityValidationCode({ security_mode: 'none' }, 'vision')).toBe(
      'none_vision_incompatible',
    );
    expect(
      findXraySecurityValidationCode({
        security_mode: 'none',
        client_transport: 'xhttp',
      }),
    ).toBeNull();

    expect(
      findXraySecurityValidationCode({
        client_transport: 'ws',
        xhttp_download: { enabled: true, target_mode: 'explicit', address: 'dl.example.com' },
      }),
    ).toBe('split_requires_xhttp');
    expect(
      findXraySecurityValidationCode({
        client_transport: 'xhttp',
        xhttp_download: { enabled: true, target_mode: 'explicit', address: '   ' },
      }),
    ).toBe('split_address_required');
    expect(
      findXraySecurityValidationCode({
        client_transport: 'xhttp',
        xhttp_download: { enabled: true, target_mode: 'node' },
      }),
    ).toBe('split_node_required');
    expect(
      findXraySecurityValidationCode({
        client_transport: 'xhttp',
        xhttp_download: { enabled: true, target_mode: 'node', node_id: 2 },
      }),
    ).toBeNull();
    expect(
      findXraySecurityValidationCode({
        primary_inbound_enabled: false,
        security_mode: 'tls',
      }),
    ).toBeNull();
  });
});
