import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { ensureNodeRealityIdentity } from './ensureRealityIdentity';
import { nodesApi } from './nodes.queries';

function makeBaseNode(overrides: Partial<Schemas['NodeDTO']> = {}): Schemas['NodeDTO'] {
  return {
    id: 42,
    name: 'sb-relay-01',
    host_label_base: 'Relay 01',
    core_type: 'singbox',
    config_mode: 'managed',
    core_config: {},
    agent_addr: '10.250.0.42:9223',
    wg_ip: '10.250.0.42',
    public_ipv4: '198.51.100.42',
    public_ipv6: '2001:db8::42',
    publish_ipv6: false,
    public_domain: '',
    direct_port: 8443,
    transit_port: 8444,
    cover_tls_port: 9443,
    behind_sni_mux: false,
    exit_sni_mux: false,
    client_transport: 'xhttp',
    transit_transport: 'vision',
    reality_mode: 'self_steal',
    reality_dest: '',
    reality_sni: '',
    reality_public_key: '',
    reality_short_id: '',
    enabled: true,
    last_seen_at: null,
    last_error: '',
    last_config_hash: '',
    last_core_version: '',
    last_xray_version: '',
    ipv4_drift: false,
    ipv6_drift: false,
    dns_provider_id: null,
    dns_provider_meta: {},
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    ...overrides,
  };
}

describe('ensureNodeRealityIdentity', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('provisions missing keypair and fallback SNI for singbox and xray', async () => {
    const keygenSpy = vi.spyOn(nodesApi, 'realityKeygen').mockResolvedValue({
      private_key: 'example-priv-42',
      public_key: 'example-pub-42',
      short_id: 'a1b2c3d4',
    });
    const patched = makeBaseNode({
      reality_public_key: 'example-pub-42',
      reality_short_id: 'a1b2c3d4',
      reality_sni: 'sb-relay-01.example.com',
    });
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue(patched);

    const result = await ensureNodeRealityIdentity(42, 'singbox', makeBaseNode());
    expect(result).toEqual(patched);
    expect(keygenSpy).toHaveBeenCalledTimes(1);
    expect(patchSpy).toHaveBeenCalledWith(42, {
      reality_private_key: 'example-priv-42',
      reality_public_key: 'example-pub-42',
      reality_short_id: 'a1b2c3d4',
      reality_sni: 'sb-relay-01.example.com',
    });

    keygenSpy.mockClear();
    patchSpy.mockClear();

    const xrayNode = makeBaseNode({
      core_type: 'xray',
      public_domain: 'edge.example.com',
    });
    await ensureNodeRealityIdentity(42, 'xray', xrayNode);
    expect(keygenSpy).toHaveBeenCalledTimes(1);
    expect(patchSpy).toHaveBeenCalledWith(42, {
      reality_private_key: 'example-priv-42',
      reality_public_key: 'example-pub-42',
      reality_short_id: 'a1b2c3d4',
      reality_sni: 'edge.example.com',
    });
  });

  it('preserves existing keypair and only fills missing reality_sni', async () => {
    const keygenSpy = vi.spyOn(nodesApi, 'realityKeygen');
    const existing = makeBaseNode({
      reality_public_key: 'existing-pub',
      reality_short_id: 'deadbeef',
      reality_sni: '',
    });
    const patchSpy = vi.spyOn(nodesApi, 'patch').mockResolvedValue({
      ...existing,
      reality_sni: 'sb-relay-01.example.com',
    });

    await ensureNodeRealityIdentity(42, 'singbox', existing);
    expect(keygenSpy).not.toHaveBeenCalled();
    expect(patchSpy).toHaveBeenCalledWith(42, { reality_sni: 'sb-relay-01.example.com' });
  });

  it('skips non-REALITY cores and already-complete nodes', async () => {
    const keygenSpy = vi.spyOn(nodesApi, 'realityKeygen');
    const patchSpy = vi.spyOn(nodesApi, 'patch');

    const haproxyNode = makeBaseNode({ core_type: 'haproxy' });
    expect(await ensureNodeRealityIdentity(42, 'haproxy', haproxyNode)).toBe(haproxyNode);
    expect(await ensureNodeRealityIdentity(42, 'none', haproxyNode)).toBe(haproxyNode);

    const completeNode = makeBaseNode({
      reality_public_key: 'existing-pub',
      reality_sni: 'done.example.com',
    });
    expect(await ensureNodeRealityIdentity(42, 'singbox', completeNode)).toBe(completeNode);
    expect(await ensureNodeRealityIdentity(42, 'singbox', undefined)).toBeUndefined();

    expect(keygenSpy).not.toHaveBeenCalled();
    expect(patchSpy).not.toHaveBeenCalled();
  });

  it('fails open and returns original node when keygen or patch fails', async () => {
    vi.spyOn(nodesApi, 'realityKeygen').mockRejectedValue(new Error('network down'));
    const node = makeBaseNode();
    expect(await ensureNodeRealityIdentity(42, 'singbox', node)).toBe(node);
  });
});
