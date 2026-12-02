import type { MouseEvent, ReactNode } from 'react';
import { HoverCard as RadixHoverCard } from 'radix-ui';
import { cn } from '@/common/cn';

export interface HoverCardProps {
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

export function HoverCard({
  trigger,
  children,
  open,
  onOpenChange,
  openDelay = 120,
  closeDelay = 100,
  side = 'bottom',
  align = 'start',
  sideOffset = 6,
  collisionPadding = 12,
  contentClassName,
  contentTestId,
  onContentClick,
}: HoverCardProps) {
  return (
    <RadixHoverCard.Root
      open={open}
      onOpenChange={onOpenChange}
      openDelay={openDelay}
      closeDelay={closeDelay}
    >
      <RadixHoverCard.Trigger asChild>{trigger}</RadixHoverCard.Trigger>
      <RadixHoverCard.Portal>
        <RadixHoverCard.Content
          side={side}
          align={align}
          sideOffset={sideOffset}
          collisionPadding={collisionPadding}
          data-testid={contentTestId}
          onClick={onContentClick}
          className={cn(
            'z-50 min-w-[220px] max-w-[320px] rounded-lg border border-line-rim bg-elevated p-2.5 shadow-overlay',
            contentClassName,
          )}
        >
          {children}
        </RadixHoverCard.Content>
      </RadixHoverCard.Portal>
    </RadixHoverCard.Root>
  );
}
