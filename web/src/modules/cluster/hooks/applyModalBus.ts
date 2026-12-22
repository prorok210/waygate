import { useEffect } from 'react';

type ApplyModalListener = () => void;

const listeners = new Set<ApplyModalListener>();

export function requestOpenApplyChangesModal(): boolean {
  if (listeners.size === 0) return false;
  for (const listener of listeners) {
    listener();
  }
  return true;
}

export function useApplyChangesModalTrigger(onOpen: () => void): void {
  useEffect(() => {
    listeners.add(onOpen);
    return () => {
      listeners.delete(onOpen);
    };
  }, [onOpen]);
}
