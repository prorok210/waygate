import { useEffect, useRef } from 'react';

/**
 * Registers a stable imperative API proxy with a parent host once on mount and
 * updates the underlying delegate across renders without triggering repeated
 * detach/re-register churn.
 */
export function useImperativeBridge<T>(
  latest: T,
  createProxy: (latestRef: { readonly current: T }) => T,
  onRegister?: (api: T | null) => void,
): void {
  const latestRef = useRef(latest);
  const proxyRef = useRef<T | null>(null);

  useEffect(() => {
    latestRef.current = latest;
  });

  useEffect(() => {
    if (!onRegister) return;
    if (!proxyRef.current) {
      proxyRef.current = createProxy(latestRef);
    }
    onRegister(proxyRef.current);
    return () => {
      onRegister(null);
    };
  }, [createProxy, onRegister]);
}
