import { describe, expect, it } from 'vitest';
import {
  buildCoreQuickPresetConfig,
  resolveCoreQuickPreset,
  resolveMatchingCoreQuickPreset,
} from '../model/coreQuickPresets';
import { parseSingboxClientInbounds } from '../model/singboxModel';

describe('coreQuickPresets', () => {
  it('resolves supported core quick preset IDs', () => {
    expect(resolveCoreQuickPreset('xray-reality')).toBe('xray-reality');
    expect(resolveCoreQuickPreset('haproxy-relay')).toBe('haproxy-relay');
    expect(resolveCoreQuickPreset('singbox-hy2-anytls')).toBe('singbox-hy2-anytls');
    expect(resolveCoreQuickPreset('invalid')).toBeUndefined();
  });

  it('matches presets strictly to their target driver', () => {
    expect(resolveMatchingCoreQuickPreset('xray-reality', 'xray')).toBe('xray-reality');
    expect(resolveMatchingCoreQuickPreset('xray-reality', 'singbox')).toBeUndefined();
    expect(resolveMatchingCoreQuickPreset('singbox-hy2-anytls', 'xray')).toBeUndefined();
    expect(resolveMatchingCoreQuickPreset('haproxy-relay', 'haproxy')).toBe('haproxy-relay');
  });

  it('builds valid managed preset configs for Xray, HAProxy, and sing-box', () => {
    const xray = buildCoreQuickPresetConfig('xray-reality', { direct_port: 8443 });
    expect(xray.direct_port).toBe(443);
    expect(xray.listen_port).toBeUndefined();
    expect(xray.security_mode).toBe('reality');
    expect(xray.client_transport).toBe('xhttp');

    const haproxy = buildCoreQuickPresetConfig('haproxy-relay');
    expect(haproxy.default_listen_port).toBe(443);

    const singbox = buildCoreQuickPresetConfig('singbox-hy2-anytls');
    const inbounds = parseSingboxClientInbounds(singbox);
    expect(inbounds.map((ib) => ib.protocol)).toEqual(['hysteria2', 'anytls']);
    expect(inbounds.map((ib) => ib.port)).toEqual([443, 8443]);
  });
});
