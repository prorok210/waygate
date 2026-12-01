import { describe, expect, it } from 'vitest';
import { findCycles } from '../../../scripts/arch-check.mjs';
import { renderTokensCss } from '../../../scripts/build-tokens.mjs';
import { lintSource } from '../../../scripts/token-lint.mjs';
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

  it('ignores comments, URLs, anchor hashes, and semantic Tailwind tokens', () => {
    const clean = `
      // Reference color #111118 in comment is ignored
      /* Also rgba(255, 255, 255, 0.1) in block comment */
      const docsUrl = 'https://example.com/guide#111118';
      const anchor = '#main-content';
      export const Card = () => (
        <div className="rounded-lg border border-line-hairline bg-surface text-fg shadow-overlay">
          <svg><path stroke="var(--color-series-violet)" /></svg>
        </div>
      );
    `;
    expect(lintSource(clean, 'src/common/ui/Clean.tsx')).toEqual([]);
  });
});

describe('build-tokens.mjs', () => {
  it('emits Tailwind v4 @theme block with FigCraft button, focus, and strict radius tokens', () => {
    const css = renderTokensCss(tokens);
    expect(css).toContain('@theme {');
    expect(css).toContain('--color-canvas: #07070a;');
    expect(css).toContain('--color-focus-ring: #9d86ff;');
    expect(css).toContain('--color-focus-ring-glow: rgba(157, 134, 255, 0.28);');
    expect(css).toContain('--color-btn-primary-start: #5b40df;');
    expect(css).toContain('--color-btn-primary-end: #6d4ff2;');
    expect(css).toContain('--color-btn-secondary-bg: #171721;');
    expect(css).toContain('--color-btn-danger-bg: #b91c1c;');
    expect(css).toContain('--radius-none: 0px;');
    expect(css).toContain('--radius-sm: 8px;');
    expect(css).toContain('--radius-md: 12px;');
    expect(css).toContain('--radius-lg: 16px;');
    expect(css).toContain('--radius-xl: 20px;');
    expect(css).toContain('--radius-full: 9999px;');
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
