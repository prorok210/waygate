import { useMemo, useState } from 'react';
import { Combobox as BaseCombobox } from '@base-ui/react/combobox';
import { cn } from '@/common/cn';
import { Check, Chevron, CloseIcon } from './icons';

export interface ComboboxOption {
  value: string;
  label: string;
  description?: string;
  keywords?: string;
  disabled?: boolean;
}

export interface ComboboxProps {
  id?: string;
  name?: string;
  value?: string;
  selectedLabel?: string;
  onValueChange?: (value: string) => void;
  onOpenChange?: (open: boolean) => void;
  options: readonly ComboboxOption[];
  placeholder?: string;
  emptyText?: string;
  clearLabel?: string;
  toggleLabel?: string;
  ariaLabel?: string;
  'aria-label'?: string;
  hasError?: boolean;
  disabled?: boolean;
  required?: boolean;
  className?: string;
  contentClassName?: string;
}

export function Combobox({
  id,
  name,
  value = '',
  selectedLabel,
  onValueChange,
  onOpenChange,
  options,
  placeholder,
  emptyText = 'No matches found.',
  clearLabel = 'Clear selection',
  toggleLabel = 'Toggle options',
  ariaLabel,
  'aria-label': ariaLabelAttr,
  hasError = false,
  disabled = false,
  required = false,
  className,
  contentClassName,
}: ComboboxProps) {
  const normalizedValue = value.trim() || null;
  const selectedOption = useMemo(
    () => (normalizedValue ? (options.find((opt) => opt.value === normalizedValue) ?? null) : null),
    [normalizedValue, options],
  );
  const [query, setQuery] = useState('');
  const [isTyping, setIsTyping] = useState(false);
  const [open, setOpen] = useState(false);

  const visibleOptions = useMemo(() => {
    const trimmed = query.trim().toLowerCase();
    if (!isTyping || !trimmed) {
      return options;
    }
    return options.filter((opt) => {
      const haystack = [opt.label, opt.description ?? '', opt.keywords ?? '', opt.value]
        .join(' ')
        .toLowerCase();
      return haystack.includes(trimmed);
    });
  }, [isTyping, options, query]);

  const visibleValues = useMemo(() => visibleOptions.map((opt) => opt.value), [visibleOptions]);
  const resolvedAriaLabel = ariaLabel ?? ariaLabelAttr;

  return (
    <BaseCombobox.Root<string>
      name={name}
      items={visibleValues}
      value={normalizedValue}
      open={open}
      onValueChange={(next) => {
        setIsTyping(false);
        onValueChange?.(next ?? '');
      }}
      onInputValueChange={(nextQuery, details) => {
        setQuery(nextQuery);
        if (details.reason === 'input-change') {
          setIsTyping(true);
        } else {
          setIsTyping(false);
        }
      }}
      onOpenChange={(nextOpen) => {
        setOpen(nextOpen);
        if (!nextOpen) {
          setIsTyping(false);
        }
        onOpenChange?.(nextOpen);
      }}
      itemToStringLabel={(val) =>
        options.find((opt) => opt.value === val)?.label ??
        (val === normalizedValue && selectedLabel ? selectedLabel : val)
      }
      filter={null}
      autoHighlight
      disabled={disabled}
      required={required}
    >
      <div
        className={cn(
          'group relative flex h-11 w-full items-center rounded-md border bg-input text-fg transition-[border-color,background-color,box-shadow] duration-150 ease-out md:h-9',
          disabled && 'cursor-not-allowed opacity-50',
          hasError
            ? 'border-crit hover:border-crit focus-within:border-crit focus-within:ring-1 focus-within:ring-crit/35'
            : 'border-line-control hover:border-line-control-hover focus-within:border-focus-ring focus-within:ring-1 focus-within:ring-focus-ring/35',
          className,
        )}
      >
        <BaseCombobox.Input
          id={id}
          aria-label={resolvedAriaLabel}
          placeholder={placeholder}
          className="waygate-input-inner h-full min-w-0 flex-1 bg-transparent pr-14 pl-3 text-[1rem] text-fg placeholder:text-fg-muted focus:outline-none focus-visible:outline-none md:text-[0.875rem]"
        />
        <div className="absolute right-1.5 flex items-center gap-0.5">
          {selectedOption || (normalizedValue && selectedLabel) || query.trim().length > 0 ? (
            <BaseCombobox.Clear
              aria-label={clearLabel}
              className="inline-flex size-6 items-center justify-center rounded-sm text-fg-muted transition-colors hover:bg-elevated hover:text-fg focus-visible:outline-2 focus-visible:outline-focus-ring"
            >
              <CloseIcon size={13} />
            </BaseCombobox.Clear>
          ) : null}
          <BaseCombobox.Trigger
            aria-label={toggleLabel}
            className="inline-flex size-6 items-center justify-center rounded-sm text-fg-secondary transition-colors hover:bg-elevated hover:text-fg focus-visible:outline-2 focus-visible:outline-focus-ring"
          >
            <Chevron
              size={14}
              className="transition-transform duration-150 ease-out group-has-[[data-popup-open]]:rotate-180"
            />
          </BaseCombobox.Trigger>
        </div>
      </div>

      {open ? (
        <BaseCombobox.Portal>
          <BaseCombobox.Positioner sideOffset={6} className="z-[60]">
            <BaseCombobox.Popup
              className={cn(
                'z-[60] m-0 max-h-[min(320px,var(--available-height))] min-w-[var(--anchor-width)] overflow-y-auto p-1.5',
                'rounded-md border border-line-rim bg-elevated shadow-overlay',
                'focus-visible:outline-none focus-visible:shadow-overlay',
                contentClassName,
              )}
            >
              <BaseCombobox.List>
                {visibleOptions.map((option) => (
                  <BaseCombobox.Item
                    key={option.value}
                    value={option.value}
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
                    <BaseCombobox.ItemIndicator className="absolute top-1/2 right-2.5 inline-flex -translate-y-1/2 items-center text-accent-signal">
                      <Check size={14} />
                    </BaseCombobox.ItemIndicator>
                  </BaseCombobox.Item>
                ))}
              </BaseCombobox.List>
              <BaseCombobox.Empty className="type-meta px-2.5 py-2 text-fg-muted">
                {emptyText}
              </BaseCombobox.Empty>
            </BaseCombobox.Popup>
          </BaseCombobox.Positioner>
        </BaseCombobox.Portal>
      ) : null}
    </BaseCombobox.Root>
  );
}
