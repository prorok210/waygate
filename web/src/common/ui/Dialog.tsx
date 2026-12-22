import { useCallback } from 'react';
import type { ReactNode } from 'react';
import {
  Dialog as SdkDialog,
  DialogBackdrop,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@ui-sdk/react/dialog';
import { cn } from '@/common/cn';
import { useDiscardConfirm } from '@/common/hooks/useDiscardConfirm';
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
  const { confirmDiscardOpen, setConfirmDiscardOpen } = useDiscardConfirm(open, dirty);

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

  const showDiscardConfirm = confirmDiscardOpen;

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
        const firstFormControl = el.querySelector<HTMLElement>(
          'input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled])',
        );
        const firstFocusable =
          firstFormControl ??
          el.querySelector<HTMLElement>('button:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])');
        (firstFocusable ?? el).focus({ preventScroll: true });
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
    <SdkDialog
      open={open}
      dismissible={!dirty}
      onDismissAttempt={() => {
        setConfirmDiscardOpen(true);
      }}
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
      <DialogBackdrop className="fixed inset-0 z-50 m-0 border-0 bg-backdrop p-0 backdrop-blur-[2px]" />
      <DialogContent
        ref={contentRef}
        className={cn(
          'fixed top-1/2 left-1/2 z-50 m-0 flex max-h-[calc(100vh-32px)] w-[calc(100vw-24px)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden',
          'rounded-xl border border-line-rim bg-elevated p-0 shadow-overlay',
          'overscroll-contain focus-visible:outline-none focus-visible:shadow-overlay',
          SIZE_CLASSES[size],
          className,
        )}
      >
        {hideHeader ? (
          <>
            <DialogTitle className="sr-only">{title}</DialogTitle>
            <DialogDescription className="sr-only">{description ?? title}</DialogDescription>
          </>
        ) : (
          <header
            className={cn(
              'flex shrink-0 justify-between gap-3 border-b border-line-hairline px-6 py-4',
              description ? 'items-start' : 'items-center',
            )}
          >
            <div className="flex min-w-0 flex-col gap-0.5">
              <DialogTitle className="type-heading-display truncate text-fg">{title}</DialogTitle>
              {description ? (
                <DialogDescription className="type-body text-fg-secondary">{description}</DialogDescription>
              ) : (
                <DialogDescription className="sr-only">{title}</DialogDescription>
              )}
            </div>
            <CloseButton aria-label={closeLabel} onClick={attemptClose} />
          </header>
        )}

        {showDiscardConfirm ? (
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
      </DialogContent>
    </SdkDialog>
  );
}
