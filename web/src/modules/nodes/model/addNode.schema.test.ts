import { describe, expect, it } from 'vitest';
import {
  ADD_NODE_DEFAULT_VALUES,
  addNodeFormSchema,
  buildCreateJoinTokenPayload,
  buildCreateNodePayload,
  buildNodePresetSummaryEntries,
} from './addNode.schema';

describe('addNode.schema (agent-first)', () => {
  it('validates node name, agent_addr, and secret-free provider metadata', () => {
    const bad = addNodeFormSchema.safeParse({
      ...ADD_NODE_DEFAULT_VALUES,
      name: 'bad node!',
      agentAddr: '0.0.0.0:9223',
      ipProviderMeta: { api_token: 'secret-value' },
      dnsProviderMeta: { zone: 'Bearer secret-token' },
    });

    expect(bad.success).toBe(false);
    if (!bad.success) {
      const byField = Object.fromEntries(bad.error.issues.map((i) => [i.path[0], i.message]));
      expect(byField.name).toMatch(/only contain letters/i);
      expect(byField.agentAddr).toMatch(/cannot be wildcard/i);
      expect(byField.ipProviderMeta).toMatch(/appears secret-bearing/i);
      expect(byField.dnsProviderMeta).toMatch(/credential or URI secret/i);
    }
  });

  it('creates minimal agent-first payload with core_type="none" and no core-specific fields', () => {
    const values = {
      ...ADD_NODE_DEFAULT_VALUES,
      name: '  agent-host-01  ',
      agentAddr: ' [fd00:db8::1]:9223 ',
    };
    const parsed = addNodeFormSchema.safeParse(values);
    expect(parsed.success).toBe(true);
    if (parsed.success) {
      const payload = buildCreateNodePayload(parsed.data);
      expect(payload).toEqual({
        name: 'agent-host-01',
        core_type: 'none',
        agent_addr: '[fd00:db8::1]:9223',
        enabled: true,
      });
      expect(payload.direct_port).toBeUndefined();
      expect(payload.client_transport).toBeUndefined();
      expect(payload.reality_mode).toBeUndefined();
    }
  });

  it('attaches optional network endpoints and provider IDs/metadata cleanly', () => {
    const values = {
      ...ADD_NODE_DEFAULT_VALUES,
      name: 'edge-eu-01',
      hostLabelBase: 'DE Edge',
      agentAddr: '10.250.0.11:9223',
      wgIp: '10.250.0.11',
      publicDomain: 'edge-eu-01.example.com',
      publicIpv4: '198.51.100.11',
      publicIpv6: '2001:db8::11',
      enabled: false,
      ipProviderId: '5',
      dnsProviderId: '9',
      ipProviderMeta: { server_id: '101' },
      dnsProviderMeta: { zone_id: 'z-1' },
    };
    const parsed = addNodeFormSchema.safeParse(values);
    expect(parsed.success).toBe(true);
    if (parsed.success) {
      expect(buildCreateNodePayload(parsed.data)).toEqual({
        name: 'edge-eu-01',
        host_label_base: 'DE Edge',
        core_type: 'none',
        agent_addr: '10.250.0.11:9223',
        wg_ip: '10.250.0.11',
        public_domain: 'edge-eu-01.example.com',
        public_ipv4: '198.51.100.11',
        public_ipv6: '2001:db8::11',
        enabled: false,
        ip_provider_id: 5,
        dns_provider_id: 9,
        ip_provider_meta: { server_id: '101' },
        dns_provider_meta: { zone_id: 'z-1' },
      });
    }
  });

  it('builds reverse join-token preset payload cleanly and deduplicates DNS-managed domain summary chips', () => {
    const values = {
      ...ADD_NODE_DEFAULT_VALUES,
      name: '  rev-fi-01  ',
      hostLabelBase: 'Finland',
      publicDomain: 'fi1.example.com',
      publicIpv4: '198.51.100.51',
      publicIpv6: '2001:db8::51',
      enabled: false,
      ipProviderId: '1',
      ipProviderMeta: { server_id: '100401', empty: '   ' },
      dnsProviderId: '3',
      dnsProviderMeta: { zone_id: 'z-1', record_name: 'fi1.example.com', proxied: 'true' },
    };

    expect(buildCreateJoinTokenPayload(values)).toEqual({
      node_name: 'rev-fi-01',
      host_label_base: 'Finland',
      public_domain: 'fi1.example.com',
      public_ipv4: '198.51.100.51',
      public_ipv6: '2001:db8::51',
      enabled: false,
      ip_provider_id: 1,
      ip_provider_meta: { server_id: '100401' },
      dns_provider_id: 3,
      dns_provider_meta: { zone_id: 'z-1', record_name: 'fi1.example.com', proxied: 'true' },
    });

    const summary = buildNodePresetSummaryEntries(values, {
      ipProviderName: 'hetzner-prod',
      matchedServerName: 'edge-fi-05-vm',
      dnsProviderName: 'cf-dns',
    });
    expect(summary).toEqual([
      { kind: 'label', value: 'Finland' },
      { kind: 'vmServer', value: 'hetzner-prod', secondary: 'edge-fi-05-vm' },
      { kind: 'dnsRecord', value: 'fi1.example.com' },
      { kind: 'disabled' },
    ]);

    const manualSummary = buildNodePresetSummaryEntries(
      {
        ...ADD_NODE_DEFAULT_VALUES,
        publicIpv4: '198.51.100.51',
        publicIpv6: '2001:db8::51',
      },
      {},
    );
    expect(manualSummary).toEqual([
      { kind: 'ipv4', value: '198.51.100.51' },
      { kind: 'ipv6', value: '2001:db8::51' },
    ]);
  });
});
