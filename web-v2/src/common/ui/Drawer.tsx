import { useState } from 'react';
import type { ReactNode } from 'react';
import { Dialog as RadixDialog } from 'radix-ui';
import { cn } from '@/common/cn';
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
  ariaLabel?: string;
  dirty?: boolean;
  dirtyMessage?: string;
  keepEditingLabel?: string;
  discardLabel?: string;
  closeLabel?: string;
  footer?: ReactNode | ((controls: { requestClose: () => void }) => ReactNode);
  children: ReactNode;
  className?: string;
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
  ariaLabel,
  dirty = false,
  dirtyMessage = 'You have unsaved changes. Discard them?',
  keepEditingLabel = 'Keep Editing',
  discardLabel = 'Discard Changes',
  closeLabel = 'Close inspector',
  footer,
  children,
  className,
}: DrawerProps) {
  const [confirmDiscardOpen, setConfirmDiscardOpen] = useState(false);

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

  const sideClasses =
    side === 'left' ? 'left-0 border-r md:rounded-r-lg' : 'right-0 border-l md:rounded-l-lg';

  return (
    <RadixDialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          attemptClose();
        } else {
          setConfirmDiscardOpen(false);
          onOpenChange(true);
        }
      }}
    >
      <RadixDialog.Portal>
        <RadixDialog.Overlay className="fixed inset-0 z-40 bg-backdrop backdrop-blur-[2px]" />
        <RadixDialog.Content
          aria-modal="true"
          aria-label={ariaLabel}
          onEscapeKeyDown={(event) => {
            if (dirty) {
              event.preventDefault();
              setConfirmDiscardOpen(true);
            }
          }}
          onPointerDownOutside={(event) => {
            if (dirty) {
              event.preventDefault();
              setConfirmDiscardOpen(true);
            }
          }}
          className={cn(
            'fixed inset-y-0 z-50 flex w-screen max-w-[100vw] flex-col',
            'border-line-rim bg-elevated shadow-overlay',
            'md:max-w-[calc(100vw-80px)]',
            'overscroll-contain focus-visible:outline-none',
            sideClasses,
            WIDTH_CLASSES[width],
            className,
          )}
        >
          <header className="flex shrink-0 items-start justify-between gap-3 border-b border-line-hairline px-6 py-4">
            <div className="flex min-w-0 flex-col gap-0.5">
              <RadixDialog.Title className="type-heading-display truncate text-fg">{title}</RadixDialog.Title>
              {subtitle ? (
                <RadixDialog.Description className="type-meta truncate text-fg-secondary">
                  {subtitle}
                </RadixDialog.Description>
              ) : (
                <RadixDialog.Description className="sr-only">{title}</RadixDialog.Description>
              )}
            </div>
            <CloseButton aria-label={closeLabel} onClick={attemptClose} />
          </header>

          {confirmDiscardOpen ? (
            <div
              role="alert"
              className="mx-6 mt-4 flex shrink-0 flex-wrap items-center justify-between gap-3 rounded-md border border-warn/40 bg-warn-tint p-3"
            >
              <span className="type-table text-fg">{dirtyMessage}</span>
              <div className="flex items-center gap-2">
                <Button variant="secondary" size="sm" onClick={() => setConfirmDiscardOpen(false)}>
                  {keepEditingLabel}
                </Button>
                <Button variant="danger" size="sm" onClick={handleDiscard}>
                  {discardLabel}
                </Button>
              </div>
            </div>
          ) : null}

          <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">{children}</div>

          {footer ? (
            <footer className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-line-hairline px-6 py-4">
              {typeof footer === 'function' ? footer({ requestClose: attemptClose }) : footer}
            </footer>
          ) : null}
        </RadixDialog.Content>
      </RadixDialog.Portal>
    </RadixDialog.Root>
  );
}

export type SlideOverInspectorProps = Omit<DrawerProps, 'side' | 'width'> & {
  width?: 480 | 520 | 560;
};

export const SlideOverInspector = Drawer;
