import { useCallback, useRef, useState } from 'react';
import type { ReactNode, RefObject } from 'react';
import { AlertDialog as BaseAlertDialog } from '@base-ui/react/alert-dialog';
import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { useOverlayLabels } from '@/common/overlayLabels';
import { parseRouterTarget } from '@/common/router';
import { Button, CloseButton } from './Button';
import { StatusCrit, StatusWarn } from './icons';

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
  closeLabel?: string;
  blockingItemsHeading?: string;
  onConfirm?: () => void | Promise<void>;
  loading?: boolean;
  blockingItems?: BlockingItemLink[];
  requireAckCheckbox?: string;
  children?: ReactNode;
}

interface ConfirmDialogInnerProps extends Omit<ConfirmDialogProps, 'open'> {
  acked: boolean;
  onAckedChange: (acked: boolean) => void;
  lockDismissal: boolean;
  cancelRef: RefObject<HTMLButtonElement | null>;
  titleRef: RefObject<HTMLHeadingElement | null>;
}

function ConfirmDialogInner({
  onOpenChange,
  variant,
  title,
  description,
  confirmLabel,
  cancelLabel,
  closeLabel,
  blockingItemsHeading,
  onConfirm,
  loading = false,
  blockingItems = [],
  requireAckCheckbox,
  children,
  acked,
  onAckedChange,
  lockDismissal,
  cancelRef,
  titleRef,
}: ConfirmDialogInnerProps) {
  const labels = useOverlayLabels();

  const resolvedConfirmLabel = confirmLabel ?? labels.confirm;
  const resolvedCancelLabel = cancelLabel ?? labels.cancel;
  const resolvedCloseLabel = closeLabel ?? labels.closeDialog;
  const resolvedBlockingHeading = blockingItemsHeading ?? labels.blockingItemsHeading;
  const resolvedConflictCloseLabel = confirmLabel ?? labels.close;

  const isConflict = variant === 'conflict-409';
  const isDestructive = variant === 'destructive';
  const isRecoveryCodes = variant === 'recovery-codes';
  const confirmDisabled = loading || (Boolean(requireAckCheckbox) && !acked);

  return (
    <>
      <div className="flex items-start justify-between gap-3">
        <div className="flex items-start gap-3">
          <span
            aria-hidden="true"
            className={cn(
              'mt-0.5 grid size-8 shrink-0 place-items-center rounded-md border border-transparent',
              isConflict
                ? 'bg-warn-tint text-warn'
                : isDestructive
                  ? 'bg-crit-tint text-crit'
                  : 'bg-teal-tint text-accent-signal',
            )}
          >
            {isConflict ? <StatusWarn size={16} /> : <StatusCrit size={16} />}
          </span>
          <div className="flex flex-col gap-1">
            <BaseAlertDialog.Title
              ref={titleRef}
              tabIndex={-1}
              className="type-heading-display text-fg focus-visible:outline-none focus-visible:shadow-none"
            >
              {title}
            </BaseAlertDialog.Title>
            <BaseAlertDialog.Description className="type-body text-fg-secondary">
              {description}
            </BaseAlertDialog.Description>
          </div>
        </div>
        {!lockDismissal ? (
          <CloseButton aria-label={resolvedCloseLabel} onClick={() => onOpenChange(false)} />
        ) : null}
      </div>

      {blockingItems.length > 0 ? (
        <div className="mt-4 rounded-md border border-warn/30 bg-input p-3">
          <p className="type-meta mb-2 text-warn">{resolvedBlockingHeading}</p>
          <ul className="flex flex-col gap-1.5">
            {blockingItems.map((item) => (
              <li key={item.label} className="type-mono-sm text-fg">
                {item.to ? (
                  <Link
                    {...parseRouterTarget(item.to)}
                    onClick={() => onOpenChange(false)}
                    className="text-accent-signal hover:underline"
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
        <label className="waygate-touch-target mt-4 flex min-h-10 cursor-pointer items-center gap-2.5 rounded-md border border-line-hairline bg-input px-3 py-2.5 md:min-h-0">
          <input
            type="checkbox"
            checked={acked}
            onChange={(e) => onAckedChange(e.target.checked)}
            className="size-4 accent-accent"
          />
          <span className="type-table text-fg">{requireAckCheckbox}</span>
        </label>
      ) : null}

      <div className="mt-6 flex flex-wrap items-center justify-end gap-2">
        {!isConflict && !isRecoveryCodes ? (
          <BaseAlertDialog.Close
            render={<Button ref={cancelRef} variant="secondary" size="md" disabled={loading} />}
          >
            {resolvedCancelLabel}
          </BaseAlertDialog.Close>
        ) : null}

        {isConflict ? (
          <BaseAlertDialog.Close render={<Button ref={cancelRef} variant="primary" size="md" />}>
            {resolvedConflictCloseLabel}
          </BaseAlertDialog.Close>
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
            {resolvedConfirmLabel}
          </Button>
        )}
      </div>
    </>
  );
}

export function ConfirmDialog({ open, onOpenChange, ...rest }: ConfirmDialogProps) {
  const [sessionKey, setSessionKey] = useState(0);
  const [acked, setAcked] = useState(false);
  const [prevOpen, setPrevOpen] = useState(open);
  if (open !== prevOpen) {
    setPrevOpen(open);
    if (open) {
      setSessionKey((k) => k + 1);
      setAcked(false);
    }
  }
  const lockDismissal = rest.variant === 'recovery-codes' && Boolean(rest.requireAckCheckbox) && !acked;

  const cancelRef = useRef<HTMLButtonElement | null>(null);
  const titleRef = useRef<HTMLHeadingElement | null>(null);
  const previousActiveRef = useRef<HTMLElement | null>(null);

  const setPopupNode = useCallback(
    (el: HTMLDivElement | null) => {
      if (!el || !open) return;
      if (
        document.activeElement instanceof HTMLElement &&
        document.activeElement !== document.body &&
        !el.contains(document.activeElement)
      ) {
        previousActiveRef.current = document.activeElement;
      }
      if (!el.contains(document.activeElement)) {
        (cancelRef.current ?? titleRef.current ?? el).focus({ preventScroll: true });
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

  return (
    <BaseAlertDialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next && lockDismissal) return;
        onOpenChange(next);
      }}
    >
      <BaseAlertDialog.Portal>
        <BaseAlertDialog.Backdrop
          data-slot="alert-dialog-backdrop"
          className="fixed inset-0 z-60 m-0 border-0 bg-backdrop p-0 backdrop-blur-[2px] transition-opacity duration-150 ease-out data-[starting-style]:opacity-0 data-[ending-style]:pointer-events-none data-[ending-style]:opacity-0"
        />
        <BaseAlertDialog.Popup
          ref={setPopupNode}
          aria-modal="true"
          initialFocus={() => cancelRef.current ?? titleRef.current ?? true}
          finalFocus={() => previousActiveRef.current ?? true}
          className={cn(
            'fixed top-1/2 left-1/2 z-60 m-0 w-[calc(100vw-24px)] max-w-[460px] -translate-x-1/2 -translate-y-1/2',
            'rounded-xl border border-line-rim bg-elevated p-6 shadow-overlay',
            'transition-[opacity,transform] duration-200 ease-[cubic-bezier(0.16,1,0.3,1)] data-[starting-style]:scale-[0.97] data-[starting-style]:opacity-0 data-[ending-style]:pointer-events-none data-[ending-style]:scale-[0.97] data-[ending-style]:opacity-0',
            'overscroll-contain focus-visible:outline-none focus-visible:shadow-overlay',
          )}
        >
          <ConfirmDialogInner
            key={sessionKey}
            onOpenChange={onOpenChange}
            acked={acked}
            onAckedChange={setAcked}
            lockDismissal={lockDismissal}
            cancelRef={cancelRef}
            titleRef={titleRef}
            {...rest}
          />
        </BaseAlertDialog.Popup>
      </BaseAlertDialog.Portal>
    </BaseAlertDialog.Root>
  );
}
