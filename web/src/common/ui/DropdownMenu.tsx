import { Fragment, forwardRef, isValidElement } from 'react';
import type { ComponentPropsWithoutRef, ReactElement, ReactNode } from 'react';
import { Menu as BaseMenu } from '@base-ui/react/menu';
import { cn } from '@/common/cn';

export interface DropdownMenuRootProps {
  open?: boolean;
  defaultOpen?: boolean;
  onOpenChange?: (open: boolean) => void;
  children?: ReactNode;
}

export function DropdownMenuRoot({ open, defaultOpen, onOpenChange, children }: DropdownMenuRootProps) {
  return (
    <BaseMenu.Root
      open={open}
      defaultOpen={open === undefined ? defaultOpen : undefined}
      onOpenChange={onOpenChange ? (next) => onOpenChange(next) : undefined}
    >
      {children}
    </BaseMenu.Root>
  );
}

export interface DropdownMenuTriggerProps extends Omit<
  ComponentPropsWithoutRef<'button'>,
  'value' | 'defaultValue' | 'onChange' | 'onSelect'
> {
  asChild?: boolean;
  children?: ReactNode;
}

export const DropdownMenuTrigger = forwardRef<HTMLButtonElement, DropdownMenuTriggerProps>(
  ({ asChild = false, children, ...rest }, ref) => {
    if (asChild && isValidElement(children)) {
      const childEl = children as ReactElement;
      const isNonNative = typeof childEl.type === 'string' && childEl.type !== 'button';
      return <BaseMenu.Trigger ref={ref} render={childEl} nativeButton={!isNonNative} {...rest} />;
    }
    return (
      <BaseMenu.Trigger ref={ref} {...rest}>
        {children}
      </BaseMenu.Trigger>
    );
  },
);
DropdownMenuTrigger.displayName = 'DropdownMenuTrigger';

export interface DropdownMenuContentProps extends ComponentPropsWithoutRef<'div'> {
  side?: 'top' | 'right' | 'bottom' | 'left';
  align?: 'start' | 'center' | 'end';
  sideOffset?: number;
  alignOffset?: number;
  collisionPadding?: number;
  children: ReactNode;
}

export const DropdownMenuContent = forwardRef<HTMLDivElement, DropdownMenuContentProps>(
  (
    { className, sideOffset = 8, align = 'end', side, alignOffset, collisionPadding, children, ...rest },
    ref,
  ) => (
    <BaseMenu.Portal>
      <BaseMenu.Positioner
        side={side}
        sideOffset={sideOffset}
        align={align}
        alignOffset={alignOffset}
        collisionPadding={collisionPadding}
        className="z-[60]"
      >
        <BaseMenu.Popup
          ref={ref}
          className={cn(
            'z-[60] m-0 min-w-[180px] rounded-md border border-line-rim bg-elevated p-1.5 shadow-overlay',
            'focus-visible:outline-none focus-visible:shadow-overlay',
            className,
          )}
          {...rest}
        >
          {children}
        </BaseMenu.Popup>
      </BaseMenu.Positioner>
    </BaseMenu.Portal>
  ),
);
DropdownMenuContent.displayName = 'DropdownMenuContent';

export interface DropdownMenuItemProps extends Omit<
  ComponentPropsWithoutRef<'div'>,
  'onSelect' | 'onChange'
> {
  tone?: 'default' | 'danger';
  icon?: ReactNode;
  disabled?: boolean;
  value?: string;
  onSelect?: (event: Event) => void;
}

export const DropdownMenuItem = forwardRef<HTMLDivElement, DropdownMenuItemProps>(
  ({ className, tone = 'default', icon, disabled, value, onSelect, onClick, children, ...rest }, ref) => (
    <BaseMenu.Item
      ref={ref}
      disabled={disabled}
      data-value={value}
      data-destructive={tone === 'danger' ? '' : undefined}
      onClick={(event) => {
        onClick?.(event);
        onSelect?.(event.nativeEvent);
      }}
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
    </BaseMenu.Item>
  ),
);
DropdownMenuItem.displayName = 'DropdownMenuItem';

export function DropdownMenuSeparator({ className }: { className?: string }) {
  return <BaseMenu.Separator className={cn('my-1 h-px bg-line-hairline', className)} />;
}

export function DropdownMenuLabel({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <div role="presentation" className={cn('type-meta px-3 py-1.5 text-fg-muted', className)}>
      {children}
    </div>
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
          <Fragment key={item.id}>
            {item.separatorBefore ? <DropdownMenuSeparator /> : null}
            <DropdownMenuItem
              value={item.id}
              tone={item.tone}
              icon={item.icon}
              disabled={item.disabled}
              onSelect={() => item.onSelect()}
            >
              {item.label}
            </DropdownMenuItem>
          </Fragment>
        ))}
        {children}
      </DropdownMenuContent>
    </DropdownMenuRoot>
  );
}
