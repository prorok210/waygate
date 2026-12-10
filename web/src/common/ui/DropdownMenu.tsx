import { Fragment, forwardRef, isValidElement } from 'react';
import type { ComponentPropsWithoutRef, ReactNode } from 'react';
import {
  Menu as SdkMenu,
  MenuContent as SdkMenuContent,
  MenuGroup as SdkMenuGroup,
  MenuGroupLabel as SdkMenuGroupLabel,
  MenuItem as SdkMenuItem,
  MenuSeparator as SdkMenuSeparator,
  MenuTrigger as SdkMenuTrigger,
} from '@ui-sdk/react/menu';
import { cn } from '@/common/cn';

export interface DropdownMenuRootProps {
  open?: boolean;
  defaultOpen?: boolean;
  onOpenChange?: (open: boolean) => void;
  children?: ReactNode;
}

export function DropdownMenuRoot({ open, defaultOpen, onOpenChange, children }: DropdownMenuRootProps) {
  return (
    <SdkMenu
      open={open}
      defaultOpen={open === undefined ? defaultOpen : undefined}
      onOpenChange={onOpenChange ? (next) => onOpenChange(next) : undefined}
    >
      {children}
    </SdkMenu>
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
      return <SdkMenuTrigger ref={ref} render={children} {...rest} />;
    }
    return (
      <SdkMenuTrigger ref={ref} {...rest}>
        {children}
      </SdkMenuTrigger>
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
    <SdkMenuContent
      ref={ref}
      side={side}
      sideOffset={sideOffset}
      align={align}
      alignOffset={alignOffset}
      collisionPadding={collisionPadding}
      className={cn(
        'z-[60] m-0 min-w-[180px] rounded-md border border-line-rim bg-elevated p-1.5 shadow-overlay',
        'focus-visible:outline-none focus-visible:shadow-overlay',
        className,
      )}
      {...rest}
    >
      {children}
    </SdkMenuContent>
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
  ({ className, tone = 'default', icon, disabled, value, onSelect, children, ...rest }, ref) => (
    <SdkMenuItem
      ref={ref}
      value={value}
      disabled={disabled}
      destructive={tone === 'danger' || undefined}
      onSelect={onSelect}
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
    </SdkMenuItem>
  ),
);
DropdownMenuItem.displayName = 'DropdownMenuItem';

export function DropdownMenuSeparator({ className }: { className?: string }) {
  return <SdkMenuSeparator className={cn('my-1 h-px bg-line-hairline', className)} />;
}

export function DropdownMenuGroup({ children, className }: { children: ReactNode; className?: string }) {
  return <SdkMenuGroup className={className}>{children}</SdkMenuGroup>;
}

export function DropdownMenuLabel({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <SdkMenuGroupLabel className={cn('type-meta px-3 py-1.5 text-fg-muted', className)}>
      {children}
    </SdkMenuGroupLabel>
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
