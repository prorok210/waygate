import { describe, expect, it } from 'vitest';
import type { ProviderDescriptorDTO } from '@/api/types';
import {
  buildCreateProviderPayload,
  buildReplacementProviderPayload,
  createAddProviderFormSchema,
  createRotateProviderStep1Schema,
} from './provider.schema';

const HETZNER_DESCRIPTOR: ProviderDescriptorDTO = {
  kind: 'hetzner',
  display_name: 'Hetzner Cloud',
  description: 'Hetzner VM provider',
  category: 'vm',
  source: 'builtin',
  fields: [
    { key: 'api_token', label: 'API Token', type: 'password', required: true, secret: true },
    {
      key: 'ip_mode',
      label: 'IP Mode',
      type: 'select',
      required: false,
      secret: false,
      options: ['primary', 'floating'],
    },
  ],
  capabilities: {
    can_allocate_ip: true,
    can_rotate_ip: true,
    can_reboot_server: true,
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

      const missingSecret = createAddProviderFormSchema(HETZNER_DESCRIPTOR).safeParse({
        categoryFilter: 'vm',
        selectedKind: 'hetzner',
        name: 'hetzner-prod',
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

    it('merges select default values and trims payload cleanly', () => {
      const schema = createAddProviderFormSchema(HETZNER_DESCRIPTOR);
      const valid = schema.safeParse({
        categoryFilter: 'all',
        selectedKind: 'hetzner',
        name: '  hetzner-eu  ',
        configValues: { api_token: '  example-token  ' },
      });
      expect(valid.success).toBe(true);
      if (valid.success) {
        expect(buildCreateProviderPayload(valid.data, HETZNER_DESCRIPTOR)).toEqual({
          name: 'hetzner-eu',
          kind: 'hetzner',
          config: {
            api_token: 'example-token',
            ip_mode: 'primary',
          },
        });
      }
    });
  });

  describe('createRotateProviderStep1Schema', () => {
    it('rejects empty replacement name, identical legacy name, and missing required credential', () => {
      const schema = createRotateProviderStep1Schema('hetzner-main', HETZNER_DESCRIPTOR);

      const sameName = schema.safeParse({
        replacementName: '  hetzner-main  ',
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
      const schema = createRotateProviderStep1Schema('hetzner-main', HETZNER_DESCRIPTOR);
      const valid = schema.safeParse({
        replacementName: 'hetzner-main-v2',
        configValues: { api_token: 'example-rotated-token', ip_mode: 'floating' },
      });
      expect(valid.success).toBe(true);
      if (valid.success) {
        expect(buildReplacementProviderPayload(valid.data, 'hetzner', HETZNER_DESCRIPTOR)).toEqual({
          name: 'hetzner-main-v2',
          kind: 'hetzner',
          config: {
            api_token: 'example-rotated-token',
            ip_mode: 'floating',
          },
        });
      }
    });
  });
});
