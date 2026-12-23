import { useCallback, useRef } from 'react';
import type { ReactNode } from 'react';
import { Dialog as BaseDialog } from '@base-ui/react/dialog';
import { cn } from '@/common/cn';
import { useDiscardConfirm } from '@/common/hooks/useDiscardConfirm';
import { useOverlayLabels } from '@/common/overlayLabels';
import { Button, CloseButton } from './Button';

export type DialogSize = 'sm' | 'md' | 'lg' | 'xl';

export interface DialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  size?: DialogSize;
  hideHeader?: boolean;
  dirty?: boolean;
  dirtyMessage?: string;
  keepEditingLabel?: string;
  discardLabel?: string;
  closeLabel?: string;
  footer?: ReactNode | ((controls: { requestClose: () => void }) => ReactNode);
  children: ReactNode;
  className?: string;
  bodyClassName?: string;
  dismissible?: boolean;
  backdropClassName?: string;
}

const SIZE_CLASSES: Record<DialogSize, string> = {
  sm: 'max-w-[440px]',
  md: 'max-w-[560px]',
  lg: 'max-w-[740px]',
  xl: 'max-w-[940px]',
};

export function Dialog({
  open,
  onOpenChange,
  title,
  description,
  size = 'md',
  hideHeader = false,
  dirty = false,
  dirtyMessage,
  keepEditingLabel,
  discardLabel,
  closeLabel,
  footer,
  children,
  className,
  bodyClassName,
  dismissible = true,
  backdropClassName,
}: DialogProps) {
  const labels = useOverlayLabels();
  const resolvedDirtyMessage = dirtyMessage ?? labels.dirtyMessage;
  const resolvedKeepEditingLabel = keepEditingLabel ?? labels.keepEditing;
  const resolvedDiscardLabel = discardLabel ?? labels.discardChanges;
  const resolvedCloseLabel = closeLabel ?? labels.closeDialog;
  const { confirmDiscardOpen, setConfirmDiscardOpen } = useDiscardConfirm(open, dirty);
  const popupRef = useRef<HTMLDivElement | null>(null);
  const previousActiveRef = useRef<HTMLElement | null>(null);

  const attemptClose = () => {
    if (dirty) {
      setConfirmDiscardOpen(true);
      return;
    }
    setConfirmDiscardOpen(false);
    onOpenChange(false);
  };

  const handleDiscard = () => {
    setConfirmDiscardOpen(false);
    onOpenChange(false);
  };

  const setPopupNode = useCallback(
    (el: HTMLDivElement | null) => {
      popupRef.current = el;
      if (!el || !open) return;
      if (
        document.activeElement instanceof HTMLElement &&
        document.activeElement !== document.body &&
        !el.contains(document.activeElement)
      ) {
        previousActiveRef.current = document.activeElement;
      }
      if (!el.contains(document.activeElement)) {
        const firstFormControl = el.querySelector<HTMLElement>(
          'input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled])',
        );
        const firstFocusable =
          firstFormControl ??
          el.querySelector<HTMLElement>('button:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])');
        (firstFocusable ?? el).focus({ preventScroll: true });
      }
      return () => {
        const previousActive = previousActiveRef.current;
        previousActiveRef.current = null;
        if (
          previousActive &&
          previousActive.isConnected &&
          (!document.activeElement ||
            document.activeElement === document.body ||
            el.contains(document.activeElement))
        ) {
          previousActive.focus({ preventScroll: true });
        }
      };
    },
    [open],
  );

  const resolveInitialFocus = useCallback(() => {
    const el = popupRef.current;
    if (!el) return true;
    if (el.contains(document.activeElement) && document.activeElement !== el) {
      return false;
    }
    const firstFormControl = el.querySelector<HTMLElement>(
      'input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled])',
    );
    return firstFormControl ?? true;
  }, []);

  const showDiscardConfirm = confirmDiscardOpen;

  return (
    <BaseDialog.Root
      open={open}
      modal
      onOpenChange={(next, details) => {
        if (!next) {
          if (!dismissible) {
            details.cancel();
            return;
          }
          if (dirty) {
            details.cancel();
            setConfirmDiscardOpen(true);
            return;
          }
          setConfirmDiscardOpen(false);
          onOpenChange(false);
        } else {
          setConfirmDiscardOpen(false);
          onOpenChange(true);
        }
      }}
    >
      <BaseDialog.Portal>
        <BaseDialog.Backdrop
          data-slot="dialog-backdrop"
          className={cn(
            'fixed inset-0 z-60 m-0 border-0 bg-backdrop p-0 backdrop-blur-[2px] transition-opacity duration-150 ease-out data-[starting-style]:opacity-0 data-[ending-style]:pointer-events-none data-[ending-style]:opacity-0',
            backdropClassName,
          )}
        />
        <BaseDialog.Popup
          ref={setPopupNode}
          aria-modal="true"
          initialFocus={resolveInitialFocus}
          finalFocus={() => previousActiveRef.current ?? true}
          className={cn(
            'fixed top-1/2 left-1/2 z-60 m-0 flex max-h-[calc(100vh-32px)] w-[calc(100vw-24px)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden',
            'rounded-xl border border-line-rim bg-elevated p-0 shadow-overlay',
            'transition-[opacity,transform] duration-200 ease-[cubic-bezier(0.16,1,0.3,1)] data-[starting-style]:scale-[0.97] data-[starting-style]:opacity-0 data-[ending-style]:pointer-events-none data-[ending-style]:scale-[0.97] data-[ending-style]:opacity-0',
            'overscroll-contain focus-visible:outline-none focus-visible:shadow-overlay',
            SIZE_CLASSES[size],
            className,
          )}
        >
          {hideHeader ? (
            <>
              <BaseDialog.Title className="sr-only">{title}</BaseDialog.Title>
              <BaseDialog.Description className="sr-only">{description ?? title}</BaseDialog.Description>
            </>
          ) : (
            <header
              className={cn(
                'flex shrink-0 justify-between gap-3 border-b border-line-hairline px-6 py-4',
                description ? 'items-start' : 'items-center',
              )}
            >
              <div className="flex min-w-0 flex-col gap-0.5">
                <BaseDialog.Title className="type-heading-display truncate text-fg">{title}</BaseDialog.Title>
                {description ? (
                  <BaseDialog.Description className="type-body text-fg-secondary">
                    {description}
                  </BaseDialog.Description>
                ) : (
                  <BaseDialog.Description className="sr-only">{title}</BaseDialog.Description>
                )}
              </div>
              {dismissible ? <CloseButton aria-label={resolvedCloseLabel} onClick={attemptClose} /> : null}
            </header>
          )}

          {showDiscardConfirm ? (
            <div
              role="alert"
              className="mx-6 mt-4 flex shrink-0 flex-wrap items-center justify-between gap-3 rounded-md border border-warn/40 bg-warn-tint p-3"
            >
              <span className="type-table text-fg">{resolvedDirtyMessage}</span>
              <div className="flex items-center gap-2">
                <Button variant="secondary" size="sm" onClick={() => setConfirmDiscardOpen(false)}>
                  {resolvedKeepEditingLabel}
                </Button>
                <Button variant="danger" size="sm" onClick={handleDiscard}>
                  {resolvedDiscardLabel}
                </Button>
              </div>
            </div>
          ) : null}

          <div className={cn('min-h-0 flex-1 overflow-y-auto px-6 py-5', bodyClassName)}>{children}</div>

          {footer ? (
            <footer className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-line-hairline px-6 py-4">
              {typeof footer === 'function' ? footer({ requestClose: attemptClose }) : footer}
            </footer>
          ) : null}
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  );
}
