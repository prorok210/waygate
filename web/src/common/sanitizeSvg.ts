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

function isUnsafeAttributeValue(name: string, value: string): boolean {
  const lowerName = name.toLowerCase();
  if (lowerName === 'style' || lowerName.startsWith('on')) return true;
  if (lowerName === 'href' || lowerName === 'xlink:href' || lowerName === 'src') {
    const trimmed = value.trim().toLowerCase();
    if (
      trimmed.startsWith('javascript:') ||
      trimmed.startsWith('data:') ||
      trimmed.startsWith('vbscript:') ||
      trimmed.startsWith('http://') ||
      trimmed.startsWith('https://') ||
      trimmed.startsWith('//')
    ) {
      return true;
    }
  }
  return false;
}

function sanitizeElementTree(node: Element): void {
  const children = Array.from(node.children);
  for (const child of children) {
    const tag = child.tagName.toLowerCase();
    if (FORBIDDEN_TAGS.has(tag) || !ALLOWED_SVG_TAGS.has(tag)) {
      child.remove();
      continue;
    }

    for (const attr of Array.from(child.attributes)) {
      if (isUnsafeAttributeValue(attr.name, attr.value)) {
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
    if (!root || root.tagName.toLowerCase() !== 'svg') {
      return null;
    }

    for (const attr of Array.from(root.attributes)) {
      if (isUnsafeAttributeValue(attr.name, attr.value)) {
        root.removeAttribute(attr.name);
      }
    }

    if (!root.getAttribute('xmlns')) {
      root.setAttribute('xmlns', 'http://www.w3.org/2000/svg');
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
