import { describe, expect, it } from 'vitest';
import { sanitizeSvgToDataUri } from '@/common/sanitizeSvg';
import { buildDerivedFormatUrl } from '../model/formatters';

function decodeSvgUri(uri: string | null): string {
  expect(uri).not.toBeNull();
  expect(uri!.startsWith('data:image/svg+xml;charset=utf-8,')).toBe(true);
  return decodeURIComponent(uri!.replace('data:image/svg+xml;charset=utf-8,', ''));
}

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

describe('QR SVG sanitization via @/common/sanitizeSvg', () => {
  it('strips style attributes from root and child SVG elements', () => {
    const raw =
      '<svg xmlns="http://www.w3.org/2000/svg" style="background:url(https://evil.example.com)" viewBox="0 0 10 10"><rect width="10" height="10" style="fill:url(javascript:alert(1))" fill="#ffffff"/></svg>';
    const decoded = decodeSvgUri(sanitizeSvgToDataUri(raw));
    expect(decoded).not.toContain('style=');
    expect(decoded).not.toContain('evil.example.com');
    expect(decoded).toContain('<rect');
  });

  it('preserves benign <title>only=1</title> text content', () => {
    const raw =
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><title>only=1</title><rect width="4" height="4" fill="#000000"/></svg>';
    const decoded = decodeSvgUri(sanitizeSvgToDataUri(raw));
    expect(decoded).toContain('<title>only=1</title>');
  });

  it('strips dangerous tags, event handler attributes, and javascript: links', () => {
    const raw =
      '<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" onload="alert(1)" viewBox="0 0 10 10"><script>alert(2)</script><foreignObject><div/></foreignObject><style>*{}</style><rect onclick="alert(3)" href="&#x6a;avascript:alert(4)" xlink:href="javascript:alert(5)" width="4" height="4"/></svg>';
    const decoded = decodeSvgUri(sanitizeSvgToDataUri(raw));
    expect(decoded).not.toContain('<script');
    expect(decoded).not.toContain('foreignObject');
    expect(decoded).not.toContain('<style');
    expect(decoded).not.toContain('onload');
    expect(decoded).not.toContain('onclick');
    expect(decoded).not.toContain('javascript:');
    expect(decoded).toContain('<rect');
  });

  it('returns null for empty, non-svg, or malformed input', () => {
    expect(sanitizeSvgToDataUri(null)).toBeNull();
    expect(sanitizeSvgToDataUri('')).toBeNull();
    expect(sanitizeSvgToDataUri('<div>not svg</div>')).toBeNull();
    expect(sanitizeSvgToDataUri('<svg><rect></svg>')).toBeNull();
  });
});
