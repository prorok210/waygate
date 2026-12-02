import type { SyntaxToken } from '../../model/configSyntax';

export function renderSyntaxTokens(tokens: readonly SyntaxToken[]) {
  if (tokens.length === 0) return ' ';
  return tokens.map((tok, idx) => {
    switch (tok.kind) {
      case 'key':
        return (
          <span key={idx} className="text-syntax-key">
            {tok.text}
          </span>
        );
      case 'string':
        return (
          <span key={idx} className="text-syntax-string">
            {tok.text}
          </span>
        );
      case 'number':
        return (
          <span key={idx} className="text-syntax-number">
            {tok.text}
          </span>
        );
      case 'keyword':
        return (
          <span key={idx} className="text-accent-signal">
            {tok.text}
          </span>
        );
      case 'punct':
        return (
          <span key={idx} className="text-syntax-punct">
            {tok.text}
          </span>
        );
      case 'comment':
        return (
          <span key={idx} className="text-fg-muted italic">
            {tok.text}
          </span>
        );
      case 'redacted':
        return (
          <span
            key={idx}
            className="mx-0.5 inline-block rounded-sm bg-diff-redact px-1.5 py-0.5 text-[0.75rem] font-semibold text-warn"
          >
            {tok.text}
          </span>
        );
      default:
        return <span key={idx}>{tok.text}</span>;
    }
  });
}
