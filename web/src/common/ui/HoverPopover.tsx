import { isValidElement, useCallback } from 'react';
import type { MouseEvent, ReactNode } from 'react';
import { Popover as SdkPopover, PopoverContent, PopoverTrigger } from '@ui-sdk/react/popover';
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
  const { isOpen, handleOpenChange, handlePointerEnter, handlePointerLeave, isHoverOpened } = useHoverPopover(
    {
      open,
      onOpenChange,
      openDelay,
      closeDelay,
    },
  );

  const hoverOpened = isHoverOpened();
  const contentRef = useCallback(
    (el: HTMLDivElement | null) => {
      if (el && isOpen && !hoverOpened && !el.contains(document.activeElement)) {
        el.focus({ preventScroll: true });
      }
    },
    [isOpen, hoverOpened],
  );

  return (
    <SdkPopover open={isOpen} onOpenChange={(next) => handleOpenChange(next)}>
      {isValidElement(trigger) ? (
        <PopoverTrigger
          render={trigger}
          onPointerEnter={handlePointerEnter}
          onPointerLeave={handlePointerLeave}
        />
      ) : (
        <PopoverTrigger onPointerEnter={handlePointerEnter} onPointerLeave={handlePointerLeave}>
          {trigger}
        </PopoverTrigger>
      )}
      <PopoverContent
        ref={contentRef}
        side={side}
        align={align}
        sideOffset={sideOffset}
        collisionPadding={collisionPadding}
        initialFocus={hoverOpened ? 'none' : 'content'}
        finalFocus={hoverOpened ? 'none' : undefined}
        data-testid={contentTestId}
        onClick={onContentClick}
        onPointerEnter={handlePointerEnter}
        onPointerLeave={handlePointerLeave}
        className={cn(
          'z-[60] m-0 min-w-[220px] max-w-[320px] rounded-lg border border-line-rim bg-elevated p-2.5 shadow-overlay focus-visible:outline-none focus-visible:shadow-overlay',
          contentClassName,
        )}
      >
        {children}
      </PopoverContent>
    </SdkPopover>
  );
}
