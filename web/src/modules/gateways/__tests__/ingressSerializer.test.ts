import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import { parseIngressConfig } from '../model/ingressParser';
import {
  createDefaultIngressState,
  getDefaultPortPlaceholder,
  serializeIngressConfig,
} from '../model/ingressSerializer';

const ALL_PROTOCOLS: Schemas['UpstreamProtocol'][] = [
  'vless',
  'shadowsocks',
  'vmess',
  'trojan',
  'wireguard',
  'socks',
  'http',
];

function validBase(protocol: Schemas['UpstreamProtocol'], port = '443') {
  return {
    ...createDefaultIngressState(protocol),
    host: '198.51.100.40',
    port,
    uuid: '11111111-2222-4333-8444-555555555555',
    sni: 'up.example.com',
    fp: 'firefox',
    alpn: 'h2,http/1.1',
    path: '/',
    wgAddress: '10.250.0.2/32',
    wgMtu: '1420',
  };
}

describe('ingressSerializer', () => {
  it('initializes strictly empty endpoint, port, UUID, SNI, and credential fields for every protocol (C3 fix)', () => {
    for (const proto of ALL_PROTOCOLS) {
      const def = createDefaultIngressState(proto);
      expect(def.host).toBe('');
      expect(def.port).toBe('');
      expect(def.uuid).toBe('');
      expect(def.sni).toBe('');
      expect(def.password).toBe('');
      expect(def.username).toBe('');
      expect(def.pbk).toBe('');
      expect(def.sid).toBe('');
      expect(def.wgPrivateKey).toBe('');
      expect(def.wgPublicKey).toBe('');
      expect(def.wgAddress).toBe('');
      expect(def.wgPresharedKey).toBe('');
      expect(getDefaultPortPlaceholder(proto)).toMatch(/^\d+$/);
    }
  });

  it('validates host and port bounds before serializing', () => {
    const emptyHost = validBase('vless');
    emptyHost.host = '   ';
    expect(serializeIngressConfig(emptyHost)).toEqual({ raw: '', error: 'Target host is required.' });

    const emptyPort = validBase('vless', '');
    expect(serializeIngressConfig(emptyPort)).toEqual({
      raw: '',
      error: 'Port must be between 1 and 65535.',
    });

    const badPort = validBase('vless', '70000');
    expect(serializeIngressConfig(badPort)).toEqual({ raw: '', error: 'Port must be between 1 and 65535.' });

    const sciPort = validBase('vless', '1e3');
    expect(serializeIngressConfig(sciPort)).toEqual({ raw: '', error: 'Port must be between 1 and 65535.' });

    const decimalPort = validBase('vless', '1.5');
    expect(serializeIngressConfig(decimalPort)).toEqual({
      raw: '',
      error: 'Port must be between 1 and 65535.',
    });
  });

  it('serializes all 7 supported gateway protocols and formats IPv6 brackets', () => {
    // 1. VLESS with REALITY + IPv6 + grpc
    const vless = validBase('vless');
    vless.host = '2001:db8::50';
    vless.security = 'reality';
    vless.transport = 'grpc';
    vless.serviceName = 'tun';
    vless.pbk = 'test-pbk';
    vless.sid = 'a1b2';
    vless.flow = 'xtls-rprx-vision';
    const vlessRes = serializeIngressConfig(vless);
    expect(vlessRes.error).toBeNull();
    expect(vlessRes.raw).toContain('@[2001:db8::50]:443?');
    expect(vlessRes.raw).toContain('security=reality');
    expect(vlessRes.raw).toContain('serviceName=tun');

    // 2. Shadowsocks
    const ss = validBase('shadowsocks', '8388');
    ss.password = 'ss-secret-key';
    const ssRes = serializeIngressConfig(ss);
    expect(ssRes.error).toBeNull();
    expect(ssRes.raw).toMatch(/^ss:\/\/[A-Za-z0-9+/=]+@198\.51\.100\.40:8388$/);

    // 3. VMess
    const vmess = validBase('vmess');
    vmess.transport = 'ws';
    const vmessRes = serializeIngressConfig(vmess);
    expect(vmessRes.error).toBeNull();
    expect(vmessRes.raw.startsWith('vmess://')).toBe(true);

    // 4. Trojan
    const trojan = validBase('trojan');
    trojan.password = 'trojan-pass';
    trojan.transport = 'ws';
    trojan.path = '/tr';
    const trojanRes = serializeIngressConfig(trojan);
    expect(trojanRes.error).toBeNull();
    expect(trojanRes.raw).toContain('trojan://trojan-pass@198.51.100.40:443?');

    // 5. WireGuard
    const wg = validBase('wireguard', '51820');
    wg.wgPrivateKey = 'wg-priv';
    wg.wgPublicKey = 'wg-pub';
    wg.wgPresharedKey = 'wg-psk';
    const wgRes = serializeIngressConfig(wg);
    expect(wgRes.error).toBeNull();
    expect(wgRes.raw).toContain('[Interface]');
    expect(wgRes.raw).toContain('PresharedKey = wg-psk');
    expect(wgRes.raw).toContain('Endpoint = 198.51.100.40:51820');

    // 6. SOCKS5 with & without auth
    const socks = validBase('socks');
    expect(serializeIngressConfig(socks).raw).toBe('socks5://198.51.100.40:443');
    socks.username = 'op';
    socks.password = 'pw';
    expect(serializeIngressConfig(socks).raw).toBe('socks5://op:pw@198.51.100.40:443');

    // 7. HTTP / HTTPS
    const http = validBase('http');
    http.httpScheme = 'https';
    const httpRes = serializeIngressConfig(http);
    expect(httpRes.error).toBeNull();
    expect(httpRes.raw).toContain('https://198.51.100.40:443?');
  });

  it('rejects protocol-specific invalid inputs (httpupgrade on vless, missing reality pbk, mismatched auth)', () => {
    const vlessHttpUpgrade = validBase('vless');
    vlessHttpUpgrade.transport = 'httpupgrade';
    expect(serializeIngressConfig(vlessHttpUpgrade).error).toMatch(/does not support httpupgrade/i);

    const vlessMissingPbk = validBase('vless');
    vlessMissingPbk.security = 'reality';
    expect(serializeIngressConfig(vlessMissingPbk).error).toMatch(/pbk/i);

    const vlessMissingUuid = validBase('vless');
    vlessMissingUuid.uuid = '';
    expect(serializeIngressConfig(vlessMissingUuid).error).toMatch(/UUID/i);

    const ssMissingPw = validBase('shadowsocks', '8388');
    expect(serializeIngressConfig(ssMissingPw).error).toMatch(/password/i);

    const wgMissingKey = validBase('wireguard', '51820');
    expect(serializeIngressConfig(wgMissingKey).error).toMatch(/PrivateKey/i);

    const socksOnlyPass = validBase('socks');
    socksOnlyPass.password = 'pw';
    expect(serializeIngressConfig(socksOnlyPass).error).toMatch(/requires a non-empty username/i);

    const httpOnlyUser = validBase('http');
    httpOnlyUser.username = 'op';
    expect(serializeIngressConfig(httpOnlyUser).error).toMatch(/requires a non-empty password/i);
  });

  it('parses all 7 gateway protocols back into IngressBuilderState for mode synchronization', () => {
    // 1. VLESS REALITY + IPv6 + fragment
    const vless = validBase('vless');
    vless.host = '2001:db8::50';
    vless.security = 'reality';
    vless.transport = 'grpc';
    vless.serviceName = 'tun';
    vless.pbk = 'test-pbk';
    vless.sid = 'a1b2';
    vless.flow = 'xtls-rprx-vision';
    const vlessRaw = `${serializeIngressConfig(vless).raw}#eu-vless`;
    const parsedVless = parseIngressConfig(vlessRaw);
    expect(parsedVless.ok).toBe(true);
    expect(parsedVless.fragmentName).toBe('eu-vless');
    expect(parsedVless.state).toMatchObject({
      protocol: 'vless',
      host: '2001:db8::50',
      port: '443',
      uuid: vless.uuid,
      security: 'reality',
      transport: 'grpc',
      serviceName: 'tun',
      pbk: 'test-pbk',
      sid: 'a1b2',
      flow: 'xtls-rprx-vision',
    });

    // 2. Shadowsocks SIP002, SIP022, and legacy base64
    const ss = validBase('shadowsocks', '8388');
    ss.password = 'ss:pass@word';
    const parsedSs = parseIngressConfig(`${serializeIngressConfig(ss).raw}#ss-node`);
    expect(parsedSs.ok).toBe(true);
    expect(parsedSs.fragmentName).toBe('ss-node');
    expect(parsedSs.state).toMatchObject({
      protocol: 'shadowsocks',
      cipher: '2022-blake3-aes-256-gcm',
      password: 'ss:pass@word',
      host: '198.51.100.40',
      port: '8388',
    });

    const sip022 = parseIngressConfig('ss://aes-256-gcm:my-secret@198.51.100.41:8388#sip022');
    expect(sip022.ok).toBe(true);
    expect(sip022.state).toMatchObject({
      protocol: 'shadowsocks',
      cipher: 'aes-256-gcm',
      password: 'my-secret',
      host: '198.51.100.41',
      port: '8388',
    });

    const legacyPayload = btoa('aes-128-gcm:legacy-pw@198.51.100.42:8388');
    const parsedLegacy = parseIngressConfig(`ss://${legacyPayload}#legacy-ss`);
    expect(parsedLegacy.ok).toBe(true);
    expect(parsedLegacy.state).toMatchObject({
      protocol: 'shadowsocks',
      cipher: 'aes-128-gcm',
      password: 'legacy-pw',
      host: '198.51.100.42',
      port: '8388',
    });

    // 3. VMess
    const vmess = validBase('vmess');
    vmess.transport = 'ws';
    const parsedVmess = parseIngressConfig(serializeIngressConfig(vmess).raw);
    expect(parsedVmess.ok).toBe(true);
    expect(parsedVmess.state).toMatchObject({
      protocol: 'vmess',
      host: '198.51.100.40',
      port: '443',
      uuid: vmess.uuid,
      transport: 'ws',
      security: 'tls',
      sni: 'up.example.com',
    });

    // 4. Trojan
    const trojan = validBase('trojan');
    trojan.password = 'tr-secret';
    const parsedTrojan = parseIngressConfig(`${serializeIngressConfig(trojan).raw}#tr-gw`);
    expect(parsedTrojan.ok).toBe(true);
    expect(parsedTrojan.fragmentName).toBe('tr-gw');
    expect(parsedTrojan.state).toMatchObject({
      protocol: 'trojan',
      host: '198.51.100.40',
      port: '443',
      password: 'tr-secret',
      sni: 'up.example.com',
      alpn: 'h2,http/1.1',
    });

    // 5. WireGuard INI
    const wg = validBase('wireguard', '51820');
    wg.wgPrivateKey = 'wg-priv';
    wg.wgPublicKey = 'wg-pub';
    wg.wgPresharedKey = 'wg-psk';
    const parsedWg = parseIngressConfig(serializeIngressConfig(wg).raw);
    expect(parsedWg.ok).toBe(true);
    expect(parsedWg.state).toMatchObject({
      protocol: 'wireguard',
      host: '198.51.100.40',
      port: '51820',
      wgPrivateKey: 'wg-priv',
      wgPublicKey: 'wg-pub',
      wgPresharedKey: 'wg-psk',
      wgAddress: '10.250.0.2/32',
      wgMtu: '1420',
    });

    // 6. SOCKS5 & SOCKS5H
    const socks = validBase('socks', '1080');
    socks.username = 'op';
    socks.password = 'pw';
    const parsedSocks = parseIngressConfig(serializeIngressConfig(socks).raw);
    expect(parsedSocks.ok).toBe(true);
    expect(parsedSocks.state).toMatchObject({
      protocol: 'socks',
      host: '198.51.100.40',
      port: '1080',
      username: 'op',
      password: 'pw',
    });

    const parsedSocks5h = parseIngressConfig('socks5h://op:pw@proxy.example.com:1080#Socks5hGW');
    expect(parsedSocks5h.ok).toBe(true);
    expect(parsedSocks5h.fragmentName).toBe('Socks5hGW');
    expect(parsedSocks5h.state).toMatchObject({
      protocol: 'socks',
      host: 'proxy.example.com',
      port: '1080',
      username: 'op',
      password: 'pw',
    });

    const parsedSocks5hAnon = parseIngressConfig('SOCKS5H://198.51.100.40:1080');
    expect(parsedSocks5hAnon.ok).toBe(true);
    expect(parsedSocks5hAnon.state).toMatchObject({
      protocol: 'socks',
      host: '198.51.100.40',
      port: '1080',
      username: '',
      password: '',
    });

    // 7. HTTPS proxy
    const http = validBase('http', '8443');
    http.httpScheme = 'https';
    const parsedHttp = parseIngressConfig(serializeIngressConfig(http).raw);
    expect(parsedHttp.ok).toBe(true);
    expect(parsedHttp.state).toMatchObject({
      protocol: 'http',
      httpScheme: 'https',
      host: '198.51.100.40',
      port: '8443',
      sni: 'up.example.com',
      fp: 'firefox',
    });
  });

  it('handles unsupported params and malformed inputs gracefully during parsing', () => {
    expect(parseIngressConfig('   ')).toEqual({ ok: false, error: 'empty' });
    expect(parseIngressConfig('not-a-valid-uri')).toEqual({ ok: false, error: 'unsupportedFormat' });
    expect(parseIngressConfig('ftp://example.com:21')).toEqual({ ok: false, error: 'unsupportedFormat' });
    expect(parseIngressConfig('socks5h://onlyuser@proxy.example.com:1080')).toEqual({
      ok: false,
      error: 'invalidConfig',
    });

    const withExtra = parseIngressConfig(
      'vless://11111111-2222-4333-8444-555555555555@198.51.100.40:443?type=xhttp&security=tls&sni=up.example.com&mode=packet-up',
    );
    expect(withExtra.ok).toBe(true);
    expect(withExtra.hasUnsupportedParams).toBe(true);

    const vlessWithAlpn = parseIngressConfig(
      'vless://11111111-2222-4333-8444-555555555555@198.51.100.40:443?type=tcp&security=tls&sni=up.example.com&alpn=h2',
    );
    expect(vlessWithAlpn.ok).toBe(true);
    expect(vlessWithAlpn.hasUnsupportedParams).toBe(true);

    const trojanNoTls = parseIngressConfig('trojan://secret@198.51.100.40:443?security=none');
    expect(trojanNoTls.ok).toBe(true);
    expect(trojanNoTls.hasUnsupportedParams).toBe(true);

    const vmessEmptyNet = btoa(
      JSON.stringify({
        v: '2',
        ps: 'vm-default-tcp',
        add: '198.51.100.40',
        port: '443',
        id: '11111111-2222-4333-8444-555555555555',
        net: '',
        tls: 'tls',
      }),
    );
    const parsedEmptyNet = parseIngressConfig(`vmess://${vmessEmptyNet}`);
    expect(parsedEmptyNet.ok).toBe(true);
    expect(parsedEmptyNet.state?.transport).toBe('tcp');
    expect(parsedEmptyNet.hasUnsupportedParams).toBeUndefined();
  });
});
