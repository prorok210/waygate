import { describe, expect, it } from 'vitest';
import { hasUnsafeSvgUrlScheme, normalizeSvgUrlValue, sanitizeSvgToDataUri } from '../sanitizeSvg';

function decodeSvgUri(uri: string | null): string {
  expect(uri).not.toBeNull();
  expect(uri!.startsWith('data:image/svg+xml;charset=utf-8,')).toBe(true);
  return decodeURIComponent(uri!.replace('data:image/svg+xml;charset=utf-8,', ''));
}

describe('sanitizeSvg (LOW-05)', () => {
  it('strips ASCII control characters (0x00-0x20, 0x7f) and whitespace before URL-scheme checks', () => {
    expect(normalizeSvgUrlValue('java\tscript:alert(1)')).toBe('javascript:alert(1)');
    expect(normalizeSvgUrlValue('\x00javascript:alert(1)')).toBe('javascript:alert(1)');
    expect(normalizeSvgUrlValue(' \x01\x09\x0a\x0d\x1f\x20JaVa\tScRiPt:alert(1)')).toBe(
      'javascript:alert(1)',
    );

    expect(hasUnsafeSvgUrlScheme('java\tscript:alert(1)')).toBe(true);
    expect(hasUnsafeSvgUrlScheme('\x00javascript:alert(1)')).toBe(true);
    expect(hasUnsafeSvgUrlScheme('java\nscript:alert(1)')).toBe(true);
    expect(hasUnsafeSvgUrlScheme('\x07vb\tscript:msgbox(1)')).toBe(true);
    expect(hasUnsafeSvgUrlScheme('\x00data:text/html,<script>alert(1)</script>')).toBe(true);
    expect(hasUnsafeSvgUrlScheme(' \x1fhttps://evil.example.com/x.svg')).toBe(true);
    expect(hasUnsafeSvgUrlScheme('\x00//evil.example.com/x.svg')).toBe(true);
    expect(hasUnsafeSvgUrlScheme('#local-id')).toBe(false);
  });

  it('blocks obfuscated java\\tscript: and \\x00javascript: payloads as well as href/xlink:href/src on QR SVG paths', () => {
    const obfuscatedTab =
      '<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 24 24">' +
      '<path d="M0 0h10v10H0z" href="java&#x09;script:alert(1)" xlink:href="java&#x0a;script:alert(2)" src="https://evil.example.com/p" fill="#000000"/>' +
      '</svg>';
    const decodedTab = decodeSvgUri(sanitizeSvgToDataUri(obfuscatedTab));
    expect(decodedTab).toContain('<path');
    expect(decodedTab).toContain('d="M0 0h10v10H0z"');
    expect(decodedTab).not.toMatch(/\bhref=/i);
    expect(decodedTab).not.toMatch(/xlink:href=/i);
    expect(decodedTab).not.toMatch(/\bsrc=/i);
    expect(decodedTab).not.toContain('alert(');
    expect(decodedTab).not.toContain('evil.example.com');

    // Benign-looking href/xlink:href/src are still blocked on QR SVG paths
    const localHref =
      '<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 24 24">' +
      '<path d="M1 1h4v4H1z" href="#target" xlink:href="#target2" src="/local.svg" fill="#111111"/>' +
      '</svg>';
    const decodedLocal = decodeSvgUri(sanitizeSvgToDataUri(localHref));
    expect(decodedLocal).toContain('<path');
    expect(decodedLocal).not.toMatch(/\bhref=/i);
    expect(decodedLocal).not.toMatch(/xlink:href=/i);
    expect(decodedLocal).not.toMatch(/\bsrc=/i);

    // Null-byte-prefixed XML input is rejected cleanly (XML 1.0 forbids NUL bytes -> parsererror -> null)
    const rawNullByte =
      '<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0h4v4H0z" href="\x00javascript:alert(1)"/></svg>';
    const nullResult = sanitizeSvgToDataUri(rawNullByte);
    if (nullResult !== null) {
      const decoded = decodeSvgUri(nullResult);
      expect(decoded).not.toMatch(/\bhref=/i);
      expect(decoded).not.toContain('javascript');
    }

    // Control-char obfuscated scheme inside non-href attribute (e.g. data-target / fill url())
    const obfuscatedAttr =
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">' +
      '<path d="M0 0h4v4H0z" fill="url(https://evil.example.com/a)" data-x="&#x09;java&#x0a;script:alert(1)"/>' +
      '</svg>';
    const decodedAttr = decodeSvgUri(sanitizeSvgToDataUri(obfuscatedAttr));
    expect(decodedAttr).not.toContain('evil.example.com');
    expect(decodedAttr).not.toContain('alert(1)');
  });

  it('rejects CSS backslash-escape bypasses, non-allowlisted paint/reference attributes, and foreign-namespace elements', () => {
    const cssEscapeAndNonAllowlisted =
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29" width="200" height="200">' +
      '<rect width="29" height="29" fill="#ffffff"/>' +
      '<path d="M0 0h7v7H0z" filter="\\75 rl(https://evil.example.com/a#f)" fill="\\75 rl(data:image/svg+xml,%3Csvg/%3E)" mask="url(#m)" clip-path="url(#c)" cursor="url(https://evil.example.com/c)" marker-end="url(#e)" stroke="red https://evil.example.com/s"/>' +
      '<g><path xmlns="http://www.w3.org/1999/xhtml" d="M1 1h2v2H1z"/><rect xmlns="http://evil.example.com/ns" width="4" height="4"/></g>' +
      '</svg>';
    const decoded = decodeSvgUri(sanitizeSvgToDataUri(cssEscapeAndNonAllowlisted));

    expect(decoded).toContain('xmlns="http://www.w3.org/2000/svg"');
    expect(decoded).toContain('viewBox="0 0 29 29"');
    expect(decoded).toContain('fill="#ffffff"');
    expect(decoded).toContain('d="M0 0h7v7H0z"');
    expect(decoded).not.toMatch(/\bfilter=/i);
    expect(decoded).not.toMatch(/\bmask=/i);
    expect(decoded).not.toMatch(/\bclip-path=/i);
    expect(decoded).not.toMatch(/\bcursor=/i);
    expect(decoded).not.toMatch(/\bmarker-end=/i);
    expect(decoded).not.toMatch(/\bstroke=/i);
    expect(decoded).not.toContain('\\75');
    expect(decoded).not.toContain('evil.example.com');
    expect(decoded).not.toContain('data:image/svg+xml');
    expect(decoded).not.toContain('http://www.w3.org/1999/xhtml');
    expect(decoded).not.toContain('M1 1h2v2H1z');

    // Foreign-namespace root SVG is rejected altogether
    expect(
      sanitizeSvgToDataUri('<svg xmlns="http://www.w3.org/1999/xhtml"><path d="M0 0"/></svg>'),
    ).toBeNull();
  });
});
