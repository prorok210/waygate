import { useEffect, useRef } from 'react';

export function useRouteCloseDrawer(pathname: string, onClose: () => void) {
  const prevPathnameRef = useRef(pathname);

  useEffect(() => {
    if (prevPathnameRef.current !== pathname) {
      prevPathnameRef.current = pathname;
      onClose();
    }
  }, [pathname, onClose]);
}
