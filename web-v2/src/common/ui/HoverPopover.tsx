import type { MouseEvent, ReactNode } from 'react';
import { Popover as RadixPopover } from 'radix-ui';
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
  const {
    isOpen,
    handleOpenChange,
    handlePointerEnter,
    handlePointerLeave,
    isHoverOpened,
    shouldPreventCloseAutoFocus,
  } = useHoverPopover({
    open,
    onOpenChange,
    openDelay,
    closeDelay,
  });

  return (
    <RadixPopover.Root open={isOpen} onOpenChange={handleOpenChange}>
      <RadixPopover.Trigger asChild onPointerEnter={handlePointerEnter} onPointerLeave={handlePointerLeave}>
        {trigger}
      </RadixPopover.Trigger>
      <RadixPopover.Portal>
        <RadixPopover.Content
          side={side}
          align={align}
          sideOffset={sideOffset}
          collisionPadding={collisionPadding}
          data-testid={contentTestId}
          onClick={onContentClick}
          onPointerEnter={handlePointerEnter}
          onPointerLeave={handlePointerLeave}
          onOpenAutoFocus={(event) => {
            if (isHoverOpened()) {
              event.preventDefault();
            }
          }}
          onCloseAutoFocus={(event) => {
            if (shouldPreventCloseAutoFocus()) {
              event.preventDefault();
            }
          }}
          className={cn(
            'z-[60] min-w-[220px] max-w-[320px] rounded-lg border border-line-rim bg-elevated p-2.5 shadow-overlay focus-visible:outline-none',
            contentClassName,
          )}
        >
          {children}
        </RadixPopover.Content>
      </RadixPopover.Portal>
    </RadixPopover.Root>
  );
}
