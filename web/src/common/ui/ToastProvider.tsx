import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from 'react';
import type { ReactNode } from 'react';
import { createOverlays } from '@ui-sdk/core/overlays';
import { Button as PrimitiveButton } from '@ui-sdk/react/button';
import { createToaster } from '@ui-sdk/react/toast';
import { cn } from '@/common/cn';
import { CloseButton } from './Button';
import { PillLabel } from './Pill';
import { StatusCrit, StatusInfo, StatusOk, StatusWarn } from './icons/StatusCoreIcons';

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

function toSeverity(type: string | undefined): ToastSeverity {
  if (type === 'success' || type === 'info' || type === 'warning' || type === 'error') {
    return type;
  }
  return 'info';
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toaster] = useState(() => {
    const localOverlays = createOverlays();
    localOverlays.attachHost();
    return createToaster<string>({ overlays: localOverlays });
  });
  const timersRef = useRef(new Map<string, ReturnType<typeof setTimeout>>());
  const counterRef = useRef(0);

  const items = useSyncExternalStore(toaster.subscribe, toaster.toasts, toaster.toasts);
  const hostRef = useCallback(
    (el: HTMLDivElement | null) => {
      if (!el) return;
      return () => {
        for (const timer of timersRef.current.values()) {
          clearTimeout(timer);
        }
        timersRef.current.clear();
        toaster.dismiss();
      };
    },
    [toaster],
  );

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
      toaster.dismiss(id);
    },
    [clearTimer, toaster],
  );

  const toast = useCallback(
    (input: ToastInput): string => {
      counterRef.current += 1;
      const id = input.id ?? `toast-${Date.now()}-${counterRef.current}`;
      clearTimer(id);

      const duration = input.severity === 'success' || input.severity === 'info' ? 5000 : Infinity;
      toaster({
        id,
        type: input.severity,
        title: input.title,
        description: input.description,
        duration,
        priority: input.severity === 'error' ? 'assertive' : 'polite',
        action: input.action
          ? {
              label: input.action.label,
              onAction: () => {
                input.action?.onClick();
              },
              dismiss: true,
            }
          : undefined,
      });

      if (Number.isFinite(duration)) {
        const timer = setTimeout(() => {
          dismiss(id);
        }, duration);
        timersRef.current.set(id, timer);
      }

      return id;
    },
    [clearTimer, dismiss, toaster],
  );

  const value = useMemo<ToastContextValue>(() => ({ toast, dismiss }), [toast, dismiss]);
  const orderedItems = useMemo(() => [...items].reverse(), [items]);

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div
        ref={hostRef}
        aria-live="polite"
        aria-relevant="additions"
        className="pointer-events-none fixed top-3 right-3 left-3 z-[60] flex flex-col items-center gap-2 md:top-auto md:right-6 md:bottom-6 md:left-auto md:items-end"
      >
        {orderedItems.map((item) => {
          const severity = toSeverity(item.type);
          const isError = severity === 'error';
          return (
            <div
              key={item.id}
              data-slot="toast"
              data-type={severity}
              data-toast-id={item.id}
              role={isError ? 'alert' : 'status'}
              aria-live={isError ? 'assertive' : 'polite'}
              className={cn(
                'pointer-events-auto relative flex w-full max-w-[360px] items-start gap-3 overflow-hidden rounded-lg border border-line-rim bg-elevated p-3.5 pl-4 shadow-overlay',
              )}
            >
              <span
                aria-hidden="true"
                className={cn('absolute inset-y-0 left-0 w-[3px]', BAR_CLASSES[severity])}
              />
              <span className="mt-0.5 inline-flex shrink-0 items-center" aria-hidden="true">
                {ICON_MAP[severity]}
              </span>
              <div className="flex min-w-0 flex-1 flex-col gap-1">
                <p className="type-table text-fg">{item.title}</p>
                {item.description ? (
                  <p className="type-meta break-words text-fg-secondary">{item.description}</p>
                ) : null}
                {item.action ? (
                  <div className="mt-1">
                    <PrimitiveButton
                      type="button"
                      onClick={() => {
                        item.action?.onAction?.(undefined, { source: 'mouse' });
                        dismiss(item.id);
                      }}
                      className="waygate-touch-target waygate-pill inline-flex h-7 items-center rounded-sm border border-line-hairline bg-surface px-2.5 text-[0.75rem] leading-none font-medium text-fg hover:border-line-control-hover"
                    >
                      <PillLabel>{item.action.label}</PillLabel>
                    </PrimitiveButton>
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
export function useOptionalToast(): ToastContextValue | null {
  return useContext(ToastContext);
}

// eslint-disable-next-line react-refresh/only-export-components
export function useToast(): ToastContextValue {
  const ctx = useContext(ToastContext);
  if (!ctx) {
    throw new Error('useToast must be used within a ToastProvider');
  }
  return ctx;
}
