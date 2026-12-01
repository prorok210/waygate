import { describe, expect, it } from 'vitest';
import { buildDerivedFormatUrl } from '../formatters';

describe('buildDerivedFormatUrl', () => {
  it('returns empty string for empty subUrl', () => {
    expect(buildDerivedFormatUrl('', 'xray')).toBe('');
  });

  it('appends ?format=... when URL has no query or fragment', () => {
    expect(buildDerivedFormatUrl('https://sub.example.com/sub/tok', 'xray')).toBe(
      'https://sub.example.com/sub/tok?format=xray',
    );
    expect(buildDerivedFormatUrl('https://sub.example.com/sub/tok', 'xray-json')).toBe(
      'https://sub.example.com/sub/tok?format=xray-json',
    );
  });

  it('appends &format=... when URL already has query parameters', () => {
    expect(buildDerivedFormatUrl('https://sub.example.com/sub?token=tok', 'xray')).toBe(
      'https://sub.example.com/sub?token=tok&format=xray',
    );
  });

  it('inserts ?format=... and &format=... before any #fragment', () => {
    expect(buildDerivedFormatUrl('https://sub.example.com/sub/tok#my-profile', 'xray')).toBe(
      'https://sub.example.com/sub/tok?format=xray#my-profile',
    );
    expect(buildDerivedFormatUrl('https://sub.example.com/sub/tok?a=1#frag', 'xray-json')).toBe(
      'https://sub.example.com/sub/tok?a=1&format=xray-json#frag',
    );
  });
});
