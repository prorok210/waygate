import { describe, expect, it } from 'vitest';
import { findCycles } from '../../../scripts/arch-check.mjs';
import { renderTokensCss } from '../../../scripts/build-tokens.mjs';
import { extractThemeColorTokens, lintSource } from '../../../scripts/token-lint.mjs';
import tokens from '../tokens.json';

describe('token-lint.mjs', () => {
  it('flags raw hex and rgb/rgba colors in CSS and TSX', () => {
    const cssViolations = lintSource(
      '.card { background: #111118; color: rgba(255, 0, 0, 0.5); }',
      'src/styles/test.css',
    );
    expect(cssViolations.map((v) => v.rule)).toEqual(['no-raw-color', 'no-raw-color']);

    const tsxViolations = lintSource(
      `export const C = () => <div className="bg-[#111118] border-[rgba(4,4,8,0.72)]"><svg><path stroke="#8B6EFF" /></svg></div>;`,
      'src/common/ui/Test.tsx',
    );
    expect(tsxViolations).toHaveLength(3);
    expect(tsxViolations.every((v) => v.rule === 'no-raw-color')).toBe(true);
  });

  it('flags arbitrary pixel radii and arbitrary shadows', () => {
    const violations = lintSource(
      `export const C = () => <div className="rounded-[10px] rounded-l-[12px] shadow-[0_16px_40px_rgba(0,0,0,0.68)]" />;`,
      'src/common/ui/Test.tsx',
    );
    expect(violations.map((v) => v.rule)).toEqual([
      'no-arbitrary-radius',
      'no-arbitrary-radius',
      'no-arbitrary-shadow',
    ]);
  });

  it('flags directional border hex, radial/conic gradients, arbitrary shadows, raw color functions, and composite inline styles', () => {
    const directionalBorder = lintSource(
      `export const C = () => <div className="border-t-[#ff0000] border-x-[#111] border-s-[rgba(0,0,0,0.4)]" />;`,
      'src/common/ui/Border.tsx',
    );
    expect(directionalBorder.map((v) => v.rule)).toEqual(['no-raw-color', 'no-raw-color', 'no-raw-color']);

    const gradients = lintSource(
      `export const C = () => <div className="bg-[radial-gradient(#fff,#000)] bg-[conic-gradient(from_0deg,rgba(255,0,0,0.5),transparent)]" />;`,
      'src/common/ui/Grad.tsx',
    );
    expect(gradients.map((v) => v.rule)).toEqual(['no-raw-color', 'no-raw-color']);

    const shadows = lintSource(
      `export const C = () => <div className="shadow-[0_4px_12px_var(--x)] drop-shadow-[0_2px_4px_var(--y)]" />;`,
      'src/common/ui/Shadow.tsx',
    );
    expect(shadows.map((v) => v.rule)).toEqual(['no-arbitrary-shadow', 'no-arbitrary-shadow']);

    const rawColorFns = lintSource(
      `const c = "rgba(255,0,0,0.2)"; const d = "oklch(0.6 0.2 250)"; const e = 'hsla(120, 50%, 50%, 0.4)'; export const C = () => <div style={{ boxShadow: "0 4px 12px rgba(0,0,0,0.5)" }}>{c}{d}{e}</div>;`,
      'src/common/ui/ColorFns.tsx',
    );
    expect(rawColorFns.map((v) => v.rule)).toEqual([
      'no-raw-color',
      'no-raw-color',
      'no-raw-color',
      'no-raw-color',
    ]);

    const compositeStyles = lintSource(
      `export const C = () => <div style={{ border: "1px solid #ff0000", borderTop: '2px dashed #abc', boxShadow: '0 2px 6px #00000080' }} />;`,
      'src/common/ui/Composite.tsx',
    );
    expect(compositeStyles.map((v) => v.rule)).toEqual(['no-raw-color', 'no-raw-color', 'no-raw-color']);
  });

  it('ignores comments, URLs, anchor hashes, and semantic Tailwind tokens', () => {
    const clean = `
      // Reference color #111118 in comment is ignored
      /* Also rgba(255, 255, 255, 0.1) in block comment */
      const docsUrl = 'https://example.com/guide#111118';
      const anchor = '#main-content';
      const hexLikeAnchor = '#add-node';
      export const Card = () => (
        <div className="rounded-lg border border-line-hairline bg-surface text-fg shadow-overlay">
          <svg><path stroke="var(--color-series-violet)" /></svg>
        </div>
      );
    `;
    expect(lintSource(clean, 'src/common/ui/Clean.tsx')).toEqual([]);
  });

  it('flags raw Tailwind named colors and undefined custom color tokens while allowing QR bg-white', () => {
    const css = renderTokensCss(tokens);
    const colorTokens = extractThemeColorTokens(css);

    const namedViolations = lintSource(
      `export const C = () => <div className="border-white/15 hover:bg-black/40 text-slate-500 bg-white" />;`,
      'src/common/ui/Named.tsx',
      { colorTokens },
    );
    expect(namedViolations).toEqual([
      expect.objectContaining({ rule: 'no-named-tailwind-color', snippet: 'border-white/15' }),
      expect.objectContaining({ rule: 'no-named-tailwind-color', snippet: 'bg-black/40' }),
      expect.objectContaining({ rule: 'no-named-tailwind-color', snippet: 'text-slate-500' }),
    ]);

    const unknownViolations = lintSource(
      `export const C = () => <div className="bg-surface-raised text-fg-code border-crit-line ring-crit-line !bg-surface-raised shadow-black/50 bg-white/[0.15] bg-surface border-line-hairline text-fg border-spacing-y-2" />;`,
      'src/common/ui/Unknown.tsx',
      { colorTokens: extractThemeColorTokens(css.replaceAll('\n', '\r\n')) },
    );
    expect(unknownViolations).toEqual([
      expect.objectContaining({ rule: 'no-unknown-color-token', snippet: 'bg-surface-raised' }),
      expect.objectContaining({ rule: 'no-unknown-color-token', snippet: 'text-fg-code' }),
      expect.objectContaining({ rule: 'no-unknown-color-token', snippet: 'border-crit-line' }),
      expect.objectContaining({ rule: 'no-unknown-color-token', snippet: 'ring-crit-line' }),
      expect.objectContaining({ rule: 'no-unknown-color-token', snippet: 'bg-surface-raised' }),
      expect.objectContaining({ rule: 'no-named-tailwind-color', snippet: 'shadow-black/50' }),
      expect.objectContaining({ rule: 'no-named-tailwind-color', snippet: 'bg-white/[0.15]' }),
    ]);
  });
});

describe('build-tokens.mjs', () => {
  it('emits Tailwind v4 @theme block with Deep Ocean Slate-Navy, Emerald-Teal, card elevation, and crisp radius tokens', () => {
    const css = renderTokensCss(tokens);
    expect(css).toContain('@theme {');
    expect(css).toContain('--color-canvas: #0b111e;');
    expect(css).toContain('--color-rail: #0f172a;');
    expect(css).toContain('--color-surface: #131c2e;');
    expect(css).toContain('--color-elevated: #1b2740;');
    expect(css).toContain('--color-input: #0d1525;');
    expect(css).toContain('--color-focus-ring: #2dd4bf;');
    expect(css).toContain('--color-focus-ring-glow: rgba(45, 212, 191, 0.28);');
    expect(css).toContain('--color-btn-primary-start: #0f766e;');
    expect(css).toContain('--color-btn-primary-end: #0d6962;');
    expect(css).toContain('--color-btn-secondary-bg: #1b2740;');
    expect(css).toContain('--color-btn-danger-bg: #b91c1c;');
    expect(css).toContain('--live-glow-ok: rgba(52, 211, 153, 0.28);');
    expect(css).toContain('--live-bar-sheen: rgba(255, 255, 255, 0.3);');
    expect(css).toContain('--shadow-card:');
    expect(css).toContain('--shadow-card-hover:');
    expect(css).toContain('--radius-none: 0px;');
    expect(css).toContain('--radius-sm: 6px;');
    expect(css).toContain('--radius-md: 8px;');
    expect(css).toContain('--radius-lg: 12px;');
    expect(css).toContain('--radius-xl: 14px;');
    expect(css).toContain('--radius-full: 9999px;');
    expect(css).toContain("[data-theme='light'] {");
    expect(css).toContain('color-scheme: light;');
    expect(css).toContain('--color-canvas: #f4f7fb;');
    expect(css).toContain('--color-elevated: #ffffff;');
    expect(css).toContain('--color-fg: #0f172a;');
    expect(css).toContain('--bg-canvas: #f4f7fb;');
    expect(css).toContain('--bg-elevated: #ffffff;');
    expect(css).toContain('--text-primary: #0f172a;');
  });
});

describe('arch-check.mjs', () => {
  it('detects module cycles and passes acyclic DAGs', () => {
    const dag = new Map<string, Set<string>>([
      ['shell', new Set(['overview', 'live'])],
      ['overview', new Set(['nodes', 'live'])],
      ['nodes', new Set(['live'])],
      ['live', new Set<string>()],
    ]);
    expect(findCycles(dag)).toEqual([]);

    const cyclic = new Map([
      ['users', new Set(['subscriptions'])],
      ['subscriptions', new Set(['users'])],
    ]);
    const cycles = findCycles(cyclic);
    expect(cycles.length).toBeGreaterThan(0);
    expect(cycles[0]).toEqual(['subscriptions', 'users', 'subscriptions']);
  });
});
