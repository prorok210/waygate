import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import { buildChainQuickPresetDraft, resolveChainQuickPreset } from '../model/chainQuickPresets';

const makeNode = (
  id: number,
  coreType: Schemas['NodeDTO']['core_type'],
  enabled = true,
): Schemas['NodeDTO'] =>
  ({
    id,
    name: `${coreType}-${id}`,
    core_type: coreType,
    enabled,
  }) as Schemas['NodeDTO'];

describe('chainQuickPresets', () => {
  it('resolves valid preset IDs and rejects unknown values', () => {
    expect(resolveChainQuickPreset('xray-reality')).toBe('xray-reality');
    expect(resolveChainQuickPreset('haproxy-xray-relay')).toBe('haproxy-xray-relay');
    expect(resolveChainQuickPreset('singbox-hy2-anytls')).toBe('singbox-hy2-anytls');
    expect(resolveChainQuickPreset('unknown')).toBeUndefined();
    expect(resolveChainQuickPreset(null)).toBeUndefined();
  });

  it('builds 1-hop Xray REALITY, 2-hop HAProxy -> Xray relay, and sing-box Hy2+AnyTLS drafts', () => {
    const nodes = [makeNode(1, 'xray'), makeNode(2, 'haproxy'), makeNode(3, 'singbox')];

    const xray = buildChainQuickPresetDraft('xray-reality', nodes, 1);
    expect(xray.hops).toHaveLength(1);
    expect(xray.hops[0]?.nodeId).toBe(1);
    expect(xray.egressMode).toBe('direct');

    const relay = buildChainQuickPresetDraft('haproxy-xray-relay', nodes, 2);
    expect(relay.hops).toHaveLength(2);
    expect(relay.hops[0]?.nodeId).toBe(2);
    expect(relay.hops[1]?.nodeId).toBe(1);

    const singbox = buildChainQuickPresetDraft('singbox-hy2-anytls', nodes, 3, 'Пользовательский заголовок');
    expect(singbox.hops).toHaveLength(1);
    expect(singbox.hops[0]?.nodeId).toBe(3);
    expect(singbox.label).toBe('Пользовательский заголовок');
  });
});
