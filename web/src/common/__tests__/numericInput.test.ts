import { describe, expect, it } from 'vitest';
import {
  isValidKeepAliveSeconds,
  parseOptionalUnsignedInt,
  sanitizeDigitsInput,
  sanitizeRangeInput,
  validateXMuxRangeString,
} from '../numericInput';

describe('numericInput helpers', () => {
  it('strips letters, Cyrillic, signs, spaces, and punctuation from digits-only input', () => {
    expect(sanitizeDigitsInput('abc123def')).toBe('123');
    expect(sanitizeDigitsInput('фв-8443.5')).toBe('84435');
    expect(sanitizeDigitsInput(' 443 ')).toBe('443');
    expect(sanitizeDigitsInput('hello')).toBe('');
  });

  it('sanitizes Xray range input to digits and at most one internal hyphen', () => {
    expect(sanitizeRangeInput('16-32')).toBe('16-32');
    expect(sanitizeRangeInput('abc16-32xyz')).toBe('16-32');
    expect(sanitizeRangeInput('-16-32')).toBe('16-32');
    expect(sanitizeRangeInput('16--32-64')).toBe('16-3264');
    expect(sanitizeRangeInput('hello')).toBe('');
  });

  it('parses optional unsigned ints cleanly', () => {
    expect(parseOptionalUnsignedInt('')).toBeUndefined();
    expect(parseOptionalUnsignedInt('abc')).toBeUndefined();
    expect(parseOptionalUnsignedInt('0')).toBe(0);
    expect(parseOptionalUnsignedInt('30')).toBe(30);
    expect(parseOptionalUnsignedInt('30a')).toBe(30);
  });

  it('validates Xray range strings fail-closed matching Go validateXMuxRangeValue', () => {
    expect(validateXMuxRangeString('')).toBeNull();
    expect(validateXMuxRangeString('0')).toBeNull();
    expect(validateXMuxRangeString('16')).toBeNull();
    expect(validateXMuxRangeString('16-32')).toBeNull();
    expect(validateXMuxRangeString('16-16')).toBeNull();
    expect(validateXMuxRangeString('16-')).toBe('format');
    expect(validateXMuxRangeString('-16')).toBe('format');
    expect(validateXMuxRangeString('16-32-64')).toBe('format');
    expect(validateXMuxRangeString('abc')).toBe('format');
    expect(validateXMuxRangeString('32-16')).toBe('order');
    expect(validateXMuxRangeString('1000001')).toBe('bounds');
    expect(validateXMuxRangeString('1-1000001')).toBe('bounds');
  });

  it('validates keepalive seconds bounds (0..86400)', () => {
    expect(isValidKeepAliveSeconds('')).toBe(true);
    expect(isValidKeepAliveSeconds('0')).toBe(true);
    expect(isValidKeepAliveSeconds('30')).toBe(true);
    expect(isValidKeepAliveSeconds('86400')).toBe(true);
    expect(isValidKeepAliveSeconds('86401')).toBe(false);
    expect(isValidKeepAliveSeconds('-1')).toBe(false);
    expect(isValidKeepAliveSeconds('abc')).toBe(false);
  });
});
