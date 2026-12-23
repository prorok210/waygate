import { isValidElement, useCallback, useId, useRef } from 'react';
import type { MouseEvent, ReactElement, ReactNode } from 'react';
import { Popover as BasePopover } from '@base-ui/react/popover';
import { cn } from '@/common/cn';
import { useHoverPopover } from '@/common/hooks/useHoverPopover';

export interface HoverPopoverProps {
  trigger: ReactNode;
  children: ReactNode;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  openDelay?: number;
  closeDelay?: number;
  side?: 'top' | 'right' | 'bottom' | 'left';
  align?: 'start' | 'center' | 'end';
  sideOffset?: number;
  collisionPadding?: number;
  contentClassName?: string;
  contentTestId?: string;
  onContentClick?: (event: MouseEvent<HTMLDivElement>) => void;
}

export function HoverPopover({
  trigger,
  children,
  open,
  onOpenChange,
  openDelay = 120,
  closeDelay = 150,
  side = 'bottom',
  align = 'start',
  sideOffset = 6,
  collisionPadding = 12,
  contentClassName,
  contentTestId,
  onContentClick,
}: HoverPopoverProps) {
  const generatedTriggerId = useId();
  const popupRef = useRef<HTMLDivElement | null>(null);
  const { isOpen, handleOpenChange, handlePointerEnter, handlePointerLeave, isHoverOpened } = useHoverPopover(
    {
      open,
      onOpenChange,
      openDelay,
      closeDelay,
    },
  );

  const hoverOpened = isHoverOpened();
  const triggerElement = isValidElement<{ id?: string }>(trigger)
    ? (trigger as ReactElement<{ id?: string }>)
    : null;
  const triggerId = triggerElement?.props.id ?? generatedTriggerId;
  const isNonNativeTrigger = Boolean(
    triggerElement && typeof triggerElement.type === 'string' && triggerElement.type !== 'button',
  );

  const setPopupNode = useCallback(
    (el: HTMLDivElement | null) => {
      popupRef.current = el;
      if (!el || !isOpen) return;
      if (!hoverOpened && !el.contains(document.activeElement)) {
        el.focus({ preventScroll: true });
      }
      return () => {
        if (!hoverOpened) {
          const triggerEl = document.getElementById(triggerId);
          if (
            triggerEl &&
            (!document.activeElement ||
              document.activeElement === document.body ||
              el.contains(document.activeElement))
          ) {
            triggerEl.focus({ preventScroll: true });
          }
        }
      };
    },
    [hoverOpened, isOpen, triggerId],
  );

  return (
    <BasePopover.Root open={isOpen} onOpenChange={(next, details) => handleOpenChange(next, details?.reason)}>
      {triggerElement ? (
        <BasePopover.Trigger
          id={triggerId}
          render={triggerElement}
          nativeButton={!isNonNativeTrigger}
          onPointerEnter={handlePointerEnter}
          onPointerLeave={handlePointerLeave}
        />
      ) : (
        <BasePopover.Trigger
          id={triggerId}
          onPointerEnter={handlePointerEnter}
          onPointerLeave={handlePointerLeave}
        >
          {trigger}
        </BasePopover.Trigger>
      )}
      {isOpen ? (
        <BasePopover.Portal>
          <BasePopover.Positioner
            side={side}
            align={align}
            sideOffset={sideOffset}
            collisionPadding={collisionPadding}
            className="z-70"
          >
            <BasePopover.Popup
              ref={setPopupNode}
              role="dialog"
              tabIndex={-1}
              aria-labelledby={triggerId}
              initialFocus={hoverOpened ? false : popupRef}
              finalFocus={hoverOpened ? false : true}
              data-testid={contentTestId}
              onClick={onContentClick}
              onPointerEnter={handlePointerEnter}
              onPointerLeave={handlePointerLeave}
              className={cn(
                'z-70 m-0 min-w-[220px] max-w-[320px] rounded-lg border border-line-rim bg-elevated p-2.5 shadow-overlay focus-visible:outline-none focus-visible:shadow-overlay',
                contentClassName,
              )}
            >
              {children}
            </BasePopover.Popup>
          </BasePopover.Positioner>
        </BasePopover.Portal>
      ) : null}
    </BasePopover.Root>
  );
}
