export type DirtyGuardScope = 'node' | 'chain' | 'settings' | 'account' | 'admin' | 'subscription' | 'form';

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
