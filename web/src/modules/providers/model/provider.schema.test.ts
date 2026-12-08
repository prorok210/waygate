import { describe, expect, it } from 'vitest';
import type { ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import {
  buildCreateProviderPayload,
  buildListProviderZonesPayload,
  buildPatchProviderPayload,
  buildTestProviderPayload,
  createEditProviderDefaultValues,
  createEditProviderFormSchema,
  createProviderConfigDefaultValues,
  createProviderConfigFormSchema,
  hasProviderConfigChanges,
  validateProviderConfigFields,
} from './provider.schema';

const SPRINTBOX_DESCRIPTOR: ProviderDescriptorDTO = {
  kind: 'sprintbox',
  display_name: 'Sprintbox',
  description: 'Sprintbox official API VM discovery and reboot (manual IP updates).',
  category: 'vm',
  source: 'builtin',
  fields: [
    {
      key: 'auth_login',
      label: 'Account Login (AUTH-LOGIN)',
      type: 'text',
      required: true,
      secret: false,
      placeholder: 'a123456',
    },
    { key: 'auth_key', label: 'API Key (AUTH-KEY)', type: 'password', required: true, secret: true },
    {
      key: 'base_url',
      label: 'API Base URL',
      type: 'text',
      required: false,
      secret: false,
      advanced: true,
      placeholder: 'https://api.from.sh/sprintbox',
    },
  ],
  node_fields: [{ key: 'server_id', label: 'Box Name', type: 'text', required: true, secret: false }],
  capabilities: {
    can_allocate_ip: false,
    can_rotate_ip: false,
    can_reboot_server: true,
    can_discover_servers: true,
    can_manage_dns: false,
    requires_manual_ip: true,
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
  describe('createProviderConfigFormSchema', () => {
    it('validates descriptor presence and required dynamic fields while keeping name optional', () => {
      const noDesc = createProviderConfigFormSchema(undefined).safeParse({
        name: '  ',
        configValues: {},
      });
      expect(noDesc.success).toBe(false);
      if (!noDesc.success) {
        expect(noDesc.error.issues.map((i) => i.message)).toEqual(['errKindRequired']);
      }

      const missingSecret = createProviderConfigFormSchema(SPRINTBOX_DESCRIPTOR).safeParse({
        name: '   ',
        configValues: { auth_login: 'a123456', auth_key: '   ' },
      });
      expect(missingSecret.success).toBe(false);
      if (!missingSecret.success) {
        expect(missingSecret.error.issues).toEqual([
          expect.objectContaining({
            path: ['configValues', 'auth_key'],
            message: 'errFieldRequired:API Key (AUTH-KEY)',
          }),
        ]);
      }

      const validBlankName = createProviderConfigFormSchema(SPRINTBOX_DESCRIPTOR).safeParse({
        name: '   ',
        configValues: { auth_login: 'a123456', auth_key: 'example-key' },
      });
      expect(validBlankName.success).toBe(true);
      if (validBlankName.success) {
        expect(buildCreateProviderPayload(validBlankName.data, SPRINTBOX_DESCRIPTOR)).toEqual({
          kind: 'sprintbox',
          config: { auth_login: 'a123456', auth_key: 'example-key' },
        });
      }
    });

    it('builds list-zones payload with token/base_url or stored provider_id', () => {
      expect(
        buildListProviderZonesPayload({
          kind: 'cloudflare',
          apiToken: '  cf-tok  ',
          baseUrl: '  https://cf.example.com/client/v4  ',
        }),
      ).toEqual({
        kind: 'cloudflare',
        config: {
          api_token: 'cf-tok',
          base_url: 'https://cf.example.com/client/v4',
        },
      });

      expect(
        buildListProviderZonesPayload({
          kind: 'cloudflare',
          providerId: 2,
        }),
      ).toEqual({
        kind: 'cloudflare',
        provider_id: 2,
      });
    });

    it('initializes defaults cleanly and omits optional select defaults when untouched', () => {
      expect(createProviderConfigDefaultValues(REQUIRED_SELECT_DESCRIPTOR)).toEqual({
        name: '',
        configValues: {
          api_token: '',
          region: 'eu-central',
        },
      });

      const sbSchema = createProviderConfigFormSchema(SPRINTBOX_DESCRIPTOR);
      const validOptional = sbSchema.safeParse({
        name: '  sb-eu  ',
        configValues: { auth_login: '  a123456  ', auth_key: '  example-key  ' },
      });
      expect(validOptional.success).toBe(true);
      if (validOptional.success) {
        expect(buildCreateProviderPayload(validOptional.data, SPRINTBOX_DESCRIPTOR)).toEqual({
          name: 'sb-eu',
          kind: 'sprintbox',
          config: {
            auth_login: 'a123456',
            auth_key: 'example-key',
          },
        });
      }

      const reqSchema = createProviderConfigFormSchema(REQUIRED_SELECT_DESCRIPTOR);
      const validRequired = reqSchema.safeParse({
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

    it('includes partial config delta only for changed fields, sends empty string to clear fields, and omits untouched secrets/non-secrets', () => {
      const existingWithBaseUrl: ProviderDTO = {
        ...EXISTING_CF,
        configured_keys: ['api_token', 'base_url', 'zone_id'],
        public_config: {
          zone_id: 'zone-example-001',
          base_url: 'https://cf.example.com/client/v4',
        },
      };
      const cfWithBaseUrl: ProviderDescriptorDTO = {
        ...CLOUDFLARE_DESCRIPTOR,
        fields: [
          ...CLOUDFLARE_DESCRIPTOR.fields,
          {
            key: 'base_url',
            label: 'API Base URL',
            type: 'text',
            required: false,
            secret: false,
            advanced: true,
          },
        ],
      };

      const clearedZonePayload = buildPatchProviderPayload(
        {
          name: 'cf-dns',
          configValues: {
            api_token: '   ',
            zone_id: '   ',
            base_url: 'https://cf.example.com/client/v4',
          },
        },
        existingWithBaseUrl,
        cfWithBaseUrl,
      );
      expect(clearedZonePayload).toEqual({
        name: 'cf-dns',
        config: { zone_id: '' },
      });

      const rotatedSecretPayload = buildPatchProviderPayload(
        {
          name: 'cf-dns-v2',
          configValues: {
            api_token: '  cf-new-secret  ',
            zone_id: 'zone-example-002',
            base_url: 'https://cf.example.com/client/v4',
          },
        },
        existingWithBaseUrl,
        cfWithBaseUrl,
      );
      expect(rotatedSecretPayload).toEqual({
        name: 'cf-dns-v2',
        config: {
          api_token: 'cf-new-secret',
          zone_id: 'zone-example-002',
        },
      });
    });

    it('validates candidate config fields and builds TestProviderRequest with optional provider_id and explicit clears', () => {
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
          existingPublicConfig: { zone_id: 'zone-example-001' },
        }),
      ).toEqual({
        kind: 'cloudflare',
        config: { zone_id: 'zone-example-002' },
        provider_id: 2,
      });

      expect(
        buildTestProviderPayload({
          kind: 'cloudflare',
          descriptor: CLOUDFLARE_DESCRIPTOR,
          configValues: { api_token: '   ', zone_id: '' },
          providerId: 2,
          existingPublicConfig: { zone_id: 'zone-example-001' },
        }),
      ).toEqual({
        kind: 'cloudflare',
        config: { zone_id: '' },
        provider_id: 2,
      });
    });
  });
});
