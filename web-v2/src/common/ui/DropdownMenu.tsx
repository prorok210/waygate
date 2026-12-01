import { forwardRef } from 'react';
import type { ComponentPropsWithoutRef, ReactNode } from 'react';
import { DropdownMenu as RadixDropdown } from 'radix-ui';
import { cn } from '@/common/cn';

export const DropdownMenuRoot = RadixDropdown.Root;
export const DropdownMenuTrigger = RadixDropdown.Trigger;

export interface DropdownMenuContentProps extends ComponentPropsWithoutRef<typeof RadixDropdown.Content> {
  children: ReactNode;
}

export const DropdownMenuContent = forwardRef<HTMLDivElement, DropdownMenuContentProps>(
  ({ className, sideOffset = 8, align = 'end', children, ...rest }, ref) => (
    <RadixDropdown.Portal>
      <RadixDropdown.Content
        ref={ref}
        sideOffset={sideOffset}
        align={align}
        className={cn(
          'z-50 min-w-[180px] rounded-md border border-line-rim bg-elevated p-1.5 shadow-overlay',
          'focus-visible:outline-none',
          className,
        )}
        {...rest}
      >
        {children}
      </RadixDropdown.Content>
    </RadixDropdown.Portal>
  ),
);
DropdownMenuContent.displayName = 'DropdownMenuContent';

export interface DropdownMenuItemProps extends ComponentPropsWithoutRef<typeof RadixDropdown.Item> {
  tone?: 'default' | 'danger';
  icon?: ReactNode;
}

export const DropdownMenuItem = forwardRef<HTMLDivElement, DropdownMenuItemProps>(
  ({ className, tone = 'default', icon, children, ...rest }, ref) => (
    <RadixDropdown.Item
      ref={ref}
      className={cn(
        'waygate-touch-target type-table flex cursor-pointer items-center gap-2 rounded-sm px-3 py-2 select-none',
        'transition-[background-color,color] duration-150 ease-out',
        'outline-none data-[highlighted]:outline-2 data-[highlighted]:outline-focus-ring data-[highlighted]:outline-offset-[-2px]',
        'data-[disabled]:pointer-events-none data-[disabled]:opacity-45',
        tone === 'danger'
          ? 'text-crit data-[highlighted]:bg-crit-tint data-[highlighted]:text-crit'
          : 'text-fg data-[highlighted]:bg-elevated-hover data-[highlighted]:text-fg',
        className,
      )}
      {...rest}
    >
      {icon ? (
        <span className="inline-flex shrink-0 items-center" aria-hidden="true">
          {icon}
        </span>
      ) : null}
      <span className="min-w-0 flex-1 truncate">{children}</span>
    </RadixDropdown.Item>
  ),
);
DropdownMenuItem.displayName = 'DropdownMenuItem';

export function DropdownMenuSeparator({ className }: { className?: string }) {
  return <RadixDropdown.Separator className={cn('my-1 h-px bg-line-hairline', className)} />;
}

export function DropdownMenuLabel({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <RadixDropdown.Label className={cn('type-meta px-3 py-1.5 text-fg-muted', className)}>
      {children}
    </RadixDropdown.Label>
  );
}

export interface DropdownMenuItemConfig {
  id: string;
  label: string;
  icon?: ReactNode;
  tone?: 'default' | 'danger';
  disabled?: boolean;
  separatorBefore?: boolean;
  onSelect: () => void;
}

export interface DropdownMenuProps {
  trigger: ReactNode;
  items?: readonly DropdownMenuItemConfig[];
  header?: ReactNode;
  align?: 'start' | 'center' | 'end';
  sideOffset?: number;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  contentClassName?: string;
  children?: ReactNode;
}

export function DropdownMenu({
  trigger,
  items,
  header,
  align = 'end',
  sideOffset = 8,
  open,
  onOpenChange,
  contentClassName,
  children,
}: DropdownMenuProps) {
  return (
    <DropdownMenuRoot open={open} onOpenChange={onOpenChange}>
      <DropdownMenuTrigger asChild>{trigger}</DropdownMenuTrigger>
      <DropdownMenuContent align={align} sideOffset={sideOffset} className={contentClassName}>
        {header ? (
          <>
            {header}
            <DropdownMenuSeparator />
          </>
        ) : null}
        {items?.map((item) => (
          <div key={item.id}>
            {item.separatorBefore ? <DropdownMenuSeparator /> : null}
            <DropdownMenuItem
              tone={item.tone}
              icon={item.icon}
              disabled={item.disabled}
              onSelect={item.onSelect}
            >
              {item.label}
            </DropdownMenuItem>
          </div>
        ))}
        {children}
      </DropdownMenuContent>
    </DropdownMenuRoot>
  );
}
