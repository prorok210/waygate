import { useCallback } from 'react';
import type { ReactNode } from 'react';
import {
  Drawer as SdkDrawer,
  DrawerBackdrop,
  DrawerContent,
  DrawerDescription,
  DrawerTitle,
} from '@ui-sdk/react/drawer';
import { cn } from '@/common/cn';
import { useDiscardConfirm } from '@/common/hooks/useDiscardConfirm';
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

export function Drawer({
  open,
  onOpenChange,
  side = 'right',
  width = 480,
  title,
  subtitle,
  hideHeader = false,
  ariaLabel,
  dirty = false,
  dirtyMessage = 'You have unsaved changes. Discard them?',
  keepEditingLabel = 'Keep Editing',
  discardLabel = 'Discard Changes',
  closeLabel = 'Close inspector',
  footer,
  children,
  className,
  bodyClassName,
}: DrawerProps) {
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

  const sideClasses = side === 'left' ? 'border-r md:rounded-r-lg' : 'border-l md:rounded-l-lg';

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
        const firstFocusable = el.querySelector<HTMLElement>(
          'input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), button:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])',
        );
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
    <SdkDrawer
      open={open}
      side={side}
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
      <DrawerBackdrop className="fixed inset-0 z-40 m-0 border-0 bg-backdrop p-0 backdrop-blur-[2px]" />
      <DrawerContent
        ref={contentRef}
        aria-label={ariaLabel}
        className={cn(
          'relative z-50 m-0 flex h-full w-screen max-w-[100vw] flex-col p-0',
          'border-line-rim bg-elevated shadow-overlay',
          'md:max-w-[calc(100vw-80px)]',
          'overscroll-contain focus-visible:outline-none focus-visible:shadow-overlay',
          sideClasses,
          WIDTH_CLASSES[width],
          className,
        )}
      >
        {hideHeader ? (
          <>
            <DrawerTitle className="sr-only">{title}</DrawerTitle>
            <DrawerDescription className="sr-only">{subtitle ?? title}</DrawerDescription>
          </>
        ) : (
          <header
            className={cn(
              'flex shrink-0 justify-between gap-3 border-b border-line-hairline px-6 py-4',
              subtitle ? 'items-start' : 'items-center',
            )}
          >
            <div className="flex min-w-0 flex-col gap-0.5">
              <DrawerTitle className="type-heading-display truncate text-fg">{title}</DrawerTitle>
              {subtitle ? (
                <DrawerDescription className="type-meta truncate text-fg-secondary">
                  {subtitle}
                </DrawerDescription>
              ) : (
                <DrawerDescription className="sr-only">{title}</DrawerDescription>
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
      </DrawerContent>
    </SdkDrawer>
  );
}

export type SlideOverInspectorProps = Omit<DrawerProps, 'side' | 'width'> & {
  width?: 480 | 520 | 560;
};

export const SlideOverInspector = Drawer;
