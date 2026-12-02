import { describe, expect, it } from 'vitest';
import { formatUserSubtitle, validateVPNUsername } from '../model/validateVPNUsername';

describe('validateVPNUsername', () => {
  it('accepts valid handles with letters, digits, underscores, dots, hyphens, and @', () => {
    expect(validateVPNUsername('alice.ops')).toEqual({ valid: true, normalized: 'alice.ops' });
    expect(validateVPNUsername('  bob_dev-01@example.com  ')).toEqual({
      valid: true,
      normalized: 'bob_dev-01@example.com',
    });
    expect(validateVPNUsername('a'.repeat(64))).toEqual({
      valid: true,
      normalized: 'a'.repeat(64),
    });
  });

  it('rejects reserved transit prefixes case-insensitively', () => {
    for (const reserved of ['egress', 'Egress-1', 'transit', 'TRANSIT-eu', 'chain', 'Chain-01']) {
      const res = validateVPNUsername(reserved);
      expect(res.valid).toBe(false);
      expect(res.error).toBe('Username is reserved for transit accounts');
    }
  });

  it('allows non-prefix handles starting with similar words', () => {
    expect(validateVPNUsername('egressor').valid).toBe(true);
    expect(validateVPNUsername('chainz').valid).toBe(true);
  });

  it('rejects empty, >64 byte, whitespace-containing, slash, and control char inputs', () => {
    expect(validateVPNUsername('').valid).toBe(false);
    expect(validateVPNUsername('   ').valid).toBe(false);
    expect(validateVPNUsername('a'.repeat(65)).valid).toBe(false);
    expect(validateVPNUsername('alice smith').valid).toBe(false);
    expect(validateVPNUsername('alice/1').valid).toBe(false);
    expect(validateVPNUsername('alice\u0007').valid).toBe(false);
  });
});

describe('formatUserSubtitle', () => {
  it('omits empty display_name and telegram_id cleanly without placeholder dashes', () => {
    expect(formatUserSubtitle('', '')).toBe('');
    expect(formatUserSubtitle('   ', '   ')).toBe('');
    expect(formatUserSubtitle('Alice Vance', '')).toBe('Alice Vance');
    expect(formatUserSubtitle('', '@100020003')).toBe('@100020003');
    expect(formatUserSubtitle('Alice Vance', '@100020003')).toBe('Alice Vance · @100020003');
  });
});
