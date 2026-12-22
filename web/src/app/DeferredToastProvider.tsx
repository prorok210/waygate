import { Component, Suspense, lazy, useCallback, useMemo, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { ToastContext, type ToastContextValue, type ToastInput } from '@/common/ui/ToastContext';

const LazyToastHost = lazy(() => import('@/common/ui/ToastProvider').then((m) => ({ default: m.ToastHost })));

class ToastHostErrorBoundary extends Component<
  { children: ReactNode; onChunkError?: () => void },
  { failed: boolean }
> {
  override state = { failed: false };

  static getDerivedStateFromError(): { failed: boolean } {
    return { failed: true };
  }

  override componentDidCatch(): void {
    this.props.onChunkError?.();
  }

  override render() {
    if (this.state.failed) {
      return null;
    }
    return this.props.children;
  }
}

/**
 * Lightweight root toast provider that keeps `@base-ui/react/toast` and its
 * overlay/floating-ui vendor chunk off the `/login` critical path.
 *
 * The real `ToastHost` mounts lazily on the first `toast()` call (queuing and
 * replaying any calls that arrive while the chunk loads) without ever remounting
 * `children`.
 */
export function DeferredToastProvider({ children }: { children: ReactNode }) {
  const [hostRequested, setHostRequested] = useState(false);
  const apiRef = useRef<ToastContextValue | null>(null);
  const counterRef = useRef(0);
  const pendingQueueRef = useRef<ToastInput[]>([]);

  const handleRegister = useCallback((api: ToastContextValue | null) => {
    apiRef.current = api;
    if (api && pendingQueueRef.current.length > 0) {
      const queued = pendingQueueRef.current.splice(0);
      for (const item of queued) {
        api.toast(item);
      }
    }
  }, []);

  const toast = useCallback((input: ToastInput): string => {
    if (apiRef.current) {
      return apiRef.current.toast(input);
    }
    counterRef.current += 1;
    const id = input.id ?? `toast-${Date.now()}-${counterRef.current}`;
    pendingQueueRef.current.push({ ...input, id });
    setHostRequested(true);
    return id;
  }, []);

  const dismiss = useCallback((id: string) => {
    if (apiRef.current) {
      apiRef.current.dismiss(id);
      return;
    }
    pendingQueueRef.current = pendingQueueRef.current.filter((item) => item.id !== id);
  }, []);

  const handleChunkError = useCallback(() => {
    apiRef.current = null;
    pendingQueueRef.current.length = 0;
  }, []);

  const value = useMemo<ToastContextValue>(() => ({ toast, dismiss }), [toast, dismiss]);

  return (
    <ToastContext.Provider value={value}>
      {children}
      {hostRequested ? (
        <ToastHostErrorBoundary onChunkError={handleChunkError}>
          <Suspense fallback={null}>
            <LazyToastHost onRegister={handleRegister} />
          </Suspense>
        </ToastHostErrorBoundary>
      ) : null}
    </ToastContext.Provider>
  );
}
