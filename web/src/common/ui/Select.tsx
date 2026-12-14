import { Children, Fragment, forwardRef, isValidElement } from 'react';
import type { ChangeEvent, ChangeEventHandler, ReactElement, ReactNode } from 'react';
import {
  Select as SdkSelect,
  SelectContent,
  SelectGroup,
  SelectGroupLabel,
  SelectItem,
  SelectItemIndicator,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from '@ui-sdk/react/select';
import type { ListData } from '@ui-sdk/react/select';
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

function toSdkListData(entries: readonly ParsedSelectEntry[]): ListData {
  return entries.flatMap<ListData[number]>((entry, idx) => {
    if (entry.kind === 'option') {
      return [
        {
          value: encodeItemValue(entry.option.value),
          label: entry.option.label,
          disabled: entry.option.disabled,
        },
      ];
    }
    const groupItem = {
      type: 'group' as const,
      label: entry.label,
      items: entry.options.map((opt) => ({
        value: encodeItemValue(opt.value),
        label: opt.label,
        disabled: opt.disabled,
      })),
    };
    return idx > 0 ? [{ type: 'separator' as const }, groupItem] : [groupItem];
  });
}

function dedupeIdList(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined;
  const ids = Array.from(new Set(value.split(/\s+/).filter(Boolean)));
  return ids.length > 0 ? ids.join(' ') : undefined;
}

function SelectItemRow({ option }: { option: SelectOption }) {
  return (
    <SelectItem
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
        <span>{option.label}</span>
        {option.description ? (
          <span className="type-meta text-fg-secondary">{option.description}</span>
        ) : null}
      </div>
      <SelectItemIndicator className="absolute top-1/2 right-2.5 inline-flex -translate-y-1/2 items-center text-accent-signal">
        <Check size={14} />
      </SelectItemIndicator>
    </SelectItem>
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

    const sdkItems = toSdkListData(entries);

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

    return (
      <SdkSelect
        name={name}
        items={sdkItems}
        value={encodedValue}
        defaultValue={encodedDefaultValue}
        onValueChange={handleValueChange}
        onOpenChange={onOpenChange ? (nextOpen) => onOpenChange(nextOpen) : undefined}
        placeholder={placeholder}
        disabled={disabled}
        required={required}
      >
        <SelectTrigger
          ref={ref}
          id={id}
          aria-label={resolvedAriaLabel}
          aria-describedby={resolvedAriaDescribedBy}
          aria-invalid={isInvalid || undefined}
          data-value={normalizedValue ?? ''}
          render={(props) => <button {...props} aria-describedby={dedupeIdList(props['aria-describedby'])} />}
          className={cn(
            'group inline-flex w-full items-center justify-between gap-2 rounded-md border bg-input text-left text-fg',
            'transition-[border-color,background-color,box-shadow] duration-150 ease-out',
            'focus:outline-none focus-visible:outline-none',
            'disabled:cursor-not-allowed disabled:opacity-50',
            'data-[placeholder]:text-fg-muted',
            size === 'sm' ? 'h-8 px-2.5 text-[0.75rem]' : 'h-11 px-3 text-[1rem] md:h-9 md:text-[0.875rem]',
            isInvalid
              ? 'border-crit hover:border-crit focus:border-crit focus:ring-1 focus:ring-crit/35 data-[open]:border-crit data-[open]:ring-1 data-[open]:ring-crit/35'
              : 'border-line-control hover:border-line-control-hover focus:border-focus-ring focus:ring-1 focus:ring-focus-ring/35 data-[open]:border-focus-ring data-[open]:ring-1 data-[open]:ring-focus-ring/35',
            className,
          )}
        >
          <span className="min-w-0 flex-1 truncate">
            <SelectValue placeholder={placeholder} />
          </span>
          <Chevron
            size={14}
            className="shrink-0 text-fg-secondary transition-transform duration-150 ease-out group-data-[open]:rotate-180"
          />
        </SelectTrigger>

        <SelectContent
          sideOffset={6}
          className={cn(
            'z-[60] m-0 max-h-[min(320px,var(--available-height))] min-w-[var(--anchor-width)] overflow-y-auto p-1.5',
            'rounded-md border border-line-rim bg-elevated shadow-overlay',
            'focus-visible:outline-none focus-visible:shadow-overlay',
            contentClassName,
          )}
        >
          {entries.map((entry, idx) =>
            entry.kind === 'option' ? (
              <SelectItemRow key={`opt-${entry.option.value}-${idx}`} option={entry.option} />
            ) : (
              <SelectGroup key={`grp-${entry.label}-${idx}`} className="py-0.5">
                {idx > 0 ? <SelectSeparator className="my-1 h-px bg-line-hairline" /> : null}
                {entry.label ? (
                  <SelectGroupLabel className="type-header px-2.5 py-1.5 text-fg-muted">
                    {entry.label}
                  </SelectGroupLabel>
                ) : null}
                {entry.options.map((opt, optIdx) => (
                  <SelectItemRow key={`gopt-${opt.value}-${optIdx}`} option={opt} />
                ))}
              </SelectGroup>
            ),
          )}
        </SelectContent>
      </SdkSelect>
    );
  },
);
Select.displayName = 'Select';
