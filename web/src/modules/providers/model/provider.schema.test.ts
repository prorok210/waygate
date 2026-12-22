import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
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

const REQUIRED_SELECT_DESCRIPTOR: Schemas['ProviderDescriptorDTO'] = {
  kind: 'custom-dns',
  display_name: 'Custom DNS',
  description: 'DNS provider with required select field',
  category: 'dns',
  source: 'builtin',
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
    can_manage_dns: true,
    can_manage_txt: true,
  },
};

const CLOUDFLARE_DESCRIPTOR: Schemas['ProviderDescriptorDTO'] = {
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
    can_manage_dns: true,
    can_manage_txt: true,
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

      const missingSecret = createProviderConfigFormSchema(CLOUDFLARE_DESCRIPTOR).safeParse({
        name: '   ',
        configValues: { api_token: '   ', zone_id: 'zone-example-001' },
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

      const validBlankName = createProviderConfigFormSchema(CLOUDFLARE_DESCRIPTOR).safeParse({
        name: '   ',
        configValues: { api_token: 'example-token', zone_id: 'zone-example-001' },
      });
      expect(validBlankName.success).toBe(true);
      if (validBlankName.success) {
        expect(buildCreateProviderPayload(validBlankName.data, CLOUDFLARE_DESCRIPTOR)).toEqual({
          kind: 'cloudflare',
          config: { api_token: 'example-token', zone_id: 'zone-example-001' },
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

      // Reverting a saved custom base_url back to official default MUST emit explicit base_url: ''
      // so backend mergeProviderConfig clears the stored proxy instead of sending the new official token to it.
      expect(
        buildListProviderZonesPayload({
          kind: 'cloudflare',
          apiToken: '  cf-official-tok  ',
          baseUrl: '',
          existingBaseUrl: 'https://cf-proxy.example.com/client/v4',
          providerId: 2,
        }),
      ).toEqual({
        kind: 'cloudflare',
        config: {
          api_token: 'cf-official-tok',
          base_url: '',
        },
        provider_id: 2,
      });
    });

    it('initializes defaults cleanly and omits optional fields when blank', () => {
      expect(createProviderConfigDefaultValues(REQUIRED_SELECT_DESCRIPTOR)).toEqual({
        name: '',
        configValues: {
          api_token: '',
          region: 'eu-central',
        },
      });

      const cfSchema = createProviderConfigFormSchema(CLOUDFLARE_DESCRIPTOR);
      const validOptional = cfSchema.safeParse({
        name: '  cf-eu  ',
        configValues: { api_token: '  example-token  ', zone_id: '  zone-example-001  ' },
      });
      expect(validOptional.success).toBe(true);
      if (validOptional.success) {
        expect(buildCreateProviderPayload(validOptional.data, CLOUDFLARE_DESCRIPTOR)).toEqual({
          name: 'cf-eu',
          kind: 'cloudflare',
          config: {
            api_token: 'example-token',
            zone_id: 'zone-example-001',
          },
        });
      }

      const reqSchema = createProviderConfigFormSchema(REQUIRED_SELECT_DESCRIPTOR);
      const validRequired = reqSchema.safeParse({
        name: 'custom-dns-eu',
        configValues: { api_token: 'example-token' },
      });
      expect(validRequired.success).toBe(true);
      if (validRequired.success) {
        expect(buildCreateProviderPayload(validRequired.data, REQUIRED_SELECT_DESCRIPTOR)).toEqual({
          name: 'custom-dns-eu',
          kind: 'custom-dns',
          config: {
            api_token: 'example-token',
            region: 'eu-central',
          },
        });
      }
    });
  });

  describe('edit and test payload builders', () => {
    const EXISTING_CF: Schemas['ProviderDTO'] = {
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
      const existingWithBaseUrl: Schemas['ProviderDTO'] = {
        ...EXISTING_CF,
        configured_keys: ['api_token', 'base_url', 'zone_id'],
        public_config: {
          zone_id: 'zone-example-001',
          base_url: 'https://cf.example.com/client/v4',
        },
      };
      const cfWithBaseUrl: Schemas['ProviderDescriptorDTO'] = {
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

    it('requires resupplying secret credentials when base_url changes in edit schema', () => {
      const cfWithSelectableBase: Schemas['ProviderDescriptorDTO'] = {
        ...CLOUDFLARE_DESCRIPTOR,
        fields: [
          ...CLOUDFLARE_DESCRIPTOR.fields,
          {
            key: 'base_url',
            label: 'API Base URL',
            type: 'select',
            required: false,
            secret: false,
            advanced: true,
            placeholder: 'https://api.cloudflare.com',
            options: ['https://api.cloudflare.com', 'https://cf-proxy.example.com'],
          },
        ],
      };

      const unchanged = createEditProviderFormSchema(cfWithSelectableBase, ['api_token'], {}).safeParse({
        name: 'cf-primary',
        configValues: { api_token: '', zone_id: 'zone-example-001', base_url: '' },
      });
      expect(unchanged.success).toBe(true);

      const changedWithoutSecret = createEditProviderFormSchema(
        cfWithSelectableBase,
        ['api_token'],
        {},
      ).safeParse({
        name: 'cf-primary',
        configValues: {
          api_token: '',
          zone_id: 'zone-example-001',
          base_url: 'https://cf-proxy.example.com',
        },
      });
      expect(changedWithoutSecret.success).toBe(false);
      if (!changedWithoutSecret.success) {
        expect(changedWithoutSecret.error.issues).toEqual([
          expect.objectContaining({
            path: ['configValues', 'api_token'],
            message: 'errTokenRequiredForEndpointChange:API Token',
          }),
        ]);
      }

      const changedWithSecret = createEditProviderFormSchema(
        cfWithSelectableBase,
        ['api_token'],
        {},
      ).safeParse({
        name: 'cf-primary',
        configValues: {
          api_token: 'fresh-cf-token',
          zone_id: 'zone-example-001',
          base_url: 'https://cf-proxy.example.com',
        },
      });
      expect(changedWithSecret.success).toBe(true);
    });
  });
});
