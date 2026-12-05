import { forwardRef } from 'react';
import type { ComponentPropsWithoutRef, ReactNode } from 'react';
import {
  Tabs as SdkTabs,
  TabsList as SdkTabsList,
  TabsPanel as SdkTabsPanel,
  TabsTab as SdkTabsTab,
} from '@ui-sdk/react/tabs';
import { cn } from '@/common/cn';
import { PillLabel } from './Pill';

export type TabsVariant = 'pill' | 'underline';

export interface TabsRootProps extends Omit<
  ComponentPropsWithoutRef<'div'>,
  'defaultValue' | 'onChange' | 'onSelect'
> {
  value?: string;
  defaultValue?: string;
  onValueChange?: (value: string) => void;
  orientation?: 'horizontal' | 'vertical';
  activation?: 'automatic' | 'manual';
  loop?: boolean;
}

export const TabsRoot = forwardRef<HTMLDivElement, TabsRootProps>(
  (
    { value, defaultValue, onValueChange, orientation, activation = 'automatic', loop = true, ...rest },
    ref,
  ) => (
    <SdkTabs
      ref={ref}
      value={value}
      defaultValue={defaultValue}
      onValueChange={
        onValueChange
          ? (next) => {
              if (next !== null) onValueChange(next);
            }
          : undefined
      }
      orientation={orientation}
      activation={activation}
      loop={loop}
      {...rest}
    />
  ),
);
TabsRoot.displayName = 'TabsRoot';

export interface TabsListProps extends ComponentPropsWithoutRef<'div'> {
  variant?: TabsVariant;
}

export const TabsList = forwardRef<HTMLDivElement, TabsListProps>(
  ({ variant = 'pill', className, children, ...rest }, ref) => (
    <SdkTabsList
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
    </SdkTabsList>
  ),
);
TabsList.displayName = 'TabsList';

export interface TabsTriggerProps extends Omit<ComponentPropsWithoutRef<'button'>, 'value'> {
  value: string;
  variant?: TabsVariant;
  icon?: ReactNode;
  badge?: ReactNode;
}

export const TabsTrigger = forwardRef<HTMLButtonElement, TabsTriggerProps>(
  ({ value, variant = 'pill', icon, badge, disabled, className, children, ...rest }, ref) => (
    <SdkTabsTab
      ref={ref}
      value={value}
      disabled={disabled}
      className={cn(
        'waygate-touch-target inline-flex items-center justify-center gap-1.5 text-[0.75rem] leading-none font-medium whitespace-nowrap select-none',
        'transition-[background-color,color,border-color] duration-150 ease-out',
        'disabled:cursor-not-allowed disabled:opacity-45 data-[disabled]:cursor-not-allowed data-[disabled]:opacity-45',
        variant === 'pill'
          ? 'waygate-pill h-8 rounded-full border border-transparent px-3 text-fg-secondary hover:text-fg data-[selected]:waygate-pill-active data-[selected]:border-accent-signal/35 data-[selected]:text-fg'
          : 'h-10 border-b-2 border-transparent px-3.5 text-fg-secondary hover:text-fg data-[selected]:border-accent-signal data-[selected]:text-fg',
        className,
      )}
      {...rest}
    >
      {icon ? (
        <span className="inline-flex shrink-0 items-center" aria-hidden="true">
          {icon}
        </span>
      ) : null}
      {typeof children === 'string' || typeof children === 'number' ? (
        <PillLabel>{children}</PillLabel>
      ) : (
        children
      )}
      {badge !== undefined && badge !== null ? (
        <span className="waygate-pill mono inline-flex h-5 items-center rounded-full border border-transparent bg-elevated px-1.5 text-[0.6875rem] leading-none font-medium text-fg-secondary">
          <PillLabel>{String(badge)}</PillLabel>
        </span>
      ) : null}
    </SdkTabsTab>
  ),
);
TabsTrigger.displayName = 'TabsTrigger';

export interface TabsContentProps extends ComponentPropsWithoutRef<'div'> {
  value: string;
  keepMounted?: boolean;
}

export const TabsContent = forwardRef<HTMLDivElement, TabsContentProps>(
  ({ value, keepMounted, className, ...rest }, ref) => (
    <SdkTabsPanel
      ref={ref}
      value={value}
      keepMounted={keepMounted}
      className={cn('focus-visible:outline-none', className)}
      {...rest}
    />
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
      defaultValue={value === undefined ? (defaultValue ?? items[0]?.value) : undefined}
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
