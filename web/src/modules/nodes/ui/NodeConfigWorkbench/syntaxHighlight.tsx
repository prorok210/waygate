import type { SyntaxToken } from '../../model/configSyntax';

export interface RenderSyntaxOptions {
  disableItalic?: boolean;
}

export function renderSyntaxTokens(tokens: readonly SyntaxToken[], options?: RenderSyntaxOptions) {
  if (tokens.length === 0) return ' ';
  const mutedClass = options?.disableItalic ? 'text-fg-muted' : 'text-fg-muted italic';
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
          <span key={idx} className={mutedClass}>
            {tok.text}
          </span>
        );
      case 'redacted':
        return (
          <span key={idx} className={mutedClass}>
            {tok.text}
          </span>
        );
      default:
        return <span key={idx}>{tok.text}</span>;
    }
  });
}
