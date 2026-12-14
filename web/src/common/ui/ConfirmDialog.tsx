import { useCallback, useRef, useState } from 'react';
import type { ReactNode, RefObject } from 'react';
import {
  AlertDialog,
  AlertDialogBackdrop,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from '@ui-sdk/react/alert-dialog';
import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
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
  cancelRef: RefObject<HTMLButtonElement | null>;
  titleRef: RefObject<HTMLHeadingElement | null>;
}

function ConfirmDialogInner({
  onOpenChange,
  variant,
  title,
  description,
  confirmLabel = 'Confirm',
  cancelLabel = 'Cancel',
  closeLabel = 'Close dialog',
  blockingItemsHeading = 'Active references blocking deletion:',
  onConfirm,
  loading = false,
  blockingItems = [],
  requireAckCheckbox,
  children,
  cancelRef,
  titleRef,
}: ConfirmDialogInnerProps) {
  const [acked, setAcked] = useState(false);

  const isConflict = variant === 'conflict-409';
  const isDestructive = variant === 'destructive';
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
            <AlertDialogTitle
              ref={titleRef}
              tabIndex={-1}
              className="type-heading-display text-fg focus-visible:outline-none focus-visible:shadow-none"
            >
              {title}
            </AlertDialogTitle>
            <AlertDialogDescription className="type-body text-fg-secondary">
              {description}
            </AlertDialogDescription>
          </div>
        </div>
        <CloseButton aria-label={closeLabel} onClick={() => onOpenChange(false)} />
      </div>

      {blockingItems.length > 0 ? (
        <div className="mt-4 rounded-md border border-warn/30 bg-input p-3">
          <p className="type-meta mb-2 text-warn">{blockingItemsHeading}</p>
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
        <label className="mt-4 flex cursor-pointer items-center gap-2.5 rounded-md border border-line-hairline bg-input px-3 py-2.5">
          <input
            type="checkbox"
            checked={acked}
            onChange={(e) => setAcked(e.target.checked)}
            className="size-4 accent-accent"
          />
          <span className="type-table text-fg">{requireAckCheckbox}</span>
        </label>
      ) : null}

      <div className="mt-6 flex flex-wrap items-center justify-end gap-2">
        {!isConflict ? (
          <AlertDialogClose
            render={<Button ref={cancelRef} variant="secondary" size="md" disabled={loading} />}
          >
            {cancelLabel}
          </AlertDialogClose>
        ) : null}

        {isConflict ? (
          <AlertDialogClose render={<Button ref={cancelRef} variant="primary" size="md" />}>
            {confirmLabel === 'Confirm' ? 'Close' : confirmLabel}
          </AlertDialogClose>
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
    </>
  );
}

type ModalHideStore = {
  counts: WeakMap<Element, number>;
  originals: WeakMap<Element, string | null>;
};

const MODAL_HIDE_KEY = Symbol.for('waygate.ui.modalAriaHidden');

function getModalHideStore(): ModalHideStore {
  const host = globalThis as Record<PropertyKey, unknown>;
  let store = host[MODAL_HIDE_KEY] as ModalHideStore | undefined;
  if (!store) {
    store = { counts: new WeakMap(), originals: new WeakMap() };
    host[MODAL_HIDE_KEY] = store;
  }
  return store;
}

function hideModalOutside(contentEl: HTMLElement): () => void {
  const store = getModalHideStore();
  const hidden: Element[] = [];
  let current: HTMLElement | null = contentEl;
  while (current && current !== document.body && current.parentElement) {
    const parent: HTMLElement = current.parentElement;
    for (const sibling of Array.from(parent.children)) {
      if (sibling === current) continue;
      const tag = sibling.tagName;
      if (tag === 'SCRIPT' || tag === 'STYLE' || tag === 'TEMPLATE' || tag === 'LINK' || tag === 'META') {
        continue;
      }
      const ariaLive = sibling.getAttribute('aria-live');
      if (ariaLive && ariaLive !== 'off') continue;
      const prevCount = store.counts.get(sibling) ?? 0;
      if (prevCount === 0) {
        store.originals.set(sibling, sibling.getAttribute('aria-hidden'));
        sibling.setAttribute('aria-hidden', 'true');
      }
      store.counts.set(sibling, prevCount + 1);
      hidden.push(sibling);
    }
    current = parent;
  }
  return () => {
    for (const el of hidden) {
      const nextCount = (store.counts.get(el) ?? 1) - 1;
      if (nextCount <= 0) {
        store.counts.delete(el);
        const original = store.originals.get(el);
        store.originals.delete(el);
        if (original === null || original === undefined) {
          el.removeAttribute('aria-hidden');
        } else {
          el.setAttribute('aria-hidden', original);
        }
      } else {
        store.counts.set(el, nextCount);
      }
    }
  };
}

export function ConfirmDialog({ open, onOpenChange, ...rest }: ConfirmDialogProps) {
  const cancelRef = useRef<HTMLButtonElement | null>(null);
  const titleRef = useRef<HTMLHeadingElement | null>(null);

  const contentRef = useCallback(
    (el: HTMLDivElement | null) => {
      if (!el || !open) return;
      const previousActive =
        document.activeElement instanceof HTMLElement &&
        document.activeElement !== document.body &&
        !el.contains(document.activeElement)
          ? document.activeElement
          : null;
      const restoreOutside = hideModalOutside(el);
      if (!el.contains(document.activeElement)) {
        (cancelRef.current ?? titleRef.current ?? el).focus({ preventScroll: true });
      }
      return () => {
        restoreOutside();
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
    <AlertDialog open={open} onOpenChange={(next) => onOpenChange(next)}>
      <AlertDialogBackdrop className="fixed inset-0 z-[70] m-0 border-0 bg-backdrop p-0 backdrop-blur-[2px]" />
      <AlertDialogContent
        ref={contentRef}
        initialFocus={() => cancelRef.current ?? titleRef.current}
        className={cn(
          'fixed top-1/2 left-1/2 z-[70] m-0 w-[calc(100vw-24px)] max-w-[460px] -translate-x-1/2 -translate-y-1/2',
          'rounded-xl border border-line-rim bg-elevated p-6 shadow-overlay',
          'overscroll-contain focus-visible:outline-none focus-visible:shadow-overlay',
        )}
      >
        {open ? (
          <ConfirmDialogInner
            onOpenChange={onOpenChange}
            cancelRef={cancelRef}
            titleRef={titleRef}
            {...rest}
          />
        ) : null}
      </AlertDialogContent>
    </AlertDialog>
  );
}
