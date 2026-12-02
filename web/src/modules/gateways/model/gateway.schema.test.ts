import { describe, expect, it } from 'vitest';
import {
  buildCreateGatewayPayload,
  buildPatchGatewayPayload,
  createGatewayFormSchema,
} from './gateway.schema';

describe('gateway.schema', () => {
  it('requires non-empty rawConfig in create mode and builds trimmed payload', () => {
    const schema = createGatewayFormSchema(false);

    const invalid = schema.safeParse({ name: 'gw-1', rawConfig: '   ' });
    expect(invalid.success).toBe(false);
    if (!invalid.success) {
      expect(invalid.error.issues).toEqual([
        expect.objectContaining({ path: ['rawConfig'], message: 'errRawRequired' }),
      ]);
    }

    const valid = schema.safeParse({
      name: '  eu-egress  ',
      rawConfig: '  vless://11111111-2222-4333-8444-555555555555@198.51.100.10:443  ',
    });
    expect(valid.success).toBe(true);
    if (valid.success) {
      expect(buildCreateGatewayPayload(valid.data)).toEqual({
        name: 'eu-egress',
        raw_config: 'vless://11111111-2222-4333-8444-555555555555@198.51.100.10:443',
      });
    }
  });

  it('allows name-only or rawConfig-only in edit mode, but rejects both empty', () => {
    const schema = createGatewayFormSchema(true);

    const invalid = schema.safeParse({ name: '  ', rawConfig: '' });
    expect(invalid.success).toBe(false);
    if (!invalid.success) {
      expect(invalid.error.issues).toEqual([
        expect.objectContaining({ path: [], message: 'errEditRequired' }),
      ]);
    }

    const nameOnly = schema.safeParse({ name: 'renamed-gw', rawConfig: '' });
    expect(nameOnly.success).toBe(true);
    if (nameOnly.success) {
      expect(buildPatchGatewayPayload(nameOnly.data)).toEqual({
        name: 'renamed-gw',
        raw_config: undefined,
      });
    }

    const rawOnly = schema.safeParse({ name: '', rawConfig: 'trojan://pw@198.51.100.10:443' });
    expect(rawOnly.success).toBe(true);
    if (rawOnly.success) {
      expect(buildPatchGatewayPayload(rawOnly.data)).toEqual({
        name: undefined,
        raw_config: 'trojan://pw@198.51.100.10:443',
      });
    }
  });
});
