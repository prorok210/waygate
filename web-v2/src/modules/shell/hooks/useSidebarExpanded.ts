import { useCallback, useState } from 'react';

export const SIDEBAR_EXPANDED_STORAGE_KEY = 'waygate.sidebar.expanded';

function readStoredSidebarExpanded(): boolean {
  if (typeof window === 'undefined') return false;
  try {
    return window.localStorage.getItem(SIDEBAR_EXPANDED_STORAGE_KEY) === 'true';
  } catch {
    return false;
  }
}

function writeStoredSidebarExpanded(expanded: boolean): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(SIDEBAR_EXPANDED_STORAGE_KEY, String(expanded));
  } catch {
    // Ignore storage quota or privacy-mode errors.
  }
}

export function useSidebarExpanded(): readonly [boolean, (expanded: boolean) => void] {
  const [expanded, setExpandedState] = useState<boolean>(readStoredSidebarExpanded);

  const setExpanded = useCallback((next: boolean) => {
    setExpandedState(next);
    writeStoredSidebarExpanded(next);
  }, []);

  return [expanded, setExpanded] as const;
}
