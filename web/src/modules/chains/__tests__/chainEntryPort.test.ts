import { describe, expect, it } from 'vitest';
import type { NodeDTO } from '@/api/types';
import {
  formatChainEntryPortSummary,
  resolveChainEntryPort,
  resolveHopDisplayPort,
} from '../model/chainEntryPort';
import { makeNode } from './fixtures';

describe('chainEntryPort', () => {
  it('resolves entry_port=0 to 443 default for Xray entry node', () => {
    const xrayEntry = makeNode({ id: 1, name: 'edge-xray-01', core_type: 'xray' });
    const nodesById = new Map<number, NodeDTO>([[1, xrayEntry]]);

    const info = resolveChainEntryPort({
      entryPort: 0,
      hops: [{ hop_order: 0, kind: 'node', node_id: 1 }],
      nodesById,
    });

    expect(info).toEqual({
      port: 443,
      isDefault: true,
      source: 'xray_default',
      entryNodeName: 'edge-xray-01',
    });
  });

  it('resolves entry_port=0 to HAProxy default_listen_port when configured on hop 0', () => {
    const haproxyEntry = makeNode({
      id: 2,
      name: 'relay-ha-01',
      core_type: 'haproxy',
      core_config: { default_listen_port: 8443, sni_routing_mode: 'auto' },
    });
    const nodesById = new Map<number, NodeDTO>([[2, haproxyEntry]]);

    const info = resolveChainEntryPort({
      entryPort: 0,
      hops: [
        { hop_order: 1, kind: 'node', node_id: 99 },
        { hop_order: 0, kind: 'node', node_id: 2 },
      ],
      nodesById,
    });

    expect(info).toEqual({
      port: 8443,
      isDefault: true,
      source: 'haproxy_default',
      entryNodeName: 'relay-ha-01',
    });
  });

  it('falls back to 443 default when hop 0 node is absent or HAProxy omits default_listen_port', () => {
    const haproxyNoPort = makeNode({
      id: 3,
      name: 'relay-ha-default',
      core_type: 'haproxy',
      core_config: {},
    });
    const nodesById = new Map<number, NodeDTO>([[3, haproxyNoPort]]);

    expect(
      resolveChainEntryPort({
        entryPort: 0,
        hops: [{ hop_order: 0, kind: 'node', node_id: 3 }],
        nodesById,
      }),
    ).toEqual({
      port: 443,
      isDefault: true,
      source: 'haproxy_default',
      entryNodeName: 'relay-ha-default',
    });

    expect(
      resolveChainEntryPort({
        entryPort: 0,
        hops: [{ hop_order: 0, kind: 'node', node_id: 999 }],
        nodesById,
      }),
    ).toEqual({
      port: 443,
      isDefault: true,
      source: 'xray_default',
      entryNodeName: null,
    });
  });

  it('marks positive entry_port (including explicit 443 and custom 10443) as custom', () => {
    const xrayEntry = makeNode({ id: 1, name: 'edge-xray-01', core_type: 'xray' });
    const nodesById = new Map<number, NodeDTO>([[1, xrayEntry]]);

    expect(
      resolveChainEntryPort({
        entryPort: 443,
        hops: [{ hop_order: 0, kind: 'node', node_id: 1 }],
        nodesById,
      }),
    ).toEqual({
      port: 443,
      isDefault: false,
      source: 'custom',
      entryNodeName: 'edge-xray-01',
    });

    expect(
      resolveChainEntryPort({
        entryPort: 10443,
        hops: [{ hop_order: 0, kind: 'node', node_id: 1 }],
        nodesById,
      }),
    ).toEqual({
      port: 10443,
      isDefault: false,
      source: 'custom',
      entryNodeName: 'edge-xray-01',
    });
  });

  it('formats unambiguous summary strings without :Auto', () => {
    expect(formatChainEntryPortSummary({ port: 443, isDefault: true }, 'default')).toBe(':443 (default)');
    expect(formatChainEntryPortSummary({ port: 8443, isDefault: true }, 'по умолч.')).toBe(
      ':8443 (по умолч.)',
    );
    expect(formatChainEntryPortSummary({ port: 8443, isDefault: false }, 'default')).toBe(':8443');
  });

  it('resolves per-hop display port for HAProxy default, explicit entry_port, and Xray entry/transit hops', () => {
    const haproxyCustom = makeNode({
      id: 10,
      name: 'ha-custom-8443',
      core_type: 'haproxy',
      core_config: { default_listen_port: 8443 },
    });
    const xrayNode = makeNode({
      id: 11,
      name: 'xray-node',
      core_type: 'xray',
      direct_port: 9443,
      transit_port: 8445,
    });

    expect(resolveHopDisplayPort({ node: haproxyCustom, hopIndex: 0, entryPort: 0 })).toEqual({
      port: 8443,
      isDefault: true,
    });
    expect(resolveHopDisplayPort({ node: haproxyCustom, hopIndex: 0, entryPort: 10443 })).toEqual({
      port: 10443,
      isDefault: false,
    });
    expect(resolveHopDisplayPort({ node: xrayNode, hopIndex: 0, entryPort: 0 })).toEqual({
      port: 9443,
      isDefault: false,
    });
    expect(resolveHopDisplayPort({ node: xrayNode, hopIndex: 1, entryPort: 0 })).toEqual({
      port: 8445,
      isDefault: false,
    });
  });
});
