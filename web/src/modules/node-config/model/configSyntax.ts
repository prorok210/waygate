export type SyntaxTokenKind =
  'key' | 'string' | 'number' | 'keyword' | 'punct' | 'redacted' | 'comment' | 'plain';

export interface SyntaxToken {
  kind: SyntaxTokenKind;
  text: string;
}

import { type DiffLine, computeLineDiff } from '@/common/lineDiff';

export type { DiffLine };
export { computeLineDiff };

export interface SideBySideRow {
  leftLineNo: number | null;
  leftType: 'same' | 'add' | 'empty';
  leftText: string;
  rightLineNo: number | null;
  rightType: 'same' | 'del' | 'empty';
  rightText: string;
}

const REDACTED_MARKER = '[REDACTED]';

function splitRedactedSegments(text: string): SyntaxToken[] {
  if (!text.includes(REDACTED_MARKER)) {
    return [];
  }
  const parts = text.split(REDACTED_MARKER);
  const out: SyntaxToken[] = [];
  for (let i = 0; i < parts.length; i += 1) {
    const chunk = parts[i];
    if (chunk) {
      out.push({ kind: 'string', text: chunk });
    }
    if (i < parts.length - 1) {
      out.push({ kind: 'redacted', text: REDACTED_MARKER });
    }
  }
  return out;
}

export function tokenizeJsonLine(line: string): SyntaxToken[] {
  const tokens: SyntaxToken[] = [];
  const pattern =
    /("(?:\\.|[^"\\])*")(\s*:)?|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)|\b(true|false|null)\b|([{}[\],:])|(\[REDACTED\])/g;

  let lastIndex = 0;
  let match: RegExpExecArray | null = pattern.exec(line);
  while (match !== null) {
    if (match.index > lastIndex) {
      tokens.push({ kind: 'plain', text: line.slice(lastIndex, match.index) });
    }

    const [, quoted, colonPart, num, kw, punct, redacted] = match;
    if (quoted !== undefined) {
      if (colonPart !== undefined) {
        tokens.push({ kind: 'key', text: quoted });
        tokens.push({ kind: 'punct', text: colonPart });
      } else if (quoted.includes(REDACTED_MARKER)) {
        tokens.push({ kind: 'punct', text: '"' });
        const inner = quoted.slice(1, -1);
        tokens.push(...splitRedactedSegments(inner));
        tokens.push({ kind: 'punct', text: '"' });
      } else {
        tokens.push({ kind: 'string', text: quoted });
      }
    } else if (num !== undefined) {
      tokens.push({ kind: 'number', text: num });
    } else if (kw !== undefined) {
      tokens.push({ kind: 'keyword', text: kw });
    } else if (punct !== undefined) {
      tokens.push({ kind: 'punct', text: punct });
    } else if (redacted !== undefined) {
      tokens.push({ kind: 'redacted', text: redacted });
    }

    lastIndex = pattern.lastIndex;
    match = pattern.exec(line);
  }

  if (lastIndex < line.length) {
    tokens.push({ kind: 'plain', text: line.slice(lastIndex) });
  }
  return tokens;
}

const HAPROXY_KEYWORDS = new Set([
  'global',
  'defaults',
  'frontend',
  'backend',
  'listen',
  'bind',
  'server',
  'mode',
  'option',
  'timeout',
  'use_backend',
  'default_backend',
  'tcp-request',
  'acl',
  'log',
  'maxconn',
  'balance',
  'check',
  'send-proxy-v2',
]);

export function tokenizeHaproxyLine(line: string): SyntaxToken[] {
  const commentIdx = line.indexOf('#');
  const codePart = commentIdx >= 0 ? line.slice(0, commentIdx) : line;
  const commentPart = commentIdx >= 0 ? line.slice(commentIdx) : '';

  const tokens: SyntaxToken[] = [];
  const wordRe = /(\[REDACTED\]|\S+|\s+)/g;
  let match: RegExpExecArray | null = wordRe.exec(codePart);
  let seenKeyword = false;

  while (match !== null) {
    const seg = match[0];
    if (/^\s+$/.test(seg)) {
      tokens.push({ kind: 'plain', text: seg });
    } else if (seg.includes(REDACTED_MARKER)) {
      tokens.push(...splitRedactedSegments(seg));
    } else if (!seenKeyword && HAPROXY_KEYWORDS.has(seg)) {
      seenKeyword = true;
      tokens.push({ kind: 'key', text: seg });
    } else if (/^\d+(?:ms|s|m|h|d)?$/.test(seg)) {
      tokens.push({ kind: 'number', text: seg });
    } else if (seg.includes(':') || seg.includes('.')) {
      tokens.push({ kind: 'string', text: seg });
    } else {
      tokens.push({ kind: 'plain', text: seg });
    }
    match = wordRe.exec(codePart);
  }

  if (commentPart) {
    tokens.push({ kind: 'comment', text: commentPart });
  }
  return tokens;
}

export function tokenizeConfigLine(line: string, format: string): SyntaxToken[] {
  if (format === 'haproxy') {
    return tokenizeHaproxyLine(line);
  }
  return tokenizeJsonLine(line);
}

export function formatConfigForDisplay(text: string, format: string): string {
  if (!text || format !== 'json') {
    return text;
  }
  try {
    const parsed: unknown = JSON.parse(text);
    return JSON.stringify(parsed, null, 2);
  } catch {
    return text;
  }
}

export function countDiffChanges(diff: readonly DiffLine[]): {
  added: number;
  removed: number;
  total: number;
} {
  let added = 0;
  let removed = 0;
  for (const line of diff) {
    if (line.type === 'add') added += 1;
    else if (line.type === 'del') removed += 1;
  }
  return { added, removed, total: added + removed };
}

export function buildSideBySideRows(diff: DiffLine[]): SideBySideRow[] {
  const rows: SideBySideRow[] = [];
  let idx = 0;

  while (idx < diff.length) {
    const item = diff[idx]!;
    if (item.type === 'same') {
      rows.push({
        leftLineNo: item.candidateLineNo,
        leftType: 'same',
        leftText: item.text,
        rightLineNo: item.deployedLineNo,
        rightType: 'same',
        rightText: item.text,
      });
      idx += 1;
      continue;
    }

    const adds: DiffLine[] = [];
    const dels: DiffLine[] = [];
    while (idx < diff.length && diff[idx]!.type !== 'same') {
      if (diff[idx]!.type === 'add') adds.push(diff[idx]!);
      else dels.push(diff[idx]!);
      idx += 1;
    }

    const pairCount = Math.max(adds.length, dels.length);
    for (let k = 0; k < pairCount; k += 1) {
      const a = adds[k];
      const d = dels[k];
      rows.push({
        leftLineNo: a ? a.candidateLineNo : null,
        leftType: a ? 'add' : 'empty',
        leftText: a ? a.text : '',
        rightLineNo: d ? d.deployedLineNo : null,
        rightType: d ? 'del' : 'empty',
        rightText: d ? d.text : '',
      });
    }
  }

  return rows;
}

export function formatByteBudget(bytes: number, maxBytes: number, lang: 'en' | 'ru' = 'en'): string {
  const formatSingle = (b: number) => {
    if (b >= 1024 * 1024) return `${(b / (1024 * 1024)).toFixed(2)} ${formatBinaryUnit('MiB', lang)}`;
    if (b >= 1024) return `${(b / 1024).toFixed(1)} ${formatBinaryUnit('KiB', lang)}`;
    return `${b} ${formatBinaryUnit('B', lang)}`;
  };
  const maxLabel =
    maxBytes >= 1024 * 1024
      ? `${Math.round(maxBytes / (1024 * 1024))} ${formatBinaryUnit('MiB', lang)}`
      : `${Math.round(maxBytes / 1024)} ${formatBinaryUnit('KiB', lang)}`;
  return `${formatSingle(bytes)} / ${maxLabel}`;
}

import { formatBinaryUnit } from '@/common/format';
export { stableJson } from '@/common/stableJson';
