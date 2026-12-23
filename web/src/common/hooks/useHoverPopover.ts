import { useCallback, useEffect, useRef, useState } from 'react';
import type { PointerEvent } from 'react';

export interface UseHoverPopoverOptions {
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  openDelay?: number;
  closeDelay?: number;
}

export function useHoverPopover({
  open,
  onOpenChange,
  openDelay = 120,
  closeDelay = 150,
}: UseHoverPopoverOptions) {
  const [uncontrolledOpen, setUncontrolledOpen] = useState(false);
  const isControlled = open !== undefined;
  const isOpen = isControlled ? open : uncontrolledOpen;

  const isOpenRef = useRef(isOpen);
  const openTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const closeTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const openedByHoverRef = useRef(false);
  const pinnedByClickRef = useRef(false);

  useEffect(() => {
    isOpenRef.current = isOpen;
  }, [isOpen]);

  const clearTimers = useCallback(() => {
    if (openTimerRef.current !== null) {
      clearTimeout(openTimerRef.current);
      openTimerRef.current = null;
    }
    if (closeTimerRef.current !== null) {
      clearTimeout(closeTimerRef.current);
      closeTimerRef.current = null;
    }
  }, []);

  useEffect(() => clearTimers, [clearTimers]);

  const setOpen = useCallback(
    (next: boolean) => {
      isOpenRef.current = next;
      if (!isControlled) {
        setUncontrolledOpen(next);
      }
      onOpenChange?.(next);
    },
    [isControlled, onOpenChange],
  );

  const handleOpenChange = useCallback(
    (next: boolean, reason?: string) => {
      clearTimers();
      if (!next && openedByHoverRef.current && reason === 'trigger-press') {
        openedByHoverRef.current = false;
        pinnedByClickRef.current = true;
        setOpen(true);
        return;
      }
      if (next) {
        openedByHoverRef.current = false;
        pinnedByClickRef.current = true;
      } else {
        openedByHoverRef.current = false;
        pinnedByClickRef.current = false;
      }
      setOpen(next);
    },
    [clearTimers, setOpen],
  );

  const handlePointerEnter = useCallback(
    (event: PointerEvent<HTMLElement>) => {
      if (event.pointerType === 'touch') return;
      if (closeTimerRef.current !== null) {
        clearTimeout(closeTimerRef.current);
        closeTimerRef.current = null;
      }
      if (isOpenRef.current || openTimerRef.current !== null) return;
      openTimerRef.current = setTimeout(() => {
        openTimerRef.current = null;
        openedByHoverRef.current = true;
        pinnedByClickRef.current = false;
        setOpen(true);
      }, openDelay);
    },
    [openDelay, setOpen],
  );

  const handlePointerLeave = useCallback(
    (event: PointerEvent<HTMLElement>) => {
      if (event.pointerType === 'touch') return;
      if (openTimerRef.current !== null) {
        clearTimeout(openTimerRef.current);
        openTimerRef.current = null;
      }
      if (pinnedByClickRef.current || !isOpenRef.current) return;
      if (closeTimerRef.current !== null) {
        clearTimeout(closeTimerRef.current);
      }
      closeTimerRef.current = setTimeout(() => {
        closeTimerRef.current = null;
        if (!pinnedByClickRef.current) {
          setOpen(false);
        }
      }, closeDelay);
    },
    [closeDelay, setOpen],
  );

  const isHoverOpened = useCallback(() => openedByHoverRef.current, []);
  const shouldPreventCloseAutoFocus = useCallback(() => openedByHoverRef.current || isOpenRef.current, []);

  return {
    isOpen,
    handleOpenChange,
    handlePointerEnter,
    handlePointerLeave,
    isHoverOpened,
    shouldPreventCloseAutoFocus,
  };
}
