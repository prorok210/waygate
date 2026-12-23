export type DirtyGuardScope = 'node' | 'chain' | 'settings' | 'account' | 'admin' | 'subscription' | 'form';

export const ALL_DIRTY_GUARD_SCOPES: readonly DirtyGuardScope[] = [
  'node',
  'chain',
  'settings',
  'account',
  'admin',
  'subscription',
  'form',
];

export interface DirtyGuardEntry {
  scope?: DirtyGuardScope;
  nodeId?: number;
  isDirty: () => boolean;
  onRemoteUpdate: () => void;
}

const dirtyGuards = new Set<DirtyGuardEntry>();

export function registerDirtyGuard(entry: DirtyGuardEntry): () => void {
  dirtyGuards.add(entry);
  return () => {
    dirtyGuards.delete(entry);
  };
}

function resolveGuardScope(guard: DirtyGuardEntry): DirtyGuardScope {
  if (guard.scope) return guard.scope;
  return guard.nodeId !== undefined ? 'node' : 'form';
}

function matchesNodeDirtyGuard(guard: DirtyGuardEntry, nodeId: number): boolean {
  if (!guard.isDirty()) return false;
  if (guard.nodeId !== undefined) {
    return guard.nodeId === nodeId;
  }
  return guard.scope === 'node';
}

export function hasDirtyGuardForNode(nodeId: number): boolean {
  let matched = false;
  for (const guard of dirtyGuards) {
    if (matchesNodeDirtyGuard(guard, nodeId)) {
      guard.onRemoteUpdate();
      matched = true;
    }
  }
  return matched;
}

export function hasDirtyGuardForScope(scope: DirtyGuardScope): boolean {
  let matched = false;
  for (const guard of dirtyGuards) {
    if (!guard.isDirty()) continue;
    if (resolveGuardScope(guard) === scope) {
      guard.onRemoteUpdate();
      matched = true;
    }
  }
  return matched;
}

export function hasAnyDirtyGuard(scopes: readonly DirtyGuardScope[] = ALL_DIRTY_GUARD_SCOPES): boolean {
  const allowed = new Set<DirtyGuardScope>(scopes);
  for (const guard of dirtyGuards) {
    if (guard.isDirty() && allowed.has(resolveGuardScope(guard))) {
      return true;
    }
  }
  return false;
}
