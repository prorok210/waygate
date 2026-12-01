import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const webRoot = path.resolve(__dirname, '..');

const MODULE_IMPORT_RE = /(?:from|import)\s+['"]@\/modules\/([a-zA-Z0-9_-]+)(?:\/[^'"]*)?['"]/g;
const LINE_CEILING = 450;

function isTestOrGenerated(relPath) {
  return (
    relPath.includes('/__tests__/') ||
    relPath.endsWith('.test.ts') ||
    relPath.endsWith('.test.tsx') ||
    relPath.endsWith('.spec.ts') ||
    relPath.endsWith('.spec.tsx') ||
    relPath.endsWith('.generated.ts')
  );
}

async function collectTsFiles(dir, rootDir, out) {
  let entries;
  try {
    entries = await fs.readdir(dir, { withFileTypes: true });
  } catch (err) {
    if (err && typeof err === 'object' && 'code' in err && err.code === 'ENOENT') {
      return;
    }
    throw err;
  }

  for (const entry of entries) {
    if (entry.name === 'node_modules' || entry.name === 'dist' || entry.name === '__tests__') {
      continue;
    }
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      await collectTsFiles(full, rootDir, out);
    } else if (entry.name.endsWith('.ts') || entry.name.endsWith('.tsx')) {
      const rel = path.relative(rootDir, full).replaceAll(path.sep, '/');
      if (!isTestOrGenerated(rel)) {
        out.push({ abs: full, rel });
      }
    }
  }
}

/**
 * 3-color DFS cycle detector on a directed module adjacency graph.
 * Returns array of cycle paths (e.g. [['a', 'b', 'a']]).
 */
export function findCycles(graph) {
  const WHITE = 0;
  const GRAY = 1;
  const BLACK = 2;

  const color = new Map();
  const stack = [];
  const cycles = [];

  for (const node of graph.keys()) {
    color.set(node, WHITE);
  }

  function dfs(node) {
    color.set(node, GRAY);
    stack.push(node);

    const neighbors = graph.get(node) ?? new Set();
    for (const next of neighbors) {
      if (!graph.has(next)) continue;
      const nextColor = color.get(next) ?? WHITE;
      if (nextColor === GRAY) {
        const startIdx = stack.indexOf(next);
        if (startIdx >= 0) {
          cycles.push([...stack.slice(startIdx), next]);
        }
      } else if (nextColor === WHITE) {
        dfs(next);
      }
    }

    stack.pop();
    color.set(node, BLACK);
  }

  for (const node of [...graph.keys()].sort()) {
    if ((color.get(node) ?? WHITE) === WHITE) {
      dfs(node);
    }
  }

  return cycles;
}

export async function runArchCheck({ rootDir = webRoot, lineCeiling = LINE_CEILING } = {}) {
  const modulesRoot = path.resolve(rootDir, 'src/modules');
  const graph = new Map();
  const missingBarrels = [];

  let moduleEntries = [];
  try {
    moduleEntries = await fs.readdir(modulesRoot, { withFileTypes: true });
  } catch (err) {
    if (!(err && typeof err === 'object' && 'code' in err && err.code === 'ENOENT')) {
      throw err;
    }
  }

  const moduleDirs = moduleEntries
    .filter((e) => e.isDirectory())
    .map((e) => e.name)
    .sort();

  for (const mod of moduleDirs) {
    graph.set(mod, new Set());
    const modDir = path.join(modulesRoot, mod);
    try {
      await fs.access(path.join(modDir, 'index.ts'));
    } catch {
      missingBarrels.push(`src/modules/${mod}/index.ts`);
    }

    const files = [];
    await collectTsFiles(modDir, rootDir, files);
    for (const file of files) {
      const content = await fs.readFile(file.abs, 'utf8');
      // Strip comments so commented-out imports don't create false edges
      const stripped = content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/(^|[^:\\])\/\/[^\n]*/g, '$1');
      MODULE_IMPORT_RE.lastIndex = 0;
      let match;
      while ((match = MODULE_IMPORT_RE.exec(stripped)) !== null) {
        const target = match[1];
        if (target && target !== mod) {
          graph.get(mod).add(target);
        }
      }
    }
  }

  const cycles = findCycles(graph);

  // Report files exceeding line ceiling across src/
  const allSrcFiles = [];
  await collectTsFiles(path.resolve(rootDir, 'src'), rootDir, allSrcFiles);
  const oversizedFiles = [];
  for (const file of allSrcFiles) {
    const content = await fs.readFile(file.abs, 'utf8');
    const lines = content.split('\n').length;
    if (lines > lineCeiling) {
      oversizedFiles.push({ file: file.rel, lines });
    }
  }
  oversizedFiles.sort((a, b) => b.lines - a.lines);

  return {
    moduleCount: moduleDirs.length,
    missingBarrels,
    cycles,
    oversizedFiles,
  };
}

async function main() {
  const result = await runArchCheck({ rootDir: webRoot });

  if (result.oversizedFiles.length > 0) {
    const newLayerOversized = result.oversizedFiles.filter(
      (f) => !f.file.startsWith('src/features/') && !f.file.startsWith('src/components/'),
    );
    if (newLayerOversized.length > 0) {
      console.warn(`arch-check: ${newLayerOversized.length} new-layer file(s) exceed ${LINE_CEILING} lines:`);
      for (const item of newLayerOversized) {
        console.warn(`  [size] ${item.file} (${item.lines} lines)`);
      }
    }
  }

  let failed = false;
  if (result.missingBarrels.length > 0) {
    failed = true;
    for (const barrel of result.missingBarrels) {
      console.error(`arch-check error: missing module barrel ${barrel}`);
    }
  }

  if (result.cycles.length > 0) {
    failed = true;
    for (const cycle of result.cycles) {
      console.error(`arch-check error: module cycle detected: ${cycle.join(' -> ')}`);
    }
  }

  if (failed) {
    process.exit(1);
  }

  console.log(`arch-check passed: ${result.moduleCount} module(s), 0 cycles, all barrels present.`);
}

const isEntrypoint = process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isEntrypoint) {
  main().catch((err) => {
    console.error(err);
    process.exit(1);
  });
}
