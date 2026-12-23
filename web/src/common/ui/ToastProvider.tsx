import { useCallback, useMemo, useRef } from 'react';
import type { ReactNode } from 'react';
import { Button as BaseButton } from '@base-ui/react/button';
import { Toast as BaseToast } from '@base-ui/react/toast';
import { cn } from '@/common/cn';
import { useImperativeBridge } from '@/common/hooks/useImperativeBridge';
import { useOverlayLabels } from '@/common/overlayLabels';
import { CloseButton } from './Button';
import { PillLabel } from './Pill';
import { ToastContext, type ToastContextValue, type ToastInput, type ToastSeverity } from './ToastContext';
import { StatusCrit, StatusInfo, StatusOk, StatusWarn } from './icons/StatusCoreIcons';

export type { ToastContextValue, ToastInput, ToastSeverity };

interface ToastCustomData {
  action?: {
    label: string;
    onClick: () => void;
  };
}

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

function createToastProxy(latestRef: { readonly current: ToastContextValue }): ToastContextValue {
  return {
    toast: (input) => latestRef.current.toast(input),
    dismiss: (id) => latestRef.current.dismiss(id),
  };
}

function ToastInner({
  children,
  onRegister,
}: {
  children?: ReactNode;
  onRegister?: (api: ToastContextValue | null) => void;
}) {
  const labels = useOverlayLabels();
  const manager = BaseToast.useToastManager();
  const counterRef = useRef(0);

  const dismiss = useCallback(
    (id: string) => {
      manager.close(id);
    },
    [manager],
  );

  const toast = useCallback(
    (input: ToastInput): string => {
      counterRef.current += 1;
      const id = input.id ?? `toast-${Date.now()}-${counterRef.current}`;
      const timeout = input.severity === 'success' || input.severity === 'info' ? 5000 : 0;

      return manager.add<ToastCustomData>({
        id,
        type: input.severity,
        title: input.title,
        description: input.description,
        timeout,
        priority: 'low',
        data: input.action ? { action: input.action } : undefined,
      });
    },
    [manager],
  );

  const value = useMemo<ToastContextValue>(() => ({ toast, dismiss }), [toast, dismiss]);

  useImperativeBridge(value, createToastProxy, onRegister);

  const viewport = (
    <BaseToast.Portal>
      <BaseToast.Viewport
        aria-live="polite"
        aria-relevant="additions"
        className="pointer-events-none fixed top-3 right-3 left-3 z-80 flex flex-col items-center gap-2 md:top-auto md:right-auto md:bottom-6 md:left-1/2 md:-translate-x-1/2 md:items-center"
      >
        {manager.toasts.map((item) => {
          const isJsdom = typeof navigator !== 'undefined' && /jsdom/i.test(navigator.userAgent);
          if (item.transitionStatus === 'ending' && isJsdom) {
            return <BaseToast.Root key={item.id} toast={item} hidden aria-hidden="true" />;
          }
          const severity = toSeverity(item.type);
          const isError = severity === 'error';
          const customData = item.data as ToastCustomData | undefined;
          return (
            <BaseToast.Root
              key={item.id}
              toast={item}
              data-slot="toast"
              data-type={severity}
              data-toast-id={item.id}
              role={isError ? 'alert' : 'status'}
              aria-live={isError ? 'assertive' : 'polite'}
              render={({
                'aria-modal': _ariaModal,
                'aria-labelledby': _ariaLabelledBy,
                'aria-describedby': _ariaDescribedBy,
                ...rootProps
              }) => <div {...rootProps} />}
              className={cn(
                'pointer-events-auto relative flex w-full max-w-[360px] items-start gap-3 overflow-hidden rounded-lg border border-line-rim bg-elevated p-3.5 pl-4 shadow-overlay',
                'transition-[opacity,transform] duration-200 ease-[cubic-bezier(0.16,1,0.3,1)] data-[starting-style]:translate-y-2 data-[starting-style]:opacity-0 data-[ending-style]:pointer-events-none data-[ending-style]:translate-y-2 data-[ending-style]:opacity-0',
              )}
            >
              <span
                aria-hidden="true"
                className={cn('absolute inset-y-0 left-0 w-[3px]', BAR_CLASSES[severity])}
              />
              <span className="mt-0.5 inline-flex shrink-0 items-center" aria-hidden="true">
                {ICON_MAP[severity]}
              </span>
              <BaseToast.Content className="flex min-w-0 flex-1 flex-col gap-1">
                <BaseToast.Title render={<p />} className="type-table text-fg">
                  {item.title}
                </BaseToast.Title>
                {item.description ? (
                  <BaseToast.Description render={<p />} className="type-meta break-words text-fg-secondary">
                    {item.description}
                  </BaseToast.Description>
                ) : null}
                {customData?.action ? (
                  <div className="mt-1">
                    <BaseButton
                      type="button"
                      onClick={() => {
                        customData.action?.onClick();
                        dismiss(item.id);
                      }}
                      className="waygate-touch-target waygate-pill inline-flex h-7 items-center rounded-sm border border-line-hairline bg-surface px-2.5 text-[0.75rem] leading-none font-medium text-fg hover:border-line-control-hover"
                    >
                      <PillLabel>{customData.action.label}</PillLabel>
                    </BaseButton>
                  </div>
                ) : null}
              </BaseToast.Content>
              <CloseButton aria-label={labels.dismissNotification} onClick={() => dismiss(item.id)} />
            </BaseToast.Root>
          );
        })}
      </BaseToast.Viewport>
    </BaseToast.Portal>
  );

  if (onRegister) {
    return viewport;
  }

  return (
    <ToastContext.Provider value={value}>
      {children}
      {viewport}
    </ToastContext.Provider>
  );
}

export function ToastHost({ onRegister }: { onRegister: (api: ToastContextValue | null) => void }) {
  return (
    <BaseToast.Provider timeout={5000} limit={4}>
      <ToastInner onRegister={onRegister} />
    </BaseToast.Provider>
  );
}

export function ToastProvider({ children }: { children: ReactNode }) {
  return (
    <BaseToast.Provider timeout={5000} limit={4}>
      <ToastInner>{children}</ToastInner>
    </BaseToast.Provider>
  );
}
