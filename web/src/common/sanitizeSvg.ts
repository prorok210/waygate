const SVG_NAMESPACE = 'http://www.w3.org/2000/svg';

const FORBIDDEN_TAGS = new Set([
  'script',
  'foreignobject',
  'iframe',
  'object',
  'embed',
  'audio',
  'video',
  'style',
  'link',
  'meta',
]);

const ALLOWED_SVG_TAGS = new Set([
  'svg',
  'g',
  'path',
  'rect',
  'circle',
  'line',
  'polygon',
  'polyline',
  'defs',
  'title',
]);

/**
 * Explicit geometric/presentation attribute allowlist for QR SVG primitives.
 * Excludes paint-server/external-reference vectors (`filter`, `mask`, `clip-path`,
 * `cursor`, `marker-*`), inline CSS (`style`), event handlers (`on*`), and link
 * attributes (`href`, `xlink:href`, `src`).
 */
const ALLOWED_SVG_ATTRS = new Set([
  'xmlns',
  'viewbox',
  'width',
  'height',
  'd',
  'x',
  'y',
  'x1',
  'y1',
  'x2',
  'y2',
  'cx',
  'cy',
  'r',
  'rx',
  'ry',
  'points',
  'fill',
  'fill-rule',
  'fill-opacity',
  'stroke',
  'stroke-width',
  'stroke-linecap',
  'stroke-linejoin',
  'stroke-opacity',
  'opacity',
  'transform',
  'shape-rendering',
  'preserveaspectratio',
  'role',
  'aria-label',
  'aria-hidden',
  'focusable',
  'id',
  'class',
]);

const FORBIDDEN_URL_ATTRS = new Set(['href', 'xlink:href', 'src']);

const UNSAFE_URL_SCHEMES = ['javascript:', 'data:', 'vbscript:', 'http://', 'https://', '//'] as const;

/**
 * Strips all ASCII control characters (`\x00-\x20`, `\x7f`) and whitespace before
 * URL-scheme checks so obfuscated payloads like `java\tscript:` or `\x00javascript:`
 * cannot bypass scheme detection.
 */
export function normalizeSvgUrlValue(value: string): string {
  let out = '';
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code <= 0x20 || code === 0x7f) continue;
    const ch = value[i]!;
    if (/\s/.test(ch)) continue;
    out += ch;
  }
  return out.toLowerCase();
}

export function hasUnsafeSvgUrlScheme(value: string): boolean {
  const normalized = normalizeSvgUrlValue(value);
  return UNSAFE_URL_SCHEMES.some((scheme) => normalized.includes(scheme));
}

function isUnsafeAttributeValue(name: string, value: string, isRoot = false): boolean {
  const lowerName = name.toLowerCase();
  if (lowerName === 'xmlns') {
    return !isRoot || value.trim() !== SVG_NAMESPACE;
  }
  if (lowerName === 'style' || lowerName.startsWith('on')) return true;
  if (FORBIDDEN_URL_ATTRS.has(lowerName) || lowerName.endsWith(':href')) {
    // QR SVGs are strictly geometric primitives and never require href/xlink:href/src.
    return true;
  }
  if (!ALLOWED_SVG_ATTRS.has(lowerName)) {
    return true;
  }
  const normalized = normalizeSvgUrlValue(value);
  if (normalized.includes('\\')) {
    // Block CSS backslash-escape obfuscation (e.g. `\75 rl(...)`).
    return true;
  }
  if (UNSAFE_URL_SCHEMES.some((scheme) => normalized.includes(scheme))) {
    return true;
  }
  if (normalized.includes('url(')) {
    return true;
  }
  return false;
}

function isForeignNamespace(node: Element): boolean {
  return node.namespaceURI !== null && node.namespaceURI !== SVG_NAMESPACE;
}

function sanitizeElementTree(node: Element): void {
  const children = Array.from(node.children);
  for (const child of children) {
    const tag = child.tagName.toLowerCase();
    if (isForeignNamespace(child) || FORBIDDEN_TAGS.has(tag) || !ALLOWED_SVG_TAGS.has(tag)) {
      child.remove();
      continue;
    }

    for (const attr of Array.from(child.attributes)) {
      if (isUnsafeAttributeValue(attr.name, attr.value, false)) {
        child.removeAttribute(attr.name);
      }
    }

    sanitizeElementTree(child);
  }
}

/**
 * Sanitizes an inline `<svg>` string via DOMParser allowlisting and encodes it as
 * a safe `data:image/svg+xml` URI for rendering inside an `<img>` element.
 */
export function sanitizeSvgToDataUri(rawSvg: string | null | undefined): string | null {
  if (!rawSvg) return null;
  const trimmed = rawSvg.trim();
  if (!trimmed || !trimmed.toLowerCase().includes('<svg')) return null;

  if (typeof DOMParser === 'undefined' || typeof XMLSerializer === 'undefined') {
    return null;
  }

  try {
    const parser = new DOMParser();
    const doc = parser.parseFromString(trimmed, 'image/svg+xml');
    if (doc.querySelector('parsererror')) {
      return null;
    }

    const root = doc.documentElement;
    if (!root || root.tagName.toLowerCase() !== 'svg' || isForeignNamespace(root)) {
      return null;
    }

    for (const attr of Array.from(root.attributes)) {
      if (isUnsafeAttributeValue(attr.name, attr.value, true)) {
        root.removeAttribute(attr.name);
      }
    }

    if (!root.getAttribute('xmlns')) {
      root.setAttribute('xmlns', SVG_NAMESPACE);
    }

    sanitizeElementTree(root);

    const serialized = new XMLSerializer().serializeToString(root);
    if (!serialized || /<\s*script\b/i.test(serialized)) {
      return null;
    }

    return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(serialized)}`;
  } catch {
    return null;
  }
}
