import { createContext, forwardRef, useCallback, useContext, useState } from 'react';
import type { ComponentPropsWithoutRef, ReactNode } from 'react';
import { Tabs as BaseTabs } from '@base-ui/react/tabs';
import { cn } from '@/common/cn';
import { Chevron } from './icons';
import { Pill, PillLabel } from './Pill';

export type TabsVariant = 'pill' | 'underline';

interface TabsActivationContextValue {
  activateOnFocus: boolean;
  loopFocus: boolean;
  activeValue: string | undefined;
}

const TabsActivationContext = createContext<TabsActivationContextValue>({
  activateOnFocus: true,
  loopFocus: true,
  activeValue: undefined,
});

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
    {
      value,
      defaultValue,
      onValueChange,
      orientation,
      activation = 'automatic',
      loop = true,
      children,
      ...rest
    },
    ref,
  ) => {
    const [uncontrolledValue, setUncontrolledValue] = useState<string | undefined>(defaultValue);
    const activeValue = value !== undefined ? value : uncontrolledValue;

    return (
      <TabsActivationContext.Provider
        value={{ activateOnFocus: activation === 'automatic', loopFocus: loop, activeValue }}
      >
        <BaseTabs.Root
          ref={ref}
          value={value}
          defaultValue={defaultValue}
          onValueChange={(next) => {
            if (next !== null && next !== undefined) {
              const nextStr = String(next);
              if (value === undefined) {
                setUncontrolledValue(nextStr);
              }
              onValueChange?.(nextStr);
            }
          }}
          orientation={orientation}
          {...rest}
        >
          {children}
        </BaseTabs.Root>
      </TabsActivationContext.Provider>
    );
  },
);
TabsRoot.displayName = 'TabsRoot';

export interface TabsListProps extends ComponentPropsWithoutRef<'div'> {
  variant?: TabsVariant;
  size?: 'sm' | 'md';
}

function updateScrollFades(
  el: HTMLElement,
  setEdges: React.Dispatch<React.SetStateAction<{ left: boolean; right: boolean }>>,
) {
  const left = el.scrollLeft > 2;
  const right = el.scrollLeft + el.clientWidth < el.scrollWidth - 2;
  setEdges((prev) => (prev.left === left && prev.right === right ? prev : { left, right }));
}

export const TabsList = forwardRef<HTMLDivElement, TabsListProps>(
  ({ variant = 'pill', size = 'md', className, children, onScroll, ...rest }, ref) => {
    const { activateOnFocus, loopFocus } = useContext(TabsActivationContext);
    const [scrollEdges, setScrollEdges] = useState({ left: false, right: false });

    const setMergedRef = useCallback(
      (node: HTMLDivElement | null) => {
        let forwardedCleanup: (() => void) | void;
        if (typeof ref === 'function') {
          forwardedCleanup = ref(node);
        } else if (ref) {
          ref.current = node;
        }
        let observer: ResizeObserver | undefined;
        if (node && variant === 'underline') {
          updateScrollFades(node, setScrollEdges);
          if (typeof ResizeObserver !== 'undefined') {
            observer = new ResizeObserver(() => updateScrollFades(node, setScrollEdges));
            observer.observe(node);
          }
        }
        return () => {
          observer?.disconnect();
          if (typeof forwardedCleanup === 'function') {
            forwardedCleanup();
          } else if (typeof ref === 'function') {
            ref(null);
          } else if (ref) {
            ref.current = null;
          }
        };
      },
      [ref, variant],
    );

    const listEl = (
      <BaseTabs.List
        ref={setMergedRef}
        activateOnFocus={activateOnFocus}
        loopFocus={loopFocus}
        onScroll={(event) => {
          if (variant === 'underline') {
            updateScrollFades(event.currentTarget, setScrollEdges);
          }
          onScroll?.(event);
        }}
        className={cn(
          variant === 'pill'
            ? size === 'sm'
              ? 'inline-flex flex-wrap items-center gap-0.5 rounded-md border border-line-hairline bg-input p-0.5'
              : 'inline-flex flex-wrap items-center gap-1 rounded-md border border-line-hairline bg-input p-1'
            : 'scrollbar-none flex max-w-full flex-nowrap items-center gap-5 overflow-x-auto border-b border-line-hairline md:flex-wrap md:overflow-visible',
          className,
        )}
        {...rest}
      >
        {children}
      </BaseTabs.List>
    );

    if (variant !== 'underline') {
      return listEl;
    }

    return (
      <div className="relative max-w-full min-w-0">
        {listEl}
        {scrollEdges.left ? (
          <div
            aria-hidden="true"
            data-testid="tabs-scroll-fade-left"
            className="pointer-events-none absolute inset-y-0 left-0 flex w-9 items-center justify-start bg-gradient-to-r from-canvas via-canvas/90 to-transparent pl-0.5 text-fg-muted md:hidden"
          >
            <Chevron direction="left" size={14} />
          </div>
        ) : null}
        {scrollEdges.right ? (
          <div
            aria-hidden="true"
            data-testid="tabs-scroll-fade-right"
            className="pointer-events-none absolute inset-y-0 right-0 flex w-9 items-center justify-end bg-gradient-to-l from-canvas via-canvas/90 to-transparent pr-0.5 text-fg-muted md:hidden"
          >
            <Chevron direction="right" size={14} />
          </div>
        ) : null}
      </div>
    );
  },
);
TabsList.displayName = 'TabsList';

export interface TabsTriggerProps extends Omit<ComponentPropsWithoutRef<'button'>, 'value'> {
  value: string;
  variant?: TabsVariant;
  size?: 'sm' | 'md';
  icon?: ReactNode;
  badge?: ReactNode;
}

export const TabsTrigger = forwardRef<HTMLButtonElement, TabsTriggerProps>(
  ({ value, variant = 'pill', size = 'md', icon, badge, disabled, className, children, ...rest }, ref) => (
    <BaseTabs.Tab
      ref={ref}
      value={value}
      disabled={disabled}
      className={cn(
        'waygate-touch-target inline-flex shrink-0 items-center justify-center gap-1.5 text-[0.75rem] leading-none font-medium whitespace-nowrap select-none',
        'transition-[background-color,color,border-color] duration-150 ease-out',
        'disabled:cursor-not-allowed disabled:opacity-45 data-[disabled]:cursor-not-allowed data-[disabled]:opacity-45',
        variant === 'pill'
          ? size === 'sm'
            ? 'waygate-pill h-9 rounded-sm border border-transparent px-2.5 text-fg-secondary hover:text-fg data-[active]:waygate-pill-active data-[active]:border-accent-signal/35 data-[active]:text-fg md:h-7'
            : 'waygate-pill h-9 rounded-sm border border-transparent px-3 text-fg-secondary hover:text-fg data-[active]:waygate-pill-active data-[active]:border-accent-signal/35 data-[active]:text-fg md:h-8'
          : '-mb-px h-11 border-b-2 border-transparent px-1 text-[0.8125rem] text-fg-secondary hover:text-fg data-[active]:border-accent-signal data-[active]:text-accent-signal md:h-10',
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
        <Pill size="xs" className="mono border-transparent bg-elevated px-1.5 text-fg-secondary">
          {badge}
        </Pill>
      ) : null}
    </BaseTabs.Tab>
  ),
);
TabsTrigger.displayName = 'TabsTrigger';

export interface TabsContentProps extends ComponentPropsWithoutRef<'div'> {
  value: string;
  keepMounted?: boolean;
}

export const TabsContent = forwardRef<HTMLDivElement, TabsContentProps>(
  ({ value, keepMounted, className, ...rest }, ref) => {
    const { activeValue } = useContext(TabsActivationContext);
    if (!keepMounted && activeValue !== undefined && activeValue !== value) {
      return null;
    }
    return (
      <BaseTabs.Panel
        ref={ref}
        value={value}
        keepMounted={keepMounted}
        className={cn('focus-visible:outline-none focus-visible:shadow-none', className)}
        {...rest}
      />
    );
  },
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
  size?: 'sm' | 'md';
  endSlot?: ReactNode;
  beforeContent?: ReactNode;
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
  size = 'md',
  endSlot,
  beforeContent,
  'aria-label': ariaLabel,
  className,
  listClassName,
  contentClassName,
}: TabsProps<T>) {
  const hasContent = items.some((item) => item.content !== undefined);

  const listNode = (
    <TabsList
      variant={variant}
      size={size}
      aria-label={ariaLabel}
      className={cn(endSlot && variant === 'underline' && 'border-b-0', listClassName)}
    >
      {items.map((item) => (
        <TabsTrigger
          key={item.value}
          id={item.id}
          aria-controls={item.panelId}
          value={item.value}
          variant={variant}
          size={size}
          icon={item.icon}
          badge={item.badge}
          disabled={item.disabled}
        >
          {item.label}
        </TabsTrigger>
      ))}
    </TabsList>
  );

  return (
    <TabsRoot
      value={value}
      defaultValue={value === undefined ? (defaultValue ?? items[0]?.value) : undefined}
      onValueChange={onValueChange ? (next) => onValueChange(next as T) : undefined}
      className={cn('flex flex-col gap-4', className)}
    >
      {endSlot ? (
        <div
          className={cn(
            'flex flex-wrap items-center justify-between gap-x-4 gap-y-2',
            variant === 'underline' && 'border-b border-line-hairline',
          )}
        >
          {listNode}
          <div className={cn('flex flex-wrap items-center gap-2', variant === 'underline' && 'pb-1.5')}>
            {endSlot}
          </div>
        </div>
      ) : (
        listNode
      )}
      {beforeContent}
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
