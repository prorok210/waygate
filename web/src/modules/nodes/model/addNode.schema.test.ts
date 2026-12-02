import { describe, expect, it } from 'vitest';
import {
  ADD_NODE_DEFAULT_VALUES,
  EXTERNAL_DEST_REQUIRED_CODE,
  addNodeFormSchema,
  buildCreateNodePayload,
} from './addNode.schema';

describe('addNode.schema', () => {
  it('validates node name, RFC1918/ULA agent_addr, strict ports, short_id, external reality_dest, and metadata', () => {
    const bad = addNodeFormSchema.safeParse({
      ...ADD_NODE_DEFAULT_VALUES,
      name: 'bad node!',
      agentAddr: '198.51.100.10:9223',
      directPort: '1e3',
      transitPort: '0',
      coverTlsPort: '70000',
      realityMode: 'external',
      realityDest: '  ',
      realityShortId: 'abc',
      ipProviderMeta: { api_token: 'secret-value' },
    });

    expect(bad.success).toBe(false);
    if (!bad.success) {
      const byField = Object.fromEntries(bad.error.issues.map((i) => [i.path[0], i.message]));
      expect(byField.name).toMatch(/only contain letters/i);
      expect(byField.agentAddr).toMatch(/must be loopback.*or RFC 1918/i);
      expect(byField.directPort).toBe('Direct Port must be a whole integer between 1 and 65535.');
      expect(byField.transitPort).toBe('Transit Port must be a whole integer between 1 and 65535.');
      expect(byField.coverTlsPort).toBe('Cover TLS Port must be a whole integer between 1 and 65535.');
      expect(byField.realityDest).toBe(EXTERNAL_DEST_REQUIRED_CODE);
      expect(byField.realityShortId).toMatch(/even-length hex/i);
      expect(byField.ipProviderMeta).toMatch(/appears secret-bearing/i);
    }
  });

  it('skips xray-only checks for haproxy nodes and omits xray fields from payload', () => {
    const values = {
      ...ADD_NODE_DEFAULT_VALUES,
      coreType: 'haproxy' as const,
      name: 'relay-ha-01',
      agentAddr: '[fd00:db8::1]:9223',
      realityMode: 'external' as const,
      realityDest: '',
      realityShortId: 'invalid-short-id',
    };
    const parsed = addNodeFormSchema.safeParse(values);
    expect(parsed.success).toBe(true);
    if (parsed.success) {
      const payload = buildCreateNodePayload(parsed.data);
      expect(payload).toEqual({
        name: 'relay-ha-01',
        core_type: 'haproxy',
        agent_addr: '[fd00:db8::1]:9223',
        enabled: true,
        behind_sni_mux: false,
        publish_ipv6: false,
        direct_port: 8443,
        transit_port: 8444,
        cover_tls_port: 9443,
      });
      expect(payload.client_transport).toBeUndefined();
      expect(payload.reality_mode).toBeUndefined();
    }
  });

  it('maps extended ws client transport to xhttp on initial create payload and attaches provider IDs/meta', () => {
    const values = {
      ...ADD_NODE_DEFAULT_VALUES,
      name: '  exit-ws-01  ',
      agentAddr: ' 10.250.0.11:9223 ',
      clientTransport: 'ws' as const,
      ipProviderId: '5',
      ipProviderMeta: { server_id: '101' },
      publicIpv4: '198.51.100.11',
    };
    const parsed = addNodeFormSchema.safeParse(values);
    expect(parsed.success).toBe(true);
    if (parsed.success) {
      expect(buildCreateNodePayload(parsed.data)).toEqual({
        name: 'exit-ws-01',
        core_type: 'xray',
        agent_addr: '10.250.0.11:9223',
        enabled: true,
        behind_sni_mux: false,
        publish_ipv6: false,
        direct_port: 8443,
        transit_port: 8444,
        cover_tls_port: 9443,
        public_ipv4: '198.51.100.11',
        client_transport: 'xhttp',
        transit_transport: 'xhttp',
        reality_mode: 'self_steal',
        ip_provider_id: 5,
        ip_provider_meta: { server_id: '101' },
      });
    }
  });
});
