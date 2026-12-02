import { Children, Fragment, forwardRef, isValidElement } from 'react';
import type { ChangeEvent, ChangeEventHandler, ReactElement, ReactNode } from 'react';
import { Select as RadixSelect } from 'radix-ui';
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

function SelectItemRow({ option }: { option: SelectOption }) {
  return (
    <RadixSelect.Item
      value={encodeItemValue(option.value)}
      disabled={option.disabled}
      data-option-value={option.value}
      className={cn(
        'waygate-touch-target relative flex cursor-pointer items-start gap-2 rounded-sm py-2 pr-8 pl-2.5 text-[0.8125rem] font-medium text-fg select-none',
        'transition-[background-color,color] duration-150 ease-out',
        'outline-none data-[highlighted]:bg-elevated-hover data-[highlighted]:outline-2 data-[highlighted]:outline-offset-[-2px] data-[highlighted]:outline-focus-ring',
        'data-[state=checked]:bg-accent-tint/60 data-[state=checked]:text-fg',
        'data-[disabled]:pointer-events-none data-[disabled]:opacity-45',
      )}
    >
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <RadixSelect.ItemText>{option.label}</RadixSelect.ItemText>
        {option.description ? (
          <span className="type-meta text-fg-secondary">{option.description}</span>
        ) : null}
      </div>
      <RadixSelect.ItemIndicator className="absolute top-1/2 right-2.5 inline-flex -translate-y-1/2 items-center text-accent-signal">
        <Check size={14} />
      </RadixSelect.ItemIndicator>
    </RadixSelect.Item>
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

    const encodedValue =
      normalizedValue === undefined
        ? undefined
        : normalizedValue === ''
          ? hasEmptyOption
            ? EMPTY_VALUE_SENTINEL
            : ''
          : normalizedValue;

    const encodedDefaultValue =
      defaultValue === undefined
        ? undefined
        : defaultValue === ''
          ? hasEmptyOption
            ? EMPTY_VALUE_SENTINEL
            : ''
          : defaultValue;

    const resolvedAriaLabel = ariaLabel ?? ariaLabelAttr;
    const resolvedAriaDescribedBy = ariaDescribedBy ?? ariaDescribedByAttr;
    const isInvalid =
      hasError || ariaInvalid === true || ariaInvalidAttr === true || ariaInvalidAttr === 'true';

    const handleValueChange = (rawNext: string) => {
      const decoded = decodeItemValue(rawNext);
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

    return (
      <RadixSelect.Root
        name={name}
        value={encodedValue}
        defaultValue={encodedDefaultValue}
        onValueChange={handleValueChange}
        disabled={disabled}
        required={required}
      >
        <RadixSelect.Trigger
          ref={ref}
          id={id}
          aria-label={resolvedAriaLabel}
          aria-describedby={resolvedAriaDescribedBy}
          aria-invalid={isInvalid || undefined}
          data-value={normalizedValue ?? ''}
          className={cn(
            'group inline-flex w-full items-center justify-between gap-2 rounded-md border bg-input text-left text-fg',
            'transition-[border-color,background-color] duration-150 ease-out',
            'hover:border-line-control-hover data-[state=open]:border-focus-ring',
            'focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-focus-ring',
            'disabled:cursor-not-allowed disabled:opacity-50',
            'data-[placeholder]:text-fg-muted',
            size === 'sm'
              ? 'h-9 px-2.5 text-[0.8125rem]'
              : 'h-11 px-3 text-[1rem] md:h-10 md:text-[0.875rem]',
            isInvalid ? 'border-crit hover:border-crit' : 'border-line-control',
            className,
          )}
        >
          <span className="min-w-0 flex-1 truncate">
            <RadixSelect.Value placeholder={placeholder} />
          </span>
          <RadixSelect.Icon asChild>
            <Chevron
              size={14}
              className="shrink-0 text-fg-secondary transition-transform duration-150 ease-out group-data-[state=open]:rotate-180"
            />
          </RadixSelect.Icon>
        </RadixSelect.Trigger>

        <RadixSelect.Portal>
          <RadixSelect.Content
            position="popper"
            sideOffset={6}
            className={cn(
              'z-[60] max-h-[min(320px,var(--radix-select-content-available-height))] min-w-[var(--radix-select-trigger-width)] overflow-hidden',
              'rounded-md border border-line-rim bg-elevated shadow-overlay',
              'focus-visible:outline-none',
              contentClassName,
            )}
          >
            <RadixSelect.ScrollUpButton className="flex h-6 cursor-default items-center justify-center bg-elevated text-fg-secondary">
              <Chevron direction="up" size={14} />
            </RadixSelect.ScrollUpButton>

            <RadixSelect.Viewport className="max-h-[300px] overflow-y-auto p-1.5">
              {entries.map((entry, idx) =>
                entry.kind === 'option' ? (
                  <SelectItemRow key={`opt-${entry.option.value}-${idx}`} option={entry.option} />
                ) : (
                  <RadixSelect.Group key={`grp-${entry.label}-${idx}`} className="py-0.5">
                    {idx > 0 ? <RadixSelect.Separator className="my-1 h-px bg-line-hairline" /> : null}
                    {entry.label ? (
                      <RadixSelect.Label className="type-header px-2.5 py-1.5 text-fg-muted">
                        {entry.label}
                      </RadixSelect.Label>
                    ) : null}
                    {entry.options.map((opt, optIdx) => (
                      <SelectItemRow key={`gopt-${opt.value}-${optIdx}`} option={opt} />
                    ))}
                  </RadixSelect.Group>
                ),
              )}
            </RadixSelect.Viewport>

            <RadixSelect.ScrollDownButton className="flex h-6 cursor-default items-center justify-center bg-elevated text-fg-secondary">
              <Chevron direction="down" size={14} />
            </RadixSelect.ScrollDownButton>
          </RadixSelect.Content>
        </RadixSelect.Portal>
      </RadixSelect.Root>
    );
  },
);
Select.displayName = 'Select';
