import { useCallback, useRef } from 'react';
import type { ReactNode } from 'react';
import { Dialog as BaseDialog } from '@base-ui/react/dialog';
import { cn } from '@/common/cn';
import { useDiscardConfirm } from '@/common/hooks/useDiscardConfirm';
import { useOverlayLabels } from '@/common/overlayLabels';
import { Button, CloseButton } from './Button';

export type DrawerWidth = 320 | 480 | 520 | 560;
export type DrawerSide = 'right' | 'left';

export interface DrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  side?: DrawerSide;
  width?: DrawerWidth;
  title: string;
  subtitle?: string;
  headerActions?: ReactNode;
  hideHeader?: boolean;
  ariaLabel?: string;
  dirty?: boolean;
  dirtyMessage?: string;
  keepEditingLabel?: string;
  discardLabel?: string;
  closeLabel?: string;
  footer?: ReactNode | ((controls: { requestClose: () => void }) => ReactNode);
  children: ReactNode;
  className?: string;
  bodyClassName?: string;
}

const WIDTH_CLASSES: Record<DrawerWidth, string> = {
  320: 'w-[300px] sm:w-[320px]',
  480: 'md:w-[480px]',
  520: 'md:w-[520px]',
  560: 'md:w-[560px]',
};

export function Drawer({
  open,
  onOpenChange,
  side = 'right',
  width = 480,
  title,
  subtitle,
  headerActions,
  hideHeader = false,
  ariaLabel,
  dirty = false,
  dirtyMessage,
  keepEditingLabel,
  discardLabel,
  closeLabel,
  footer,
  children,
  className,
  bodyClassName,
}: DrawerProps) {
  const labels = useOverlayLabels();
  const resolvedDirtyMessage = dirtyMessage ?? labels.dirtyMessage;
  const resolvedKeepEditingLabel = keepEditingLabel ?? labels.keepEditing;
  const resolvedDiscardLabel = discardLabel ?? labels.discardChanges;
  const resolvedCloseLabel = closeLabel ?? labels.closeInspector;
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
    const firstFormControl = el.querySelector<HTMLElement>(
      'input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled])',
    );
    return firstFormControl ?? true;
  }, []);

  const showDiscardConfirm = confirmDiscardOpen;
  const sideClasses =
    side === 'left'
      ? 'left-0 border-r md:rounded-r-lg data-[starting-style]:-translate-x-full data-[ending-style]:-translate-x-full'
      : 'right-0 border-l md:rounded-l-lg data-[starting-style]:translate-x-full data-[ending-style]:translate-x-full';

  return (
    <BaseDialog.Root
      open={open}
      modal
      onOpenChange={(next, details) => {
        if (!next) {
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
          data-slot="drawer-backdrop"
          className="fixed inset-0 z-50 m-0 border-0 bg-backdrop p-0 backdrop-blur-[2px] transition-opacity duration-150 ease-out data-[starting-style]:opacity-0 data-[ending-style]:pointer-events-none data-[ending-style]:opacity-0"
        />
        <BaseDialog.Popup
          ref={setPopupNode}
          aria-modal="true"
          aria-label={ariaLabel}
          initialFocus={resolveInitialFocus}
          finalFocus={() => previousActiveRef.current ?? true}
          className={cn(
            'fixed inset-y-0 z-50 m-0 flex h-full w-screen max-w-[100vw] flex-col p-0',
            'border-line-rim bg-elevated shadow-overlay',
            'md:max-w-[calc(100vw-80px)]',
            'transition-[transform,opacity] duration-200 ease-[cubic-bezier(0.16,1,0.3,1)] data-[starting-style]:opacity-0 data-[ending-style]:pointer-events-none data-[ending-style]:opacity-0',
            'overscroll-contain focus-visible:outline-none focus-visible:shadow-overlay',
            sideClasses,
            WIDTH_CLASSES[width],
            className,
          )}
        >
          {hideHeader ? (
            <>
              <BaseDialog.Title className="sr-only">{title}</BaseDialog.Title>
              <BaseDialog.Description className="sr-only">{subtitle ?? title}</BaseDialog.Description>
            </>
          ) : (
            <header
              className={cn(
                'flex shrink-0 justify-between gap-3 border-b border-line-hairline px-6 py-4',
                subtitle && !headerActions ? 'items-start' : 'items-center',
              )}
            >
              <div className="flex min-w-0 flex-col gap-0.5">
                <BaseDialog.Title className="type-heading-display truncate text-fg">{title}</BaseDialog.Title>
                {subtitle ? (
                  <BaseDialog.Description className="type-meta truncate text-fg-secondary">
                    {subtitle}
                  </BaseDialog.Description>
                ) : (
                  <BaseDialog.Description className="sr-only">{title}</BaseDialog.Description>
                )}
              </div>
              {headerActions ? (
                <div className="flex shrink-0 items-center gap-2">
                  {headerActions}
                  <CloseButton aria-label={resolvedCloseLabel} onClick={attemptClose} />
                </div>
              ) : (
                <CloseButton aria-label={resolvedCloseLabel} onClick={attemptClose} />
              )}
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

export type SlideOverInspectorProps = Omit<DrawerProps, 'side' | 'width'> & {
  width?: 480 | 520 | 560;
};

export const SlideOverInspector = Drawer;
