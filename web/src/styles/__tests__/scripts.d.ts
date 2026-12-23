declare module '*/scripts/token-lint.mjs' {
  export interface TokenLintViolation {
    file: string;
    line: number;
    col: number;
    rule:
      | 'no-raw-color'
      | 'no-arbitrary-radius'
      | 'no-arbitrary-shadow'
      | 'no-named-tailwind-color'
      | 'no-unknown-color-token';
    snippet: string;
  }

  export function maskNonCode(content: string, ext: string): string;
  export function extractThemeColorTokens(tokensCss: string): Set<string>;
  export function loadThemeColorTokens(rootDir?: string): Promise<Set<string>>;
  export function lintSource(
    content: string,
    filePath: string,
    options?: { colorTokens?: Set<string> },
  ): TokenLintViolation[];
  export function runTokenLint(options?: {
    rootDir?: string;
    scopes?: string[];
  }): Promise<{ scannedFiles: number; violations: TokenLintViolation[] }>;
}

declare module '*/scripts/build-tokens.mjs' {
  export function renderTokensCss(tokens: unknown): string;
}

declare module '*/scripts/arch-check.mjs' {
  export function findCycles(graph: Map<string, Set<string>>): string[][];
  export function runArchCheck(options?: { rootDir?: string; lineCeiling?: number }): Promise<{
    moduleCount: number;
    missingBarrels: string[];
    cycles: string[][];
    oversizedFiles: Array<{ file: string; lines: number }>;
  }>;
}
