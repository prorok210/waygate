/**
 * Formats a single-line POSIX shell join command into readable multi-line
 * continuations outside quotes so flags never truncate or break mid-token.
 */
export function formatJoinCommandMultiline(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed || trimmed.includes('\n')) return trimmed;

  const tokens: string[] = [];
  let current = '';
  let quote: "'" | '"' | null = null;

  for (let i = 0; i < trimmed.length; i += 1) {
    const ch = trimmed[i]!;
    if (quote) {
      current += ch;
      if (ch === quote) quote = null;
      continue;
    }
    if (ch === "'" || ch === '"') {
      quote = ch;
      current += ch;
      continue;
    }
    if (/\s/.test(ch)) {
      if (current) {
        tokens.push(current);
        current = '';
      }
      continue;
    }
    current += ch;
  }
  if (current) tokens.push(current);

  const lines: string[] = [];
  let line: string[] = [];
  const flush = () => {
    if (line.length > 0) {
      lines.push(line.join(' '));
      line = [];
    }
  };

  for (let i = 0; i < tokens.length; i += 1) {
    const tok = tokens[i]!;
    const isLongFlag = tok.startsWith('--') && tok.length > 2;
    const isPipe = tok === '|';
    const isAgentCmd =
      tok === 'waygate-agent' && line.length > 0 && line[0]?.startsWith('WAYGATE_JOIN_TOKEN=');

    if ((isPipe || isAgentCmd || isLongFlag) && line.length > 0) {
      flush();
    }
    line.push(tok);
  }
  flush();

  if (lines.length <= 1) return trimmed;
  return lines
    .map((part, idx) => (idx === 0 ? `${part} \\` : idx < lines.length - 1 ? `  ${part} \\` : `  ${part}`))
    .join('\n');
}
