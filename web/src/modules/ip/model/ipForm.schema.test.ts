import { describe, expect, it } from 'vitest';
import type { ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import {
  buildOneClickRotatePayload,
  buildPlanRotationPayload,
  createOneClickRotateDefaultValues,
  createPlanRotationDefaultValues,
  createPlanRotationFormSchema,
  oneClickRotateFormSchema,
} from './ipForm.schema';

const VM_PROVIDERS: ProviderDTO[] = [
  {
    id: 2,
    name: 'hetzner-eu',
    kind: 'hetzner',
    category: 'vm',
    configured_keys: ['api_token'],
    public_config: {},
    created_at: '2026-11-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
  {
    id: 4,
    name: 'manual-plugin-vm',
    kind: 'custom-manual',
    category: 'vm',
    configured_keys: [],
    public_config: {},
    created_at: '2026-11-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
];

const DESCRIPTOR_MAP = new Map<string, ProviderDescriptorDTO>([
  [
    'hetzner',
    {
      kind: 'hetzner',
      display_name: 'Hetzner Cloud',
      description: 'Hetzner',
      category: 'vm',
      source: 'builtin',
      fields: [],
      capabilities: {
        can_allocate_ip: true,
        can_rotate_ip: true,
        can_reboot_server: true,
        can_discover_servers: true,
        can_manage_dns: false,
        requires_manual_ip: false,
      },
    },
  ],
  [
    'custom-manual',
    {
      kind: 'custom-manual',
      display_name: 'Custom Manual',
      description: 'Plugin manual IP workflow',
      category: 'vm',
      source: 'plugin',
      fields: [],
      capabilities: {
        can_allocate_ip: false,
        can_rotate_ip: false,
        can_reboot_server: false,
        can_discover_servers: false,
        can_manage_dns: false,
        requires_manual_ip: true,
      },
    },
  ],
]);

describe('ipForm.schema', () => {
  describe('oneClickRotateFormSchema', () => {
    it('requires a positive numeric nodeId and builds target payload', () => {
      const invalid = oneClickRotateFormSchema.safeParse(createOneClickRotateDefaultValues(null));
      expect(invalid.success).toBe(false);
      if (!invalid.success) {
        expect(invalid.error.issues).toEqual([
          expect.objectContaining({ path: ['nodeId'], message: 'valNodeRequired' }),
        ]);
      }

      const valid = oneClickRotateFormSchema.safeParse({ nodeId: '3', family: 'ipv6' });
      expect(valid.success).toBe(true);
      if (valid.success) {
        expect(buildOneClickRotatePayload(valid.data)).toEqual({
          targetNodeId: 3,
          targetFamily: 'ipv6',
        });
      }
    });
  });

  describe('createPlanRotationFormSchema', () => {
    it('rejects missing node, missing IP target, missing provider for allocation, and unsupported provider', () => {
      const schema = createPlanRotationFormSchema(VM_PROVIDERS, DESCRIPTOR_MAP);
      const defaults = createPlanRotationDefaultValues(null);

      const empty = schema.safeParse(defaults);
      expect(empty.success).toBe(false);
      if (!empty.success) {
        expect(empty.error.issues.map((i) => i.message)).toEqual(['valNodeRequired', 'valTargetRequired']);
      }

      const missingProv = schema.safeParse({ ...defaults, nodeId: '3', allocateIpv4: true });
      expect(missingProv.success).toBe(false);
      if (!missingProv.success) {
        expect(missingProv.error.issues).toEqual([
          expect.objectContaining({ path: ['providerId'], message: 'valProviderRequired' }),
        ]);
      }

      const unsupported = schema.safeParse({
        ...defaults,
        nodeId: '3',
        providerId: '4',
        allocateIpv4: true,
      });
      expect(unsupported.success).toBe(false);
      if (!unsupported.success) {
        expect(unsupported.error.issues).toEqual([
          expect.objectContaining({
            path: ['providerId'],
            message: 'valProviderUnsupported:manual-plugin-vm',
          }),
        ]);
      }
    });

    it('builds manual and auto-allocated payloads cleanly', () => {
      const schema = createPlanRotationFormSchema(VM_PROVIDERS, DESCRIPTOR_MAP);

      const manual = schema.safeParse({
        ...createPlanRotationDefaultValues(3),
        providerId: '4',
        newIpv4: ' 203.0.113.109 ',
      });
      expect(manual.success).toBe(true);
      if (manual.success) {
        expect(buildPlanRotationPayload(manual.data)).toEqual({
          node_id: 3,
          provider_id: 4,
          new_ipv4: '203.0.113.109',
        });
      }

      const allocated = schema.safeParse({
        ...createPlanRotationDefaultValues(3),
        providerId: '2',
        dnsProviderId: '5',
        domain: ' edge.example.com ',
        allocateIpv4: true,
        allocateIpv6: true,
      });
      expect(allocated.success).toBe(true);
      if (allocated.success) {
        expect(buildPlanRotationPayload(allocated.data)).toEqual({
          node_id: 3,
          provider_id: 2,
          dns_provider_id: 5,
          domain: 'edge.example.com',
          allocate_ipv4: true,
          allocate_ipv6: true,
        });
      }
    });
  });
});
