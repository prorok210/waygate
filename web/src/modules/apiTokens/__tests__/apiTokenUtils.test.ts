import { describe, expect, it } from 'vitest';
import { validateCreateApiTokenForm } from '../model/apiTokenUtils';

describe('validateCreateApiTokenForm CIDR rules', () => {
  const baseInput = {
    name: 'ci-sync',
    scopes: ['read:nodes'] as const,
    expiryPreset: '90' as const,
  };

  it('accepts bare IPv4/IPv6 addresses and valid non-/0 CIDR prefixes', () => {
    const res = validateCreateApiTokenForm({
      ...baseInput,
      allowedCidrsRaw: '198.51.100.10, 2001:db8::1\n192.0.2.0/24; 2001:db8:abcd::/48',
    });
    expect(res.errors.allowed_cidrs).toBeUndefined();
    expect(res.payload?.allowed_cidrs).toEqual([
      '198.51.100.10',
      '2001:db8::1',
      '192.0.2.0/24',
      '2001:db8:abcd::/48',
    ]);
  });

  it('rejects /0 IPv4 and IPv6 prefixes and out-of-range masks', () => {
    for (const invalid of [
      '0.0.0.0/0',
      '::/0',
      '198.51.100.0/0',
      '2001:db8::/00',
      '198.51.100.1/33',
      '2001:db8::/129',
    ]) {
      const res = validateCreateApiTokenForm({
        ...baseInput,
        allowedCidrsRaw: invalid,
      });
      expect(res.errors.allowed_cidrs, `expected invalidCidr for ${invalid}`).toBe('invalidCidr');
      expect(res.payload).toBeNull();
    }
  });
});
