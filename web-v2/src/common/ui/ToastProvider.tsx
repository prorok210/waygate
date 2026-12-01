import { createContext, useCallback, useContext, useMemo, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { cn } from '@/common/cn';
import { CloseButton } from './Button';
import { StatusCrit, StatusInfo, StatusOk, StatusWarn } from './icons';

export type ToastSeverity = 'success' | 'info' | 'warning' | 'error';

export interface ToastInput {
  id?: string;
  severity: ToastSeverity;
  title: string;
  description?: string;
  action?: {
    label: string;
    onClick: () => void;
  };
}

interface ToastItem extends ToastInput {
  id: string;
}

export interface ToastContextValue {
  toast: (input: ToastInput) => string;
  dismiss: (id: string) => void;
}

const ToastContext = createContext<ToastContextValue | null>(null);

const BAR_CLASSES: Record<ToastSeverity, string> = {
  success: 'bg-ok',
  info: 'bg-info',
  warning: 'bg-warn',
  error: 'bg-crit',
};

const ICON_MAP: Record<ToastSeverity, ReactNode> = {
  success: <StatusOk size={16} className="text-ok" />,
  info: <StatusInfo size={16} className="text-info" />,
  warning: <StatusWarn size={16} className="text-warn" />,
  error: <StatusCrit size={16} className="text-crit" />,
};

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const timersRef = useRef(new Map<string, ReturnType<typeof setTimeout>>());
  const counterRef = useRef(0);

  const clearTimer = useCallback((id: string) => {
    const timer = timersRef.current.get(id);
    if (timer !== undefined) {
      clearTimeout(timer);
      timersRef.current.delete(id);
    }
  }, []);

  const dismiss = useCallback(
    (id: string) => {
      clearTimer(id);
      setItems((prev) => prev.filter((item) => item.id !== id));
    },
    [clearTimer],
  );

  const toast = useCallback(
    (input: ToastInput): string => {
      counterRef.current += 1;
      const id = input.id ?? `toast-${Date.now()}-${counterRef.current}`;
      clearTimer(id);

      setItems((prev) => {
        const nextItem: ToastItem = { ...input, id };
        const existingIdx = prev.findIndex((item) => item.id === id);
        if (existingIdx >= 0) {
          const updated = prev.slice();
          updated[existingIdx] = nextItem;
          return updated;
        }
        return [...prev, nextItem];
      });

      if (input.severity === 'success' || input.severity === 'info') {
        const timer = setTimeout(() => {
          dismiss(id);
        }, 5000);
        timersRef.current.set(id, timer);
      }
      return id;
    },
    [clearTimer, dismiss],
  );

  const value = useMemo<ToastContextValue>(() => ({ toast, dismiss }), [toast, dismiss]);

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div
        aria-live="polite"
        aria-relevant="additions"
        className="pointer-events-none fixed top-3 right-3 left-3 z-50 flex flex-col items-center gap-2 md:top-auto md:right-6 md:bottom-6 md:left-auto md:items-end"
      >
        {items.map((item) => {
          const isError = item.severity === 'error';
          return (
            <div
              key={item.id}
              data-toast-id={item.id}
              role={isError ? 'alert' : 'status'}
              aria-live={isError ? 'assertive' : 'polite'}
              className={cn(
                'pointer-events-auto relative flex w-full max-w-[360px] items-start gap-3 overflow-hidden rounded-lg border border-line-rim bg-elevated p-3.5 pl-4 shadow-overlay',
              )}
            >
              <span
                aria-hidden="true"
                className={cn('absolute inset-y-0 left-0 w-[3px]', BAR_CLASSES[item.severity])}
              />
              <span className="mt-0.5 inline-flex shrink-0 items-center" aria-hidden="true">
                {ICON_MAP[item.severity]}
              </span>
              <div className="flex min-w-0 flex-1 flex-col gap-1">
                <p className="type-table text-fg">{item.title}</p>
                {item.description ? (
                  <p className="type-meta break-words text-fg-secondary">{item.description}</p>
                ) : null}
                {item.action ? (
                  <div className="mt-1">
                    <button
                      type="button"
                      onClick={() => {
                        item.action?.onClick();
                        dismiss(item.id);
                      }}
                      className="waygate-touch-target type-meta rounded-full border border-line-control bg-surface px-2.5 py-1 text-fg hover:border-focus-ring"
                    >
                      {item.action.label}
                    </button>
                  </div>
                ) : null}
              </div>
              <CloseButton aria-label="Dismiss notification" onClick={() => dismiss(item.id)} />
            </div>
          );
        })}
      </div>
    </ToastContext.Provider>
  );
}

// eslint-disable-next-line react-refresh/only-export-components
export function useToast(): ToastContextValue {
  const ctx = useContext(ToastContext);
  if (!ctx) {
    throw new Error('useToast must be used within a ToastProvider');
  }
  return ctx;
}
