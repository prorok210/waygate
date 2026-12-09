import { useCallback, useState } from 'react';

const SIDEBAR_STORAGE_KEY = 'waygate.sidebar.expanded';

function readInitialSidebarExpanded(defaultExpanded: boolean): boolean {
  if (typeof window === 'undefined') return defaultExpanded;
  try {
    const raw = window.localStorage.getItem(SIDEBAR_STORAGE_KEY);
    if (raw === 'true') return true;
    if (raw === 'false') return false;
  } catch {
    // Ignore storage access errors (private browsing / restricted storage)
  }
  return defaultExpanded;
}

export function useSidebarExpanded(defaultExpanded = true) {
  const [expanded, setExpandedState] = useState<boolean>(() => readInitialSidebarExpanded(defaultExpanded));

  const setExpanded = useCallback((next: boolean) => {
    setExpandedState(next);
    if (typeof window === 'undefined') return;
    try {
      window.localStorage.setItem(SIDEBAR_STORAGE_KEY, String(next));
    } catch {
      // Ignore storage write errors
    }
  }, []);

  const toggleExpanded = useCallback(() => {
    setExpandedState((prev) => {
      const next = !prev;
      if (typeof window !== 'undefined') {
        try {
          window.localStorage.setItem(SIDEBAR_STORAGE_KEY, String(next));
        } catch {
          // Ignore storage write errors
        }
      }
      return next;
    });
  }, []);

  return { expanded, setExpanded, toggleExpanded } as const;
}
