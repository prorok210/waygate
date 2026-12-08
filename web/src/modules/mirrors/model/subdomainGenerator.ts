import type { MirrorSubdomainStrategy } from './mirrorSettings';
import { normalizeZoneName } from './mirrorSettings';

const ADJECTIVES = [
  'amber',
  'aspen',
  'azure',
  'birch',
  'brisk',
  'bright',
  'calm',
  'cedar',
  'clear',
  'cobalt',
  'coral',
  'crisp',
  'dusk',
  'fern',
  'flint',
  'frost',
  'glade',
  'golden',
  'granite',
  'hazel',
  'ivory',
  'jade',
  'larch',
  'linden',
  'lunar',
  'maple',
  'misty',
  'moss',
  'north',
  'ochre',
  'olive',
  'opal',
  'pine',
  'plain',
  'quartz',
  'quiet',
  'river',
  'rowan',
  'sage',
  'sandy',
  'silver',
  'slate',
  'solar',
  'south',
  'spruce',
  'steady',
  'stone',
  'sunny',
  'swift',
  'timber',
  'topaz',
  'velvet',
  'vernal',
  'warm',
  'west',
  'willow',
] as const;

const NOUNS = [
  'alder',
  'arch',
  'atlas',
  'bay',
  'beacon',
  'bloom',
  'breeze',
  'bridge',
  'brook',
  'cairn',
  'canyon',
  'cape',
  'cliff',
  'cloud',
  'coast',
  'cove',
  'creek',
  'crest',
  'dale',
  'delta',
  'dune',
  'field',
  'fjord',
  'forest',
  'garden',
  'glacier',
  'grove',
  'harbor',
  'haven',
  'heath',
  'hill',
  'hollow',
  'horizon',
  'inlet',
  'island',
  'knoll',
  'lagoon',
  'lake',
  'landing',
  'leaf',
  'ledge',
  'meadow',
  'mesa',
  'moor',
  'oasis',
  'orchard',
  'pass',
  'peak',
  'pebble',
  'plaza',
  'pond',
  'ridge',
  'shore',
  'spring',
  'summit',
  'terrace',
  'trail',
  'vale',
  'valley',
  'vista',
] as const;

const INFRA_WORDS = [
  'assets',
  'static',
  'media',
  'files',
  'docs',
  'content',
  'archive',
  'storage',
  'portal',
  'feed',
  'updates',
  'cache',
  'images',
  'library',
  'mirror',
  'catalog',
  'bundle',
  'stream',
  'public',
  'origin',
  'delivery',
  'pages',
  'resources',
  'cdn',
  'data',
  'sync',
  'hub',
  'shelf',
  'vault',
  'depot',
] as const;

const SUBDOMAIN_LABEL_RE = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

export function normalizeSubdomainInput(raw: string): string {
  return raw
    .trim()
    .toLowerCase()
    .replace(/^\.+|\.+$/g, '');
}

export function isValidSubdomainLabel(raw: string): boolean {
  const clean = normalizeSubdomainInput(raw);
  if (!clean || clean.length > 180) return false;
  if (/[\s/*:?#\\]/.test(clean)) return false;
  return clean.split('.').every((lbl) => SUBDOMAIN_LABEL_RE.test(lbl));
}

export function composeMirrorDomain(subdomain: string, zoneName: string): string {
  const cleanSub = normalizeSubdomainInput(subdomain);
  const cleanZone = normalizeZoneName(zoneName);
  if (!cleanZone) return cleanSub;
  if (!cleanSub) return '';
  return `${cleanSub}.${cleanZone}`;
}

function randomIndex(length: number, rng?: () => number): number {
  if (rng) {
    const val = Math.floor(rng() * length);
    return Math.max(0, Math.min(length - 1, val));
  }
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    const buf = new Uint32Array(1);
    crypto.getRandomValues(buf);
    return (buf[0] ?? 0) % length;
  }
  return Math.floor(Math.random() * length);
}

function pickFrom<T>(items: readonly T[], rng?: () => number): T {
  return items[randomIndex(items.length, rng)]!;
}

function sanitizePrefix(raw?: string): string {
  const cleaned = (raw ?? '')
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 24);
  return cleaned || 'cdn';
}

export interface GenerateSubdomainOptions {
  strategy?: MirrorSubdomainStrategy;
  prefix?: string;
  zoneName?: string;
  existingDomains?: readonly string[] | ReadonlySet<string>;
  excludeLabel?: string;
  rng?: () => number;
}

export function generateSubdomainLabel(options: GenerateSubdomainOptions = {}): string {
  const strategy = options.strategy ?? 'word_pair';
  const cleanZone = normalizeZoneName(options.zoneName ?? '');
  const excludeLower = normalizeSubdomainInput(options.excludeLabel ?? '');
  const used = new Set<string>();
  if (options.existingDomains) {
    for (const d of options.existingDomains) {
      used.add(d.trim().toLowerCase().replace(/\.$/, ''));
    }
  }

  const buildCandidate = (attempt: number): string => {
    switch (strategy) {
      case 'word_number': {
        const word = pickFrom(INFRA_WORDS, options.rng);
        const num = 10 + randomIndex(90, options.rng);
        return `${word}-${num}`;
      }
      case 'prefix_word': {
        const pfx = sanitizePrefix(options.prefix);
        const word = pickFrom(NOUNS, options.rng);
        if (attempt > 16) {
          const num = 10 + randomIndex(90, options.rng);
          return `${pfx}-${word}-${num}`;
        }
        return `${pfx}-${word}`;
      }
      case 'word_pair':
      default: {
        const adj = pickFrom(ADJECTIVES, options.rng);
        const noun = pickFrom(NOUNS, options.rng);
        if (attempt > 24) {
          const num = 10 + randomIndex(90, options.rng);
          return `${adj}-${noun}-${num}`;
        }
        return `${adj}-${noun}`;
      }
    }
  };

  for (let attempt = 0; attempt < 40; attempt += 1) {
    const candidate = buildCandidate(attempt);
    if (excludeLower && candidate === excludeLower) continue;
    const fqdn = cleanZone ? `${candidate}.${cleanZone}` : candidate;
    if (!used.has(fqdn) && !used.has(candidate)) {
      return candidate;
    }
  }

  const fallbackWord = pickFrom(NOUNS, options.rng);
  const fallbackNum = 100 + randomIndex(900, options.rng);
  return `${fallbackWord}-${fallbackNum}`;
}
