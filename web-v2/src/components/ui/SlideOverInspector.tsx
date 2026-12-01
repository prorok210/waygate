import { useState } from 'react';
import type { ReactNode } from 'react';
import { Dialog } from 'radix-ui';
import { cn } from '../../lib/cn';
import { Button, CloseButton } from './Button';

export interface SlideOverInspectorProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  width?: 480 | 520 | 560;
  title: string;
  subtitle?: string;
  dirty?: boolean;
  footer?: ReactNode;
  children: ReactNode;
}

const WIDTH_CLASSES: Record<480 | 520 | 560, string> = {
  480: 'md:w-[480px]',
  520: 'md:w-[520px]',
  560: 'md:w-[560px]',
};

export function SlideOverInspector({
  open,
  onOpenChange,
  width = 480,
  title,
  subtitle,
  dirty = false,
  footer,
  children,
}: SlideOverInspectorProps) {
  const [confirmDiscardOpen, setConfirmDiscardOpen] = useState(false);

  const attemptClose = () => {
    if (dirty) {
      setConfirmDiscardOpen(true);
      return;
    }
    onOpenChange(false);
  };

  const handleDiscard = () => {
    setConfirmDiscardOpen(false);
    onOpenChange(false);
  };

  return (
    <Dialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          attemptClose();
        } else {
          onOpenChange(true);
        }
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-[rgba(4,4,8,0.72)] backdrop-blur-[2px]" />
        <Dialog.Content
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
            'fixed inset-y-0 right-0 z-50 flex w-screen max-w-[100vw] flex-col',
            'border-l border-white/14 bg-[#171721] shadow-[0_16px_40px_rgba(0,0,0,0.68)]',
            'md:max-w-[calc(100vw-80px)] md:rounded-l-[16px]',
            'overscroll-contain focus-visible:outline-none',
            WIDTH_CLASSES[width],
          )}
        >
          <header className="flex shrink-0 items-start justify-between gap-3 border-b border-white/8 px-6 py-4">
            <div className="flex min-w-0 flex-col gap-0.5">
              <Dialog.Title className="type-heading-display truncate text-[#F8FAFC]">{title}</Dialog.Title>
              {subtitle ? (
                <Dialog.Description className="type-mono-sm truncate text-[#A0A4B8]">
                  {subtitle}
                </Dialog.Description>
              ) : (
                <Dialog.Description className="sr-only">{title}</Dialog.Description>
              )}
            </div>
            <CloseButton aria-label="Close inspector" onClick={attemptClose} />
          </header>

          {confirmDiscardOpen ? (
            <div
              role="alert"
              className="mx-6 mt-4 flex flex-wrap items-center justify-between gap-3 rounded-[12px] border border-[#FBBF24]/40 bg-[#2D2514] p-3"
            >
              <span className="type-table text-[#F8FAFC]">You have unsaved changes. Discard them?</span>
              <div className="flex items-center gap-2">
                <Button variant="secondary" size="sm" onClick={() => setConfirmDiscardOpen(false)}>
                  Keep Editing
                </Button>
                <Button variant="danger" size="sm" onClick={handleDiscard}>
                  Discard Changes
                </Button>
              </div>
            </div>
          ) : null}

          <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">{children}</div>

          {footer ? (
            <footer className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-white/8 px-6 py-4">
              {footer}
            </footer>
          ) : null}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
