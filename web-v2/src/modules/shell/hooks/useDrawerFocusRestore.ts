import { useEffect, useRef } from 'react';
import type { RefObject } from 'react';

export interface DrawerFocusRestoreOptions {
  fallbackRef?: RefObject<HTMLElement | null>;
  clearPrimaryOnClose?: boolean;
}

export function useDrawerFocusRestore(
  open: boolean,
  anchorRef?: RefObject<HTMLElement | null>,
  pathname?: string,
  options?: DrawerFocusRestoreOptions,
) {
  const wasOpenRef = useRef(false);
  const openedPathnameRef = useRef(pathname);
  const fallbackRef = options?.fallbackRef;
  const clearPrimaryOnClose = options?.clearPrimaryOnClose ?? false;

  useEffect(() => {
    if (open && !wasOpenRef.current) {
      wasOpenRef.current = true;
      openedPathnameRef.current = pathname;
      return;
    }

    if (!open && wasOpenRef.current) {
      wasOpenRef.current = false;
      const routeChanged = pathname !== undefined && openedPathnameRef.current !== pathname;
      const target = anchorRef?.current ?? fallbackRef?.current ?? null;
      if (clearPrimaryOnClose && anchorRef) {
        anchorRef.current = null;
      }
      if (!routeChanged && target && target.isConnected) {
        target.focus();
      }
    }
  }, [open, anchorRef, fallbackRef, clearPrimaryOnClose, pathname]);
}
