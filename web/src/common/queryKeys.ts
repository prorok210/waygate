export function createQueryKeys<const Scope extends string>(scope: Scope) {
  return {
    all: [scope] as const,
    of: <const Parts extends readonly unknown[]>(...parts: Parts) => [scope, ...parts] as const,
  };
}
