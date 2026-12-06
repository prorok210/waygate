import { describe, expect, it } from 'vitest';
import type { ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import {
  buildCreateProviderPayload,
  buildPatchProviderPayload,
  buildTestProviderPayload,
  createAddProviderFormSchema,
  createEditProviderDefaultValues,
  createEditProviderFormSchema,
  hasProviderConfigChanges,
  validateProviderConfigFields,
} from './provider.schema';

const SPRINTBOX_DESCRIPTOR: ProviderDescriptorDTO = {
  kind: 'sprintbox',
  display_name: 'Sprintbox',
  description: 'Sprintbox VDS provider',
  category: 'vm',
  source: 'builtin',
  fields: [
    { key: 'api_token', label: 'API Token', type: 'password', required: true, secret: true },
    {
      key: 'auth_scheme',
      label: 'Auth Scheme',
      type: 'select',
      required: false,
      secret: false,
      advanced: true,
      placeholder: 'Bearer',
      options: ['Bearer', 'Token'],
    },
    {
      key: 'base_url',
      label: 'API Base URL',
      type: 'text',
      required: false,
      secret: false,
      advanced: true,
      placeholder: 'https://cp.sprintbox.ru/api/v1',
    },
  ],
  node_fields: [{ key: 'server_id', label: 'Server ID', type: 'text', required: true, secret: false }],
  capabilities: {
    can_allocate_ip: true,
    can_rotate_ip: false,
    can_reboot_server: false,
    can_discover_servers: false,
    can_manage_dns: false,
    requires_manual_ip: false,
  },
};

const REQUIRED_SELECT_DESCRIPTOR: ProviderDescriptorDTO = {
  kind: 'example-vm',
  display_name: 'Example VM',
  description: 'Example plugin VM provider',
  category: 'vm',
  source: 'plugin',
  fields: [
    { key: 'api_token', label: 'API Token', type: 'password', required: true, secret: true },
    {
      key: 'region',
      label: 'Region',
      type: 'select',
      required: true,
      secret: false,
      options: ['eu-central', 'us-east'],
    },
  ],
  capabilities: {
    can_allocate_ip: true,
    can_rotate_ip: true,
    can_reboot_server: true,
    can_discover_servers: true,
    can_manage_dns: false,
    requires_manual_ip: false,
  },
};

const CLOUDFLARE_DESCRIPTOR: ProviderDescriptorDTO = {
  kind: 'cloudflare',
  display_name: 'Cloudflare DNS',
  description: 'Cloudflare DNS API v4',
  category: 'dns',
  source: 'builtin',
  fields: [
    { key: 'api_token', label: 'API Token', type: 'password', required: true, secret: true },
    { key: 'zone_id', label: 'Default Zone ID', type: 'text', required: false, secret: false },
  ],
  capabilities: {
    can_allocate_ip: false,
    can_rotate_ip: false,
    can_reboot_server: false,
    can_discover_servers: false,
    can_manage_dns: true,
    requires_manual_ip: false,
  },
};

describe('provider.schema', () => {
  describe('createAddProviderFormSchema', () => {
    it('validates required name, descriptor presence, and required dynamic fields', () => {
      const noDesc = createAddProviderFormSchema(undefined).safeParse({
        categoryFilter: 'all',
        selectedKind: '',
        name: '  ',
        configValues: {},
      });
      expect(noDesc.success).toBe(false);
      if (!noDesc.success) {
        expect(noDesc.error.issues.map((i) => i.message)).toEqual(['errNameRequired', 'errKindRequired']);
      }

      const missingSecret = createAddProviderFormSchema(SPRINTBOX_DESCRIPTOR).safeParse({
        categoryFilter: 'vm',
        selectedKind: 'sprintbox',
        name: 'sprintbox-prod',
        configValues: { api_token: '   ' },
      });
      expect(missingSecret.success).toBe(false);
      if (!missingSecret.success) {
        expect(missingSecret.error.issues).toEqual([
          expect.objectContaining({
            path: ['configValues', 'api_token'],
            message: 'errFieldRequired:API Token',
          }),
        ]);
      }
    });

    it('omits optional select defaults when untouched and initializes required selects cleanly', () => {
      const sbSchema = createAddProviderFormSchema(SPRINTBOX_DESCRIPTOR);
      const validOptional = sbSchema.safeParse({
        categoryFilter: 'all',
        selectedKind: 'sprintbox',
        name: '  sb-eu  ',
        configValues: { api_token: '  example-token  ' },
      });
      expect(validOptional.success).toBe(true);
      if (validOptional.success) {
        expect(buildCreateProviderPayload(validOptional.data, SPRINTBOX_DESCRIPTOR)).toEqual({
          name: 'sb-eu',
          kind: 'sprintbox',
          config: {
            api_token: 'example-token',
          },
        });
      }

      const reqSchema = createAddProviderFormSchema(REQUIRED_SELECT_DESCRIPTOR);
      const validRequired = reqSchema.safeParse({
        categoryFilter: 'vm',
        selectedKind: 'example-vm',
        name: 'example-eu',
        configValues: { api_token: 'example-token' },
      });
      expect(validRequired.success).toBe(true);
      if (validRequired.success) {
        expect(buildCreateProviderPayload(validRequired.data, REQUIRED_SELECT_DESCRIPTOR)).toEqual({
          name: 'example-eu',
          kind: 'example-vm',
          config: {
            api_token: 'example-token',
            region: 'eu-central',
          },
        });
      }
    });
  });

  describe('edit and test payload builders', () => {
    const EXISTING_CF: ProviderDTO = {
      id: 2,
      name: 'cf-dns',
      kind: 'cloudflare',
      category: 'dns',
      configured_keys: ['api_token', 'zone_id'],
      public_config: { zone_id: 'zone-example-001' },
      created_at: '2026-11-10T08:15:00Z',
      updated_at: '2026-12-01T12:05:00Z',
    };

    it('prefills public_config, leaves configured secrets empty, and allows rename without re-entering secrets', () => {
      const defaults = createEditProviderDefaultValues(EXISTING_CF, CLOUDFLARE_DESCRIPTOR);
      expect(defaults).toEqual({
        name: 'cf-dns',
        configValues: {
          api_token: '',
          zone_id: 'zone-example-001',
        },
      });

      const schema = createEditProviderFormSchema(CLOUDFLARE_DESCRIPTOR, EXISTING_CF.configured_keys);
      const emptyName = schema.safeParse({ name: '   ', configValues: defaults.configValues });
      expect(emptyName.success).toBe(false);

      const renameOnly = schema.safeParse({ name: 'cf-dns-renamed', configValues: defaults.configValues });
      expect(renameOnly.success).toBe(true);
      if (renameOnly.success) {
        expect(hasProviderConfigChanges(renameOnly.data, EXISTING_CF, CLOUDFLARE_DESCRIPTOR)).toBe(false);
        expect(buildPatchProviderPayload(renameOnly.data, EXISTING_CF, CLOUDFLARE_DESCRIPTOR)).toEqual({
          name: 'cf-dns-renamed',
        });
      }
    });

    it('includes config only when non-secret fields change or secret is rotated, and clears emptied non-secret fields', () => {
      const clearedZonePayload = buildPatchProviderPayload(
        {
          name: 'cf-dns',
          configValues: { api_token: '', zone_id: '   ' },
        },
        EXISTING_CF,
        CLOUDFLARE_DESCRIPTOR,
      );
      expect(clearedZonePayload).toEqual({
        name: 'cf-dns',
        config: {},
      });

      const rotatedSecretPayload = buildPatchProviderPayload(
        {
          name: 'cf-dns-v2',
          configValues: { api_token: '  cf-new-secret  ', zone_id: 'zone-example-002' },
        },
        EXISTING_CF,
        CLOUDFLARE_DESCRIPTOR,
      );
      expect(rotatedSecretPayload).toEqual({
        name: 'cf-dns-v2',
        config: {
          api_token: 'cf-new-secret',
          zone_id: 'zone-example-002',
        },
      });
    });

    it('validates candidate config fields and builds TestProviderRequest with optional provider_id', () => {
      expect(validateProviderConfigFields(CLOUDFLARE_DESCRIPTOR, { api_token: '' })).toEqual({
        api_token: 'errFieldRequired:API Token',
      });
      expect(
        validateProviderConfigFields(
          CLOUDFLARE_DESCRIPTOR,
          { api_token: '', zone_id: 'zone-example-001' },
          { configuredKeys: ['api_token'], preserveConfiguredSecrets: true },
        ),
      ).toEqual({});

      expect(
        buildTestProviderPayload({
          kind: 'cloudflare',
          descriptor: CLOUDFLARE_DESCRIPTOR,
          configValues: { api_token: '', zone_id: 'zone-example-002' },
          providerId: 2,
        }),
      ).toEqual({
        kind: 'cloudflare',
        config: { zone_id: 'zone-example-002' },
        provider_id: 2,
      });
    });
  });
});
