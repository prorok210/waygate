import { describe, expect, it } from 'vitest';
import type { CloudServerDTO } from '@/api/types';
import {
  applyCloudServerToMeta,
  buildBoundServerMap,
  filterCloudServers,
  findMatchingCloudServerByIP,
  formatCloudVmStatusLabel,
  getCloudVmStatusTone,
  getMissingServerIpsPatch,
} from './serverDiscovery';

const SAMPLE_SERVERS: CloudServerDTO[] = [
  {
    id: '1001',
    name: 'edge-de-1',
    status: 'running',
    datacenter: 'fsn1-dc14',
    location: 'fsn1',
    server_type: 'cpx11',
    public_ipv4: '198.51.100.10',
    public_ipv6: '2001:db8::10',
    primary_ipv4_id: '501',
    primary_ipv6_id: '502',
  },
  {
    id: '1002',
    name: 'relay-nl-2',
    status: 'off',
    datacenter: 'nbg1-dc3',
    location: 'nbg1',
    server_type: 'cx22',
    public_ipv4: '203.0.113.20',
  },
];

describe('serverDiscovery model helpers', () => {
  it('matches server by IPv4 first then IPv6', () => {
    expect(findMatchingCloudServerByIP(SAMPLE_SERVERS, '198.51.100.10')?.id).toBe('1001');
    expect(findMatchingCloudServerByIP(SAMPLE_SERVERS, ' 203.0.113.20 ')?.id).toBe('1002');
    expect(findMatchingCloudServerByIP(SAMPLE_SERVERS, '', '2001:DB8::10')?.id).toBe('1001');
    expect(findMatchingCloudServerByIP(SAMPLE_SERVERS, '192.0.2.99')).toBeNull();
  });

  it('fills ip_provider_meta and strips stale derived keys while keeping unrelated keys', () => {
    const withFirst = applyCloudServerToMeta(
      { ip_type: 'primary', datacenter: 'old-dc' },
      SAMPLE_SERVERS[0]!,
    );
    expect(withFirst).toEqual({
      ip_type: 'primary',
      server_id: '1001',
      datacenter: 'fsn1-dc14',
      home_location: 'fsn1',
      primary_ip_id_ipv4: '501',
      primary_ip_id_ipv6: '502',
    });

    const withSecond = applyCloudServerToMeta(withFirst, SAMPLE_SERVERS[1]!);
    expect(withSecond).toEqual({
      ip_type: 'primary',
      server_id: '1002',
      datacenter: 'nbg1-dc3',
      home_location: 'nbg1',
    });
  });

  it('filters servers across name, id, ip, and location', () => {
    expect(filterCloudServers(SAMPLE_SERVERS, '')).toHaveLength(2);
    expect(filterCloudServers(SAMPLE_SERVERS, '203.0.113')).toEqual([SAMPLE_SERVERS[1]]);
    expect(filterCloudServers(SAMPLE_SERVERS, 'fsn1')).toEqual([SAMPLE_SERVERS[0]]);
    expect(filterCloudServers(SAMPLE_SERVERS, 'unknown')).toHaveLength(0);
  });

  it('computes missing IP prefill patch without overwriting populated fields', () => {
    expect(getMissingServerIpsPatch(SAMPLE_SERVERS[0], '', '')).toEqual({
      public_ipv4: '198.51.100.10',
      public_ipv6: '2001:db8::10',
    });
    expect(getMissingServerIpsPatch(SAMPLE_SERVERS[0], '192.0.2.5', '')).toEqual({
      public_ipv6: '2001:db8::10',
    });
    expect(getMissingServerIpsPatch(SAMPLE_SERVERS[0], '192.0.2.5', '2001:db8::99')).toBeNull();
  });

  it('maps cloud VM statuses to status tones', () => {
    expect(getCloudVmStatusTone('running')).toBe('ok');
    expect(getCloudVmStatusTone('active')).toBe('ok');
    expect(getCloudVmStatusTone('off')).toBe('crit');
    expect(getCloudVmStatusTone('stopped')).toBe('crit');
    expect(getCloudVmStatusTone('suspended')).toBe('crit');
    expect(getCloudVmStatusTone('archived')).toBe('crit');
    expect(getCloudVmStatusTone('error')).toBe('crit');
    expect(getCloudVmStatusTone('starting')).toBe('info');
    expect(getCloudVmStatusTone('provisioning')).toBe('info');
    expect(getCloudVmStatusTone('reinstalling')).toBe('info');
    expect(getCloudVmStatusTone('stopping')).toBe('warn');
    expect(getCloudVmStatusTone('rebooting')).toBe('warn');
    expect(getCloudVmStatusTone('unknown')).toBe('muted');
  });

  it('formats known cloud VM statuses via i18n keys and preserves custom statuses', () => {
    const t = ((key: string) => key) as Parameters<typeof formatCloudVmStatusLabel>[1];
    for (const status of [
      'active',
      'rebooting',
      'reinstalling',
      'provisioning',
      'suspended',
      'archived',
      'error',
    ]) {
      expect(formatCloudVmStatusLabel(status, t)).toBe(`nodes.cloudStatus.statusLabels.${status}`);
    }
    expect(formatCloudVmStatusLabel('custom_state', t)).toBe('custom_state');
    expect(formatCloudVmStatusLabel(undefined, t)).toBe('nodes.cloudStatus.statusLabels.unknown');
  });

  it('merges backend CloudServerDTO bound_node_id metadata and respects excludeNodeId', () => {
    const serversWithBinding: CloudServerDTO[] = [
      { ...SAMPLE_SERVERS[0]!, bound_node_id: 7, bound_node_name: 'edge-eu-07' },
      { ...SAMPLE_SERVERS[1]!, bound_node_id: 9, bound_node_name: 'relay-nl-09' },
    ];

    const allBound = buildBoundServerMap([], 1, undefined, serversWithBinding);
    expect(allBound.get('1001')).toEqual({ nodeId: 7, nodeName: 'edge-eu-07' });
    expect(allBound.get('1002')).toEqual({ nodeId: 9, nodeName: 'relay-nl-09' });

    const excludingSelf = buildBoundServerMap([], 1, 7, serversWithBinding);
    expect(excludingSelf.has('1001')).toBe(false);
    expect(excludingSelf.get('1002')).toEqual({ nodeId: 9, nodeName: 'relay-nl-09' });
  });
});
