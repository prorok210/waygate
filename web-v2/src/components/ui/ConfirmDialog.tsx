import { useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { AlertDialog } from 'radix-ui';
import { Link } from 'react-router-dom';
import { cn } from '../../lib/cn';
import { StatusCrit, StatusWarn } from '../icons';
import { Button, CloseButton } from './Button';

export type ConfirmDialogVariant = 'destructive' | 'conflict-409' | 'step-up' | 'recovery-codes';

export interface BlockingItemLink {
  label: string;
  to?: string;
}

export interface ConfirmDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  variant: ConfirmDialogVariant;
  title: string;
  description: string;
  confirmLabel?: string;
  cancelLabel?: string;
  onConfirm?: () => void | Promise<void>;
  loading?: boolean;
  blockingItems?: BlockingItemLink[];
  requireAckCheckbox?: string;
  children?: ReactNode;
}

function ConfirmDialogBody({
  onOpenChange,
  variant,
  title,
  description,
  confirmLabel = 'Confirm',
  cancelLabel = 'Cancel',
  onConfirm,
  loading = false,
  blockingItems = [],
  requireAckCheckbox,
  children,
}: Omit<ConfirmDialogProps, 'open'>) {
  const cancelRef = useRef<HTMLButtonElement | null>(null);
  const titleRef = useRef<HTMLHeadingElement | null>(null);
  const [acked, setAcked] = useState(false);

  const isConflict = variant === 'conflict-409';
  const isDestructive = variant === 'destructive';
  const confirmDisabled = loading || (Boolean(requireAckCheckbox) && !acked);

  return (
    <>
      <AlertDialog.Overlay className="fixed inset-0 z-50 bg-[rgba(4,4,8,0.72)] backdrop-blur-[2px]" />
      <AlertDialog.Content
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          if (cancelRef.current) {
            cancelRef.current.focus();
          } else {
            titleRef.current?.focus();
          }
        }}
        className={cn(
          'fixed top-1/2 left-1/2 z-50 w-[calc(100vw-24px)] max-w-[460px] -translate-x-1/2 -translate-y-1/2',
          'rounded-[20px] border border-white/14 bg-[#171721] p-6 shadow-[0_16px_40px_rgba(0,0,0,0.68)]',
          'overscroll-contain focus-visible:outline-none',
        )}
      >
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-start gap-3">
            <span
              aria-hidden="true"
              className={cn(
                'mt-0.5 grid size-8 shrink-0 place-items-center rounded-full border',
                isConflict
                  ? 'border-[#FBBF24]/40 bg-[#2D2514] text-[#FBBF24]'
                  : isDestructive
                    ? 'border-[#F87171]/40 bg-[#311B22] text-[#F87171]'
                    : 'border-[#9D86FF]/40 bg-[#211C38] text-[#9D86FF]',
              )}
            >
              {isConflict ? <StatusWarn size={16} /> : <StatusCrit size={16} />}
            </span>
            <div className="flex flex-col gap-1">
              <AlertDialog.Title
                ref={titleRef}
                tabIndex={-1}
                className="type-heading-display text-[#F8FAFC] focus-visible:outline-none"
              >
                {title}
              </AlertDialog.Title>
              <AlertDialog.Description className="type-body text-[#A0A4B8]">
                {description}
              </AlertDialog.Description>
            </div>
          </div>
          <CloseButton aria-label="Close dialog" onClick={() => onOpenChange(false)} />
        </div>

        {blockingItems.length > 0 ? (
          <div className="mt-4 rounded-[12px] border border-[#FBBF24]/30 bg-[#0D0D14] p-3">
            <p className="type-meta mb-2 text-[#FBBF24]">Active references blocking deletion:</p>
            <ul className="flex flex-col gap-1.5">
              {blockingItems.map((item) => (
                <li key={item.label} className="type-mono-sm text-[#F8FAFC]">
                  {item.to ? (
                    <Link
                      to={item.to}
                      onClick={() => onOpenChange(false)}
                      className="text-[#9D86FF] hover:underline"
                    >
                      {item.label}
                    </Link>
                  ) : (
                    item.label
                  )}
                </li>
              ))}
            </ul>
          </div>
        ) : null}

        {children ? <div className="mt-4">{children}</div> : null}

        {requireAckCheckbox ? (
          <label className="mt-4 flex cursor-pointer items-center gap-2.5 rounded-[12px] border border-white/8 bg-[#0D0D14] px-3 py-2.5">
            <input
              type="checkbox"
              checked={acked}
              onChange={(e) => setAcked(e.target.checked)}
              className="size-4 accent-[#7B61FF]"
            />
            <span className="type-table text-[#F8FAFC]">{requireAckCheckbox}</span>
          </label>
        ) : null}

        <div className="mt-6 flex flex-wrap items-center justify-end gap-2">
          {!isConflict ? (
            <AlertDialog.Cancel asChild>
              <Button ref={cancelRef} variant="secondary" size="md" disabled={loading}>
                {cancelLabel}
              </Button>
            </AlertDialog.Cancel>
          ) : null}

          {isConflict ? (
            <AlertDialog.Cancel asChild>
              <Button ref={cancelRef} variant="primary" size="md">
                {confirmLabel === 'Confirm' ? 'Close' : confirmLabel}
              </Button>
            </AlertDialog.Cancel>
          ) : (
            <Button
              variant={isDestructive ? 'danger' : 'primary'}
              size="md"
              loading={loading}
              disabled={confirmDisabled}
              onClick={() => {
                void onConfirm?.();
              }}
            >
              {confirmLabel}
            </Button>
          )}
        </div>
      </AlertDialog.Content>
    </>
  );
}

export function ConfirmDialog({ open, onOpenChange, ...rest }: ConfirmDialogProps) {
  return (
    <AlertDialog.Root open={open} onOpenChange={onOpenChange}>
      <AlertDialog.Portal>
        {open ? <ConfirmDialogBody onOpenChange={onOpenChange} {...rest} /> : null}
      </AlertDialog.Portal>
    </AlertDialog.Root>
  );
}
