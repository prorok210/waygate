export type SyncWarningHandler = (warning: string) => void;

const syncWarningHandlers = new Set<SyncWarningHandler>();

export function registerSyncWarningHandler(handler: SyncWarningHandler): () => void {
  syncWarningHandlers.add(handler);
  return () => {
    syncWarningHandlers.delete(handler);
  };
}

export function notifySyncWarningHandlers(warning: string): void {
  for (const handler of syncWarningHandlers) {
    handler(warning);
  }
}
