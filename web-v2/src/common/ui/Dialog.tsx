import { useState } from 'react';
import type { ReactNode } from 'react';
import { Dialog as RadixDialog } from 'radix-ui';
import { cn } from '@/common/cn';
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
  dirtyMessage = 'You have unsaved changes. Discard them?',
  keepEditingLabel = 'Keep Editing',
  discardLabel = 'Discard Changes',
  closeLabel = 'Close dialog',
  footer,
  children,
  className,
  bodyClassName,
}: DialogProps) {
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
        <RadixDialog.Overlay className="fixed inset-0 z-50 bg-backdrop backdrop-blur-[2px]" />
        <RadixDialog.Content
          aria-modal="true"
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
            'fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100vh-32px)] w-[calc(100vw-24px)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden',
            'rounded-xl border border-line-rim bg-elevated shadow-overlay',
            'overscroll-contain focus-visible:outline-none',
            SIZE_CLASSES[size],
            className,
          )}
        >
          {hideHeader ? (
            <>
              <RadixDialog.Title className="sr-only">{title}</RadixDialog.Title>
              <RadixDialog.Description className="sr-only">{description ?? title}</RadixDialog.Description>
            </>
          ) : (
            <header className="flex shrink-0 items-start justify-between gap-3 border-b border-line-hairline px-6 py-4">
              <div className="flex min-w-0 flex-col gap-0.5">
                <RadixDialog.Title className="type-heading-display truncate text-fg">
                  {title}
                </RadixDialog.Title>
                {description ? (
                  <RadixDialog.Description className="type-body text-fg-secondary">
                    {description}
                  </RadixDialog.Description>
                ) : (
                  <RadixDialog.Description className="sr-only">{title}</RadixDialog.Description>
                )}
              </div>
              <CloseButton aria-label={closeLabel} onClick={attemptClose} />
            </header>
          )}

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

          <div className={cn('min-h-0 flex-1 overflow-y-auto px-6 py-5', bodyClassName)}>{children}</div>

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
