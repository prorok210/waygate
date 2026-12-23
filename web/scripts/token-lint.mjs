import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const webRoot = path.resolve(__dirname, '..');

const SCANNABLE_EXTS = new Set(['.ts', '.tsx', '.css']);
const EXCLUDED_REL_PATHS = new Set(['src/styles/tokens.css', 'src/api/schema.generated.ts']);

function replaceWithSpaces(match) {
  return match.replace(/[^\n]/g, ' ');
}

/**
 * Strips block/line comments, URLs, and var() references while preserving
 * line numbers and column offsets for accurate violation reporting.
 */
export function maskNonCode(content, ext) {
  let masked = content;
  // Block comments (/* ... */)
  masked = masked.replace(/\/\*[\s\S]*?\*\//g, replaceWithSpaces);
  // Single-line comments (// ...) in TS/TSX without eating https:// URLs
  if (ext !== '.css') {
    masked = masked.replace(
      /(^|[^:\\])\/\/[^\n]*/g,
      (m, prefix) => `${prefix}${replaceWithSpaces(m.slice(prefix.length))}`,
    );
  }
  // Mask http(s)://... and data:... URLs so query/hash fragments do not false-positive
  masked = masked.replace(/(?:https?:\/\/|data:)[^\s'"`)\]]+/gi, replaceWithSpaces);
  // Mask CSS url(...) calls
  masked = masked.replace(/url\([^)\n]*\)/gi, replaceWithSpaces);
  return masked;
}

function getLineCol(source, index) {
  let line = 1;
  let lastNewline = -1;
  for (let i = 0; i < index; i += 1) {
    if (source.charCodeAt(i) === 10) {
      line += 1;
      lastNewline = i;
    }
  }
  return { line, col: index - lastNewline };
}

const CSS_RAW_COLOR_RE =
  /#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{4}|[0-9a-fA-F]{3})(?![0-9a-zA-Z_-])|(?:rgba?|hsla?|oklch)\(\s*[^)\n]+\)/gi;

const TW_ARBITRARY_COLOR_RE =
  /\b(?:bg|text|border(?:-[trblsexy])?|outline|ring|fill|stroke|accent|caret|from|via|to|divide|decoration|placeholder|shadow)-\[(?:#[0-9a-fA-F]{3,8}|(?:rgba?|hsla?|oklch)\([^\]\n]+\)|(?:linear|radial|conic)-gradient\([^\]\n]*(?:#[0-9a-fA-F]{3,8}|(?:rgba?|hsla?|oklch)\()[^\]\n]*\))\]/gi;

const JSX_STYLE_PROP_NAMES =
  'fill|stroke|stopColor|floodColor|lightingColor|color|backgroundColor|backgroundImage|background|border(?:Top|Right|Bottom|Left|Inline|Block)?(?:Color)?|outline(?:Color)?|caretColor|accentColor|boxShadow|textShadow|textDecoration(?:Color)?|columnRule(?:Color)?|filter|backdropFilter';

const JSX_RAW_COLOR_ATTR_RE = new RegExp(
  `(?:\\b(?:${JSX_STYLE_PROP_NAMES})|['"]--[a-zA-Z0-9-]+['"])\\s*[:=]\\s*['"\`][^'"\`\\n]*(?:#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{4}|[0-9a-fA-F]{3})(?![0-9a-zA-Z_-])|(?:rgba?|hsla?|oklch)\\([^'"\`\\n]+\\))[^'"\`\\n]*['"\`]`,
  'gi',
);

const RAW_HEX_LITERAL_RE = /['"`]#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{4}|[0-9a-fA-F]{3})['"`]/g;

const RAW_COLOR_FN_RE = /\b(?:rgba?|hsla?|oklch)\(\s*[^)\n]+\)/gi;

const TW_ARBITRARY_RADIUS_RE = /\brounded(?:-[trblsexy]{1,2})?-\[\d+(?:\.\d+)?(?:px|rem|em|%)\]/g;

const TW_ARBITRARY_SHADOW_RE = /\b(?:drop-)?shadow-\[[^\]\n]+\]/gi;

const TW_PALETTE_NAMES =
  'slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose';

const TW_COLOR_PREFIX =
  '(?:bg|text|border(?:-[trblsexy])?|outline|ring|fill|stroke|accent|caret|divide|decoration|placeholder|from|via|to|shadow)';

const TW_TOKEN_PREFIX =
  '(?:bg|text|border(?:-[trblsexy])?|outline|ring|fill|stroke|accent|caret|divide|decoration|placeholder|from|via|to)';

const TW_OPACITY_SUFFIX = '(?:\\/(?:[0-9]+|\\[[^\\]\\n]+\\]))?';

// Bare bg-white is permitted solely for high-contrast QR code quiet zones;
// all opacity-modified white/black utilities, bg-black, text/border white/black,
// and raw Tailwind palette names are forbidden.
const TW_NAMED_COLOR_RE = new RegExp(
  `(?:^|[\\s'"\`(:!])((?:${TW_COLOR_PREFIX})-(?:(?:${TW_PALETTE_NAMES})(?:-(?:50|100|200|300|400|500|600|700|800|900|950))?${TW_OPACITY_SUFFIX}|(?:white|black)\\/(?:[0-9]+|\\[[^\\]\\n]+\\]))|(?:border(?:-[trblsexy])?|text|outline|ring|fill|stroke|accent|caret|divide|decoration|placeholder|from|via|to|shadow)-(?:white|black)|bg-black)(?=$|[\\s'"\`):;!])`,
  'g',
);

const TW_TOKEN_CLASS_RE = new RegExp(
  `(?:^|[\\s'"\`(:!])((${TW_TOKEN_PREFIX})-([a-z][a-z0-9-]*)${TW_OPACITY_SUFFIX})(?=$|[\\s'"\`):;!])`,
  'g',
);

const TW_NAMED_COLOR_NAME_RE = new RegExp(
  `^(?:white|black|(?:${TW_PALETTE_NAMES})(?:-(?:50|100|200|300|400|500|600|700|800|900|950))?)$`,
);

const TW_BUILTIN_UTILITY_NAMES = new Set([
  'transparent',
  'current',
  'inherit',
  'auto',
  'none',
  'solid',
  'dashed',
  'dotted',
  'double',
  'hidden',
  'collapse',
  'separate',
  'fixed',
  'local',
  'scroll',
  'clip',
  'contain',
  'cover',
  'no-repeat',
  'repeat',
  'center',
  'top',
  'bottom',
  'left',
  'right',
  'xs',
  'sm',
  'base',
  'lg',
  'xl',
  '2xl',
  '3xl',
  '4xl',
  '5xl',
  '6xl',
  '7xl',
  '8xl',
  '9xl',
  'wrap',
  'nowrap',
  'balance',
  'pretty',
  'ellipsis',
  '0',
  '1',
  '2',
  '4',
  '8',
  'x',
  'y',
  't',
  'b',
  'l',
  'r',
  's',
  'e',
  'spacing',
  'inset',
  'offset',
  'reverse',
  'wavy',
  'from-font',
  'slice',
  'clone',
  'underline',
  'overline',
  'line-through',
  'no-underline',
  'thick',
  'thin',
  'medium',
  'round',
  'square',
  'butt',
]);

const TW_BUILTIN_PREFIX_RE =
  /^(?:gradient-|linear-|radial-|conic-|repeat-|origin-|opacity-|blend-|shadow-|decoration-|align-|overflow-|spacing-|offset-|inset-|t-|b-|l-|r-|x-|y-|s-|e-|size-|clip-|pos-)/;

export function extractThemeColorTokens(tokensCss) {
  const themeMatch = tokensCss.match(/@theme\s*\{([\s\S]*?)\r?\n\}/);
  if (!themeMatch) {
    return new Set();
  }
  return new Set([...themeMatch[1].matchAll(/--color-([a-z0-9-]+)\s*:/gi)].map((m) => m[1]));
}

export async function loadThemeColorTokens(rootDir = webRoot) {
  const tokensPath = path.resolve(rootDir, 'src/styles/tokens.css');
  const css = await fs.readFile(tokensPath, 'utf8');
  return extractThemeColorTokens(css);
}

function collectGroupMatches(masked, regex, rule, filePath, seen) {
  const results = [];
  regex.lastIndex = 0;
  let match;
  while ((match = regex.exec(masked)) !== null) {
    const snippet = match[1];
    const startOffset = match.index + match[0].indexOf(snippet);
    const { line, col } = getLineCol(masked, startOffset);
    const dedupKey = `${rule}:${line}:${col}`;
    if (!seen.has(dedupKey)) {
      seen.add(dedupKey);
      results.push({ file: filePath, line, col, rule, snippet });
    }
  }
  return results;
}

const NON_TOKEN_EXACT_MATCHES = new Set([
  'fill-rule',
  'fill-opacity',
  'stroke-width',
  'stroke-linecap',
  'stroke-linejoin',
  'stroke-opacity',
]);

const TEST_ID_ATTR_BEFORE_RE = /data-testid\s*=\s*['"`]$/;

function collectUnknownColorTokens(masked, filePath, seen, colorTokens) {
  if (!colorTokens || colorTokens.size === 0) {
    return [];
  }
  const results = [];
  TW_TOKEN_CLASS_RE.lastIndex = 0;
  let match;
  while ((match = TW_TOKEN_CLASS_RE.exec(masked)) !== null) {
    const fullClass = match[1];
    const name = match[3];
    const startOffset = match.index + match[0].indexOf(fullClass);
    const before = masked.slice(Math.max(0, startOffset - 24), startOffset);
    if (
      NON_TOKEN_EXACT_MATCHES.has(fullClass) ||
      TEST_ID_ATTR_BEFORE_RE.test(before) ||
      colorTokens.has(name) ||
      TW_NAMED_COLOR_NAME_RE.test(name) ||
      TW_BUILTIN_UTILITY_NAMES.has(name) ||
      TW_BUILTIN_PREFIX_RE.test(name)
    ) {
      continue;
    }
    const { line, col } = getLineCol(masked, startOffset);
    const dedupKey = `no-unknown-color-token:${line}:${col}`;
    if (!seen.has(dedupKey)) {
      seen.add(dedupKey);
      results.push({
        file: filePath,
        line,
        col,
        rule: 'no-unknown-color-token',
        snippet: fullClass,
      });
    }
  }
  return results;
}

function collectMatches(masked, regex, rule, filePath, seen) {
  const results = [];
  regex.lastIndex = 0;
  let match;
  while ((match = regex.exec(masked)) !== null) {
    const { line, col } = getLineCol(masked, match.index);
    const dedupKey = `${rule}:${line}:${col}`;
    if (!seen.has(dedupKey)) {
      seen.add(dedupKey);
      results.push({
        file: filePath,
        line,
        col,
        rule,
        snippet: match[0],
      });
    }
  }
  return results;
}

export function lintSource(content, filePath, { colorTokens } = {}) {
  const ext = path.extname(filePath).toLowerCase();
  if (!SCANNABLE_EXTS.has(ext)) {
    return [];
  }

  const masked = maskNonCode(content, ext);
  const seen = new Set();
  const violations = [];

  if (ext === '.css') {
    violations.push(...collectMatches(masked, CSS_RAW_COLOR_RE, 'no-raw-color', filePath, seen));
    return violations;
  }

  violations.push(...collectMatches(masked, TW_ARBITRARY_SHADOW_RE, 'no-arbitrary-shadow', filePath, seen));
  violations.push(...collectMatches(masked, TW_ARBITRARY_RADIUS_RE, 'no-arbitrary-radius', filePath, seen));
  violations.push(
    ...collectGroupMatches(masked, TW_NAMED_COLOR_RE, 'no-named-tailwind-color', filePath, seen),
  );
  violations.push(...collectUnknownColorTokens(masked, filePath, seen, colorTokens));

  // Avoid double-reporting arbitrary shadow as arbitrary color
  const maskedWithoutShadows = masked.replace(TW_ARBITRARY_SHADOW_RE, replaceWithSpaces);
  violations.push(
    ...collectMatches(maskedWithoutShadows, TW_ARBITRARY_COLOR_RE, 'no-raw-color', filePath, seen),
  );

  // Avoid double-reporting arbitrary Tailwind colors as raw color functions/literals
  const maskedWithoutTwColors = maskedWithoutShadows.replace(TW_ARBITRARY_COLOR_RE, replaceWithSpaces);
  violations.push(
    ...collectMatches(maskedWithoutTwColors, JSX_RAW_COLOR_ATTR_RE, 'no-raw-color', filePath, seen),
  );

  // Also catch raw hex strings and raw CSS color functions anywhere in TS/TSX strings/styles
  const maskedWithoutAttrs = maskedWithoutTwColors.replace(JSX_RAW_COLOR_ATTR_RE, replaceWithSpaces);
  violations.push(...collectMatches(maskedWithoutAttrs, RAW_HEX_LITERAL_RE, 'no-raw-color', filePath, seen));
  violations.push(...collectMatches(maskedWithoutAttrs, RAW_COLOR_FN_RE, 'no-raw-color', filePath, seen));

  return violations.sort((a, b) => a.line - b.line || a.col - b.col);
}

function isTestFile(relPath) {
  return (
    relPath.includes('/__tests__/') ||
    relPath.endsWith('.test.ts') ||
    relPath.endsWith('.test.tsx') ||
    relPath.endsWith('.spec.ts') ||
    relPath.endsWith('.spec.tsx')
  );
}

async function walkFiles(targetPath, rootDir, out) {
  let stat;
  try {
    stat = await fs.stat(targetPath);
  } catch (err) {
    if (err && typeof err === 'object' && 'code' in err && err.code === 'ENOENT') {
      return;
    }
    throw err;
  }

  if (stat.isFile()) {
    const rel = path.relative(rootDir, targetPath).replaceAll(path.sep, '/');
    if (SCANNABLE_EXTS.has(path.extname(rel)) && !EXCLUDED_REL_PATHS.has(rel) && !isTestFile(rel)) {
      out.push({ abs: targetPath, rel });
    }
    return;
  }

  const entries = await fs.readdir(targetPath, { withFileTypes: true });
  for (const entry of entries) {
    if (
      entry.name === 'node_modules' ||
      entry.name === 'dist' ||
      entry.name === '__tests__' ||
      entry.name === 'storybook-static' ||
      entry.name === '.verify'
    ) {
      continue;
    }
    await walkFiles(path.join(targetPath, entry.name), rootDir, out);
  }
}

export async function runTokenLint({ rootDir = webRoot, scopes = [] } = {}) {
  const colorTokens = await loadThemeColorTokens(rootDir);
  if (colorTokens.size === 0) {
    throw new Error(
      'token-lint failed: could not extract any --color-* tokens from src/styles/tokens.css @theme block.',
    );
  }
  const targets =
    scopes.length > 0 ? scopes.map((s) => path.resolve(rootDir, s)) : [path.resolve(rootDir, 'src')];

  const files = [];
  for (const target of targets) {
    await walkFiles(target, rootDir, files);
  }

  const uniqueFiles = new Map();
  for (const f of files) {
    uniqueFiles.set(f.rel, f.abs);
  }

  const violations = [];
  for (const [rel, abs] of [...uniqueFiles.entries()].sort((a, b) => a[0].localeCompare(b[0]))) {
    const content = await fs.readFile(abs, 'utf8');
    violations.push(...lintSource(content, rel, { colorTokens }));
  }

  return {
    scannedFiles: uniqueFiles.size,
    violations,
  };
}

function parseScopes(argv) {
  const scopes = [];
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--scope' && argv[i + 1]) {
      scopes.push(
        ...argv[i + 1]
          .split(',')
          .map((s) => s.trim())
          .filter(Boolean),
      );
      i += 1;
    } else if (arg.startsWith('--scope=')) {
      scopes.push(
        ...arg
          .slice('--scope='.length)
          .split(',')
          .map((s) => s.trim())
          .filter(Boolean),
      );
    }
  }
  return scopes;
}

async function main() {
  const scopes = parseScopes(process.argv.slice(2));
  const { scannedFiles, violations } = await runTokenLint({ rootDir: webRoot, scopes });

  if (violations.length > 0) {
    for (const v of violations) {
      console.error(`${v.file}:${v.line}:${v.col} [${v.rule}] ${v.snippet}`);
    }
    console.error(
      `\ntoken-lint failed: ${violations.length} violation(s) across ${scannedFiles} scanned file(s).`,
    );
    process.exit(1);
  }

  const scopeLabel = scopes.length > 0 ? ` (scope: ${scopes.join(', ')})` : '';
  console.log(`token-lint passed: 0 violations across ${scannedFiles} file(s)${scopeLabel}.`);
}

const isEntrypoint = process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isEntrypoint) {
  main().catch((err) => {
    console.error(err);
    process.exit(1);
  });
}
