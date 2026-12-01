import { describe, expect, it } from 'vitest';
import { sanitizeQrSvgToDataUri } from '../sanitizeQrSvg';

function decodeSvgUri(uri: string | null): string {
  expect(uri).not.toBeNull();
  expect(uri!.startsWith('data:image/svg+xml;charset=utf-8,')).toBe(true);
  return decodeURIComponent(uri!.replace('data:image/svg+xml;charset=utf-8,', ''));
}

describe('sanitizeQrSvgToDataUri', () => {
  it('strips style attributes from root and child SVG elements', () => {
    const raw =
      '<svg xmlns="http://www.w3.org/2000/svg" style="background:url(https://evil.example.com)" viewBox="0 0 10 10"><rect width="10" height="10" style="fill:url(javascript:alert(1))" fill="#ffffff"/></svg>';
    const decoded = decodeSvgUri(sanitizeQrSvgToDataUri(raw));
    expect(decoded).not.toContain('style=');
    expect(decoded).not.toContain('evil.example.com');
    expect(decoded).toContain('<rect');
  });

  it('preserves benign <title>only=1</title> text content', () => {
    const raw =
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><title>only=1</title><rect width="4" height="4" fill="#000000"/></svg>';
    const decoded = decodeSvgUri(sanitizeQrSvgToDataUri(raw));
    expect(decoded).toContain('<title>only=1</title>');
  });

  it('strips dangerous tags, event handler attributes, and javascript: links', () => {
    const raw =
      '<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" onload="alert(1)" viewBox="0 0 10 10"><script>alert(2)</script><foreignObject><div/></foreignObject><style>*{}</style><rect onclick="alert(3)" href="&#x6a;avascript:alert(4)" xlink:href="javascript:alert(5)" width="4" height="4"/></svg>';
    const decoded = decodeSvgUri(sanitizeQrSvgToDataUri(raw));
    expect(decoded).not.toContain('<script');
    expect(decoded).not.toContain('foreignObject');
    expect(decoded).not.toContain('<style');
    expect(decoded).not.toContain('onload');
    expect(decoded).not.toContain('onclick');
    expect(decoded).not.toContain('javascript:');
    expect(decoded).toContain('<rect');
  });

  it('returns null for empty, non-svg, or malformed input', () => {
    expect(sanitizeQrSvgToDataUri(null)).toBeNull();
    expect(sanitizeQrSvgToDataUri('')).toBeNull();
    expect(sanitizeQrSvgToDataUri('<div>not svg</div>')).toBeNull();
    expect(sanitizeQrSvgToDataUri('<svg><rect></svg>')).toBeNull();
  });
});
