import { forwardRef } from 'react';
import type { ComponentPropsWithoutRef, ReactNode } from 'react';
import { Tabs as RadixTabs } from 'radix-ui';
import { cn } from '@/common/cn';

export type TabsVariant = 'pill' | 'underline';

export const TabsRoot = RadixTabs.Root;

export interface TabsListProps extends ComponentPropsWithoutRef<typeof RadixTabs.List> {
  variant?: TabsVariant;
}

export const TabsList = forwardRef<HTMLDivElement, TabsListProps>(
  ({ variant = 'pill', className, children, ...rest }, ref) => (
    <RadixTabs.List
      ref={ref}
      className={cn(
        variant === 'pill'
          ? 'inline-flex flex-wrap items-center gap-1 rounded-full border border-line-hairline bg-input p-1'
          : 'flex flex-wrap items-center gap-1 border-b border-line-hairline',
        className,
      )}
      {...rest}
    >
      {children}
    </RadixTabs.List>
  ),
);
TabsList.displayName = 'TabsList';

export interface TabsTriggerProps extends ComponentPropsWithoutRef<typeof RadixTabs.Trigger> {
  variant?: TabsVariant;
  icon?: ReactNode;
  badge?: ReactNode;
}

export const TabsTrigger = forwardRef<HTMLButtonElement, TabsTriggerProps>(
  ({ variant = 'pill', icon, badge, className, children, ...rest }, ref) => (
    <RadixTabs.Trigger
      ref={ref}
      className={cn(
        'waygate-touch-target inline-flex items-center justify-center gap-1.5 text-[0.75rem] font-medium whitespace-nowrap select-none',
        'transition-[background-color,color,border-color] duration-150 ease-out',
        'disabled:cursor-not-allowed disabled:opacity-45',
        variant === 'pill'
          ? 'h-8 rounded-full border border-transparent px-3 text-fg-secondary hover:text-fg data-[state=active]:waygate-pill-active data-[state=active]:border-accent-signal/35 data-[state=active]:text-fg'
          : 'h-10 border-b-2 border-transparent px-3.5 text-fg-secondary hover:text-fg data-[state=active]:border-accent-signal data-[state=active]:text-fg',
        className,
      )}
      {...rest}
    >
      {icon ? (
        <span className="inline-flex shrink-0 items-center" aria-hidden="true">
          {icon}
        </span>
      ) : null}
      <span>{children}</span>
      {badge !== undefined && badge !== null ? (
        <span className="type-mono-sm rounded-full bg-elevated px-1.5 py-0.5 text-[0.6875rem] text-fg-secondary">
          {badge}
        </span>
      ) : null}
    </RadixTabs.Trigger>
  ),
);
TabsTrigger.displayName = 'TabsTrigger';

export const TabsContent = forwardRef<HTMLDivElement, ComponentPropsWithoutRef<typeof RadixTabs.Content>>(
  ({ className, ...rest }, ref) => (
    <RadixTabs.Content ref={ref} className={cn('focus-visible:outline-none', className)} {...rest} />
  ),
);
TabsContent.displayName = 'TabsContent';

export interface TabItem<T extends string = string> {
  value: T;
  label: string;
  id?: string;
  panelId?: string;
  icon?: ReactNode;
  badge?: ReactNode;
  disabled?: boolean;
  content?: ReactNode;
}

export interface TabsProps<T extends string = string> {
  value?: T;
  defaultValue?: T;
  onValueChange?: (value: T) => void;
  items: readonly TabItem<T>[];
  variant?: TabsVariant;
  'aria-label'?: string;
  className?: string;
  listClassName?: string;
  contentClassName?: string;
}

export function Tabs<T extends string = string>({
  value,
  defaultValue,
  onValueChange,
  items,
  variant = 'pill',
  'aria-label': ariaLabel,
  className,
  listClassName,
  contentClassName,
}: TabsProps<T>) {
  const hasContent = items.some((item) => item.content !== undefined);

  return (
    <TabsRoot
      value={value}
      defaultValue={defaultValue ?? items[0]?.value}
      onValueChange={onValueChange ? (next) => onValueChange(next as T) : undefined}
      className={cn('flex flex-col gap-4', className)}
    >
      <TabsList variant={variant} aria-label={ariaLabel} className={listClassName}>
        {items.map((item) => (
          <TabsTrigger
            key={item.value}
            id={item.id}
            aria-controls={item.panelId}
            value={item.value}
            variant={variant}
            icon={item.icon}
            badge={item.badge}
            disabled={item.disabled}
          >
            {item.label}
          </TabsTrigger>
        ))}
      </TabsList>
      {hasContent
        ? items.map((item) =>
            item.content !== undefined ? (
              <TabsContent
                key={item.value}
                id={item.panelId}
                aria-labelledby={item.id}
                value={item.value}
                className={contentClassName}
              >
                {item.content}
              </TabsContent>
            ) : null,
          )
        : null}
    </TabsRoot>
  );
}
