import { Children, Fragment, forwardRef, isValidElement, useRef, useState } from 'react';
import type { ChangeEvent, ChangeEventHandler, ReactElement, ReactNode } from 'react';
import { Select as BaseSelect } from '@base-ui/react/select';
import { cn } from '@/common/cn';
import { Check, Chevron } from './icons';

const EMPTY_VALUE_SENTINEL = '__empty__';

export interface SelectOption {
  value: string;
  label: string;
  description?: string;
  disabled?: boolean;
}

export type SelectSize = 'sm' | 'md';

export interface SelectProps {
  id?: string;
  name?: string;
  value?: string | number | readonly string[];
  defaultValue?: string;
  onValueChange?: (value: string) => void;
  onOpenChange?: (open: boolean) => void;
  onChange?: ChangeEventHandler<HTMLSelectElement>;
  options?: readonly SelectOption[];
  placeholder?: string;
  ariaLabel?: string;
  ariaDescribedBy?: string;
  ariaInvalid?: boolean;
  'aria-label'?: string;
  'aria-describedby'?: string;
  'aria-invalid'?: boolean | 'true' | 'false';
  hasError?: boolean;
  disabled?: boolean;
  required?: boolean;
  size?: SelectSize;
  className?: string;
  contentClassName?: string;
  children?: ReactNode;
}

type ParsedSelectEntry =
  { kind: 'option'; option: SelectOption } | { kind: 'group'; label: string; options: SelectOption[] };

function extractTextContent(node: ReactNode): string {
  if (typeof node === 'string' || typeof node === 'number') {
    return String(node);
  }
  if (Array.isArray(node)) {
    return node.map(extractTextContent).join('');
  }
  if (isValidElement<{ children?: ReactNode }>(node)) {
    return extractTextContent(node.props.children);
  }
  return '';
}

function parseOptionElement(
  el: ReactElement<{ value?: string | number; disabled?: boolean; children?: ReactNode }>,
): SelectOption {
  const label = extractTextContent(el.props.children).trim();
  const rawValue = el.props.value !== undefined ? String(el.props.value) : label;
  return {
    value: rawValue,
    label: label || rawValue,
    disabled: Boolean(el.props.disabled),
  };
}

function parseChildrenEntries(children: ReactNode): ParsedSelectEntry[] {
  const entries: ParsedSelectEntry[] = [];

  for (const child of Children.toArray(children)) {
    if (!isValidElement(child)) continue;

    if (child.type === Fragment) {
      const frag = child as ReactElement<{ children?: ReactNode }>;
      entries.push(...parseChildrenEntries(frag.props.children));
      continue;
    }

    if (child.type === 'optgroup') {
      const groupEl = child as ReactElement<{ label?: string; children?: ReactNode }>;
      const groupOptions: SelectOption[] = [];
      for (const nested of parseChildrenEntries(groupEl.props.children)) {
        if (nested.kind === 'option') {
          groupOptions.push(nested.option);
        } else {
          groupOptions.push(...nested.options);
        }
      }
      entries.push({
        kind: 'group',
        label: groupEl.props.label ?? '',
        options: groupOptions,
      });
      continue;
    }

    if (child.type === 'option') {
      entries.push({
        kind: 'option',
        option: parseOptionElement(
          child as ReactElement<{ value?: string | number; disabled?: boolean; children?: ReactNode }>,
        ),
      });
    }
  }

  return entries;
}

function encodeItemValue(value: string): string {
  return value === '' ? EMPTY_VALUE_SENTINEL : value;
}

function decodeItemValue(value: string): string {
  return value === EMPTY_VALUE_SENTINEL ? '' : value;
}

function normalizeControlledValue(value: SelectProps['value']): string | undefined {
  if (value === undefined) return undefined;
  if (Array.isArray(value)) return String(value[0] ?? '');
  return String(value);
}

function hasOptionWithEmptyValue(entries: readonly ParsedSelectEntry[]): boolean {
  for (const entry of entries) {
    if (entry.kind === 'option' && entry.option.value === '') {
      return true;
    }
    if (entry.kind === 'group' && entry.options.some((opt) => opt.value === '')) {
      return true;
    }
  }
  return false;
}

function toLabelMap(entries: readonly ParsedSelectEntry[]): Record<string, string> {
  const map: Record<string, string> = {};
  for (const entry of entries) {
    if (entry.kind === 'option') {
      map[encodeItemValue(entry.option.value)] = entry.option.label;
    } else {
      for (const opt of entry.options) {
        map[encodeItemValue(opt.value)] = opt.label;
      }
    }
  }
  return map;
}

function dedupeIdList(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined;
  const ids = Array.from(new Set(value.split(/\s+/).filter(Boolean)));
  return ids.length > 0 ? ids.join(' ') : undefined;
}

function SelectItemRow({ option }: { option: SelectOption }) {
  return (
    <BaseSelect.Item
      value={encodeItemValue(option.value)}
      label={option.label}
      disabled={option.disabled}
      data-option-value={option.value}
      className={cn(
        'waygate-touch-target relative flex cursor-pointer items-start gap-2 rounded-sm py-2 pr-8 pl-2.5 text-[0.8125rem] font-medium text-fg select-none',
        'transition-[background-color,color] duration-150 ease-out',
        'outline-none data-[highlighted]:bg-elevated-hover data-[highlighted]:outline-2 data-[highlighted]:outline-offset-[-2px] data-[highlighted]:outline-focus-ring',
        'data-[selected]:bg-accent-tint/60 data-[selected]:text-fg',
        'data-[disabled]:pointer-events-none data-[disabled]:opacity-45',
      )}
    >
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <BaseSelect.ItemText>{option.label}</BaseSelect.ItemText>
        {option.description ? (
          <span className="type-meta text-fg-secondary">{option.description}</span>
        ) : null}
      </div>
      <BaseSelect.ItemIndicator className="absolute top-1/2 right-2.5 inline-flex -translate-y-1/2 items-center text-accent-signal">
        <Check size={14} />
      </BaseSelect.ItemIndicator>
    </BaseSelect.Item>
  );
}

export const Select = forwardRef<HTMLButtonElement, SelectProps>(
  (
    {
      id,
      name,
      value,
      defaultValue,
      onValueChange,
      onOpenChange,
      onChange,
      options,
      placeholder,
      ariaLabel,
      ariaDescribedBy,
      ariaInvalid,
      'aria-label': ariaLabelAttr,
      'aria-describedby': ariaDescribedByAttr,
      'aria-invalid': ariaInvalidAttr,
      hasError = false,
      disabled = false,
      required,
      size = 'md',
      className,
      contentClassName,
      children,
    },
    ref,
  ) => {
    const entries: ParsedSelectEntry[] = options
      ? options.map((option) => ({ kind: 'option', option }))
      : parseChildrenEntries(children);

    const hasEmptyOption = hasOptionWithEmptyValue(entries);
    const normalizedValue = normalizeControlledValue(value);

    const encodedValue: string | null | undefined =
      normalizedValue === undefined
        ? undefined
        : normalizedValue === ''
          ? hasEmptyOption
            ? EMPTY_VALUE_SENTINEL
            : null
          : normalizedValue;

    const encodedDefaultValue: string | null | undefined =
      normalizedValue !== undefined || defaultValue === undefined
        ? undefined
        : defaultValue === ''
          ? hasEmptyOption
            ? EMPTY_VALUE_SENTINEL
            : null
          : defaultValue;

    const itemsMap = toLabelMap(entries);

    const resolvedAriaLabel = ariaLabel ?? ariaLabelAttr;
    const resolvedAriaDescribedBy = ariaDescribedBy ?? ariaDescribedByAttr;
    const isInvalid =
      hasError || ariaInvalid === true || ariaInvalidAttr === true || ariaInvalidAttr === 'true';

    const handleValueChange = (rawNext: string | null) => {
      const decoded = decodeItemValue(rawNext ?? '');
      onValueChange?.(decoded);
      if (onChange) {
        const target = {
          value: decoded,
          name: name ?? '',
          id: id ?? '',
        } as HTMLSelectElement;
        onChange({
          target,
          currentTarget: target,
        } as ChangeEvent<HTMLSelectElement>);
      }
    };

    const [open, setOpen] = useState(false);
    const [portalMounted, setPortalMounted] = useState(false);
    const handledPointerDownRef = useRef(false);

    const setSelectOpen = (nextOpen: boolean) => {
      if (nextOpen) {
        setPortalMounted(true);
      }
      setOpen(nextOpen);
      onOpenChange?.(nextOpen);
    };

    const isJsdom = typeof navigator !== 'undefined' && /jsdom/i.test(navigator.userAgent);

    return (
      <BaseSelect.Root
        name={name}
        items={itemsMap}
        value={encodedValue}
        defaultValue={encodedDefaultValue}
        open={open}
        onValueChange={handleValueChange}
        onOpenChange={(nextOpen) => setSelectOpen(nextOpen)}
        onOpenChangeComplete={(nextOpen) => {
          if (!nextOpen) {
            setPortalMounted(false);
          }
        }}
        disabled={disabled}
        required={required}
      >
        <BaseSelect.Trigger
          ref={ref}
          id={id}
          aria-label={resolvedAriaLabel}
          aria-describedby={resolvedAriaDescribedBy}
          aria-invalid={isInvalid || undefined}
          data-value={normalizedValue ?? ''}
          render={(props) => (
            <button
              {...props}
              type="button"
              aria-describedby={dedupeIdList(props['aria-describedby'])}
              onMouseDown={(e) => {
                if (e.button === 0 && !disabled) {
                  handledPointerDownRef.current = true;
                  return;
                }
                props.onMouseDown?.(e);
              }}
              onClick={(e) => {
                if (handledPointerDownRef.current) {
                  handledPointerDownRef.current = false;
                  if (!disabled) {
                    setSelectOpen(!open);
                  }
                  return;
                }
                props.onClick?.(e);
              }}
              onKeyDown={(e) => {
                handledPointerDownRef.current = false;
                props.onKeyDown?.(e);
              }}
              onBlur={(e) => {
                handledPointerDownRef.current = false;
                props.onBlur?.(e);
              }}
            />
          )}
          className={cn(
            'waygate-touch-target group inline-flex w-full items-center justify-between gap-2 rounded-md border bg-input text-left text-fg',
            'transition-[border-color,background-color,box-shadow] duration-150 ease-out',
            'focus:outline-none focus-visible:outline-none',
            'disabled:cursor-not-allowed disabled:opacity-50',
            'data-[placeholder]:text-fg-muted',
            size === 'sm'
              ? 'h-10 px-2.5 text-[0.875rem] md:h-8 md:text-[0.75rem]'
              : 'h-11 px-3 text-[1rem] md:h-9 md:text-[0.875rem]',
            isInvalid
              ? 'border-crit hover:border-crit focus:border-crit focus:ring-1 focus:ring-crit/35 data-[popup-open]:border-crit data-[popup-open]:ring-1 data-[popup-open]:ring-crit/35'
              : 'border-line-control hover:border-line-control-hover focus:border-focus-ring focus:ring-1 focus:ring-focus-ring/35 data-[popup-open]:border-focus-ring data-[popup-open]:ring-1 data-[popup-open]:ring-focus-ring/35',
            className,
          )}
        >
          <BaseSelect.Value placeholder={placeholder} className="block min-w-0 flex-1 truncate" />
          <Chevron
            size={14}
            className="shrink-0 text-fg-secondary transition-transform duration-150 ease-out group-data-[popup-open]:rotate-180"
          />
        </BaseSelect.Trigger>

        {open || (!isJsdom && portalMounted) ? (
          <BaseSelect.Portal>
            <BaseSelect.Positioner
              alignItemWithTrigger={false}
              sideOffset={6}
              className="z-[60] data-[closed]:pointer-events-none"
            >
              <BaseSelect.Popup
                className={cn(
                  'z-[60] m-0 max-h-[min(320px,var(--available-height))] min-w-[var(--anchor-width)] origin-top overflow-y-auto p-1.5',
                  'rounded-md border border-line-rim bg-elevated shadow-overlay',
                  'transition-[opacity,transform] duration-150 ease-out data-[starting-style]:-translate-y-1 data-[starting-style]:scale-[0.98] data-[starting-style]:opacity-0 data-[ending-style]:pointer-events-none data-[ending-style]:scale-[0.98] data-[ending-style]:opacity-0',
                  'focus-visible:outline-none focus-visible:shadow-overlay',
                  contentClassName,
                )}
              >
                <BaseSelect.List>
                  {entries.map((entry, idx) =>
                    entry.kind === 'option' ? (
                      <SelectItemRow key={`opt-${entry.option.value}-${idx}`} option={entry.option} />
                    ) : (
                      <BaseSelect.Group key={`grp-${entry.label}-${idx}`} className="py-0.5">
                        {idx > 0 ? <BaseSelect.Separator className="my-1 h-px bg-line-hairline" /> : null}
                        {entry.label ? (
                          <BaseSelect.GroupLabel className="type-header px-2.5 py-1.5 text-fg-muted">
                            {entry.label}
                          </BaseSelect.GroupLabel>
                        ) : null}
                        {entry.options.map((opt, optIdx) => (
                          <SelectItemRow key={`gopt-${opt.value}-${optIdx}`} option={opt} />
                        ))}
                      </BaseSelect.Group>
                    ),
                  )}
                </BaseSelect.List>
              </BaseSelect.Popup>
            </BaseSelect.Positioner>
          </BaseSelect.Portal>
        ) : null}
      </BaseSelect.Root>
    );
  },
);
Select.displayName = 'Select';
