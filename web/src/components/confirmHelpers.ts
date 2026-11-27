export interface DeleteConfirmController<T> {
  stage: (target: T) => void;
  cancel: () => void;
  confirm: () => Promise<boolean>;
}

export async function executeConfirmedDelete<T>(
  pending: T | null,
  clearPending: () => void,
  onDelete: (target: T) => Promise<void>
): Promise<boolean> {
  if (!pending) {
    return false;
  }
  try {
    await onDelete(pending);
    return true;
  } finally {
    clearPending();
  }
}

export function createDeleteConfirmController<T>(opts: {
  getPending: () => T | null;
  setPending: (next: T | null) => void;
  onDelete: (target: T) => Promise<void>;
}): DeleteConfirmController<T> {
  return {
    stage(target: T) {
      opts.setPending(target);
    },
    cancel() {
      opts.setPending(null);
    },
    confirm() {
      return executeConfirmedDelete(
        opts.getPending(),
        () => opts.setPending(null),
        opts.onDelete
      );
    }
  };
}
