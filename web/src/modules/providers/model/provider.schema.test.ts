import { describe, expect, it } from 'vitest';
import type { ProviderDescriptorDTO } from '@/api/types';
import {
  buildCreateProviderPayload,
  buildReplacementProviderPayload,
  createAddProviderFormSchema,
  createRotateProviderStep1Schema,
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

  describe('createRotateProviderStep1Schema', () => {
    it('rejects empty replacement name, identical legacy name, and missing required credential', () => {
      const schema = createRotateProviderStep1Schema('sprintbox-main', SPRINTBOX_DESCRIPTOR);

      const sameName = schema.safeParse({
        replacementName: '  sprintbox-main  ',
        configValues: {},
      });
      expect(sameName.success).toBe(false);
      if (!sameName.success) {
        expect(sameName.error.issues.map((i) => i.message)).toEqual([
          'errReplacementNameSame',
          'errFieldRequired:API Token',
        ]);
      }

      const emptyName = schema.safeParse({
        replacementName: '',
        configValues: { api_token: 'example-rotated-token' },
      });
      expect(emptyName.success).toBe(false);
      if (!emptyName.success) {
        expect(emptyName.error.issues).toEqual([
          expect.objectContaining({
            path: ['replacementName'],
            message: 'errReplacementNameRequired',
          }),
        ]);
      }
    });

    it('accepts distinct replacement name and builds replacement payload', () => {
      const schema = createRotateProviderStep1Schema('sprintbox-main', SPRINTBOX_DESCRIPTOR);
      const valid = schema.safeParse({
        replacementName: 'sprintbox-main-v2',
        configValues: { api_token: 'example-rotated-token', auth_scheme: 'Token' },
      });
      expect(valid.success).toBe(true);
      if (valid.success) {
        expect(buildReplacementProviderPayload(valid.data, 'sprintbox', SPRINTBOX_DESCRIPTOR)).toEqual({
          name: 'sprintbox-main-v2',
          kind: 'sprintbox',
          config: {
            api_token: 'example-rotated-token',
            auth_scheme: 'Token',
          },
        });
      }
    });
  });
});
