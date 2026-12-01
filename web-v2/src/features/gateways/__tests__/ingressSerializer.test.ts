import { describe, expect, it } from 'vitest';
import { createDefaultIngressState, serializeIngressConfig } from '../ingressSerializer';

describe('ingressSerializer', () => {
  it('validates host and port bounds before serializing', () => {
    const emptyHost = createDefaultIngressState('vless');
    emptyHost.host = '   ';
    expect(serializeIngressConfig(emptyHost)).toEqual({ raw: '', error: 'Target host is required.' });

    const badPort = createDefaultIngressState('vless');
    badPort.port = '70000';
    expect(serializeIngressConfig(badPort)).toEqual({ raw: '', error: 'Port must be between 1 and 65535.' });

    const sciPort = createDefaultIngressState('vless');
    sciPort.port = '1e3';
    expect(serializeIngressConfig(sciPort)).toEqual({ raw: '', error: 'Port must be between 1 and 65535.' });

    const decimalPort = createDefaultIngressState('vless');
    decimalPort.port = '1.5';
    expect(serializeIngressConfig(decimalPort)).toEqual({
      raw: '',
      error: 'Port must be between 1 and 65535.',
    });
  });

  it('serializes all 7 supported gateway protocols and formats IPv6 brackets', () => {
    // 1. VLESS with REALITY + IPv6 + grpc
    const vless = createDefaultIngressState('vless');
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
    const ss = createDefaultIngressState('shadowsocks');
    ss.password = 'ss-secret-key';
    const ssRes = serializeIngressConfig(ss);
    expect(ssRes.error).toBeNull();
    expect(ssRes.raw).toMatch(/^ss:\/\/[A-Za-z0-9+/=]+@198\.51\.100\.40:8388$/);

    // 3. VMess
    const vmess = createDefaultIngressState('vmess');
    vmess.transport = 'ws';
    const vmessRes = serializeIngressConfig(vmess);
    expect(vmessRes.error).toBeNull();
    expect(vmessRes.raw.startsWith('vmess://')).toBe(true);

    // 4. Trojan
    const trojan = createDefaultIngressState('trojan');
    trojan.password = 'trojan-pass';
    trojan.transport = 'ws';
    trojan.path = '/tr';
    const trojanRes = serializeIngressConfig(trojan);
    expect(trojanRes.error).toBeNull();
    expect(trojanRes.raw).toContain('trojan://trojan-pass@198.51.100.40:443?');

    // 5. WireGuard
    const wg = createDefaultIngressState('wireguard');
    wg.wgPrivateKey = 'wg-priv';
    wg.wgPublicKey = 'wg-pub';
    wg.wgPresharedKey = 'wg-psk';
    const wgRes = serializeIngressConfig(wg);
    expect(wgRes.error).toBeNull();
    expect(wgRes.raw).toContain('[Interface]');
    expect(wgRes.raw).toContain('PresharedKey = wg-psk');
    expect(wgRes.raw).toContain('Endpoint = 198.51.100.40:51820');

    // 6. SOCKS5 with & without auth
    const socks = createDefaultIngressState('socks');
    expect(serializeIngressConfig(socks).raw).toBe('socks5://198.51.100.40:443');
    socks.username = 'op';
    socks.password = 'pw';
    expect(serializeIngressConfig(socks).raw).toBe('socks5://op:pw@198.51.100.40:443');

    // 7. HTTP / HTTPS
    const http = createDefaultIngressState('http');
    http.httpScheme = 'https';
    const httpRes = serializeIngressConfig(http);
    expect(httpRes.error).toBeNull();
    expect(httpRes.raw).toContain('https://198.51.100.40:443?');
  });

  it('rejects protocol-specific invalid inputs (httpupgrade on vless, missing reality pbk, mismatched auth)', () => {
    const vlessHttpUpgrade = createDefaultIngressState('vless');
    vlessHttpUpgrade.transport = 'httpupgrade';
    expect(serializeIngressConfig(vlessHttpUpgrade).error).toMatch(/does not support httpupgrade/i);

    const vlessMissingPbk = createDefaultIngressState('vless');
    vlessMissingPbk.security = 'reality';
    expect(serializeIngressConfig(vlessMissingPbk).error).toMatch(/pbk/i);

    const vlessMissingUuid = createDefaultIngressState('vless');
    vlessMissingUuid.uuid = '';
    expect(serializeIngressConfig(vlessMissingUuid).error).toMatch(/UUID/i);

    const ssMissingPw = createDefaultIngressState('shadowsocks');
    expect(serializeIngressConfig(ssMissingPw).error).toMatch(/password/i);

    const wgMissingKey = createDefaultIngressState('wireguard');
    expect(serializeIngressConfig(wgMissingKey).error).toMatch(/PrivateKey/i);

    const socksOnlyPass = createDefaultIngressState('socks');
    socksOnlyPass.password = 'pw';
    expect(serializeIngressConfig(socksOnlyPass).error).toMatch(/requires a non-empty username/i);

    const httpOnlyUser = createDefaultIngressState('http');
    httpOnlyUser.username = 'op';
    expect(serializeIngressConfig(httpOnlyUser).error).toMatch(/requires a non-empty password/i);
  });
});
