import { forwardRef } from 'react';
import type { InputHTMLAttributes, ReactNode, TextareaHTMLAttributes } from 'react';
import { Field, FieldDescription, FieldLabel } from '@ui-sdk/react/field';
import { Input as SdkInput } from '@ui-sdk/react/input';
import { Textarea as SdkTextarea } from '@ui-sdk/react/textarea';
import { cn } from '@/common/cn';
import { Select } from './Select';
import type { SelectProps } from './Select';
import { StatusCrit } from './icons';

export interface FormFieldProps {
  id: string;
  label: string;
  required?: boolean;
  optional?: boolean;
  optionalLabel?: string;
  helperText?: string;
  error?: string;
  children: ReactNode;
  className?: string;
}

export function FormField({
  id,
  label,
  required = false,
  optional = false,
  optionalLabel = 'Optional',
  helperText,
  error,
  children,
  className,
}: FormFieldProps) {
  const helperId = helperText ? `${id}-helper` : undefined;
  const errorId = error ? `${id}-error` : undefined;

  return (
    <Field invalid={error ? true : undefined} className={cn('flex flex-col gap-1.5', className)}>
      <div className="flex items-center justify-between gap-2">
        <FieldLabel render={<label htmlFor={id} />} className="type-table text-fg">
          {label}
          {required ? (
            <span className="ml-1 text-crit" aria-hidden="true">
              *
            </span>
          ) : null}
        </FieldLabel>
        {!required && optional ? <span className="type-meta text-fg-muted">{optionalLabel}</span> : null}
      </div>

      {children}

      {error ? (
        <FieldDescription
          render={<p id={errorId} role="alert" />}
          className="type-meta flex items-center gap-1.5 text-crit"
        >
          <StatusCrit size={14} className="shrink-0" />
          <span>{error}</span>
        </FieldDescription>
      ) : helperText ? (
        <FieldDescription render={<p id={helperId} />} className="type-meta text-fg-secondary">
          {helperText}
        </FieldDescription>
      ) : null}
    </Field>
  );
}

const CONTROL_BASE_CLASSES =
  'w-full rounded-md border bg-input px-3 text-fg placeholder:text-fg-muted transition-[border-color,background-color,box-shadow] duration-150 ease-out focus:outline-none focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50';

function toTextValue(value: string | number | readonly string[] | undefined): string | undefined {
  if (value === undefined) return undefined;
  if (Array.isArray(value)) return String(value[0] ?? '');
  return String(value);
}

function dedupeIdList(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined;
  const ids = Array.from(new Set(value.split(/\s+/).filter(Boolean)));
  return ids.length > 0 ? ids.join(' ') : undefined;
}

export interface TextInputProps extends InputHTMLAttributes<HTMLInputElement> {
  hasError?: boolean;
  monospace?: boolean;
}

export const TextInput = forwardRef<HTMLInputElement, TextInputProps>(
  (
    { hasError = false, monospace = false, spellCheck, value, defaultValue, onSelect, className, ...rest },
    ref,
  ) => {
    return (
      <SdkInput
        ref={ref}
        value={toTextValue(value)}
        defaultValue={toTextValue(defaultValue)}
        aria-invalid={hasError || undefined}
        render={(props) => (
          <input
            {...props}
            spellCheck={spellCheck ?? (monospace ? false : undefined)}
            onSelect={onSelect}
            aria-describedby={dedupeIdList(props['aria-describedby'])}
          />
        )}
        className={cn(
          CONTROL_BASE_CLASSES,
          'h-11 text-[1rem] md:h-9 md:text-[0.875rem]',
          monospace ? 'mono' : 'font-sans',
          hasError
            ? 'border-crit hover:border-crit focus:border-crit focus:ring-1 focus:ring-crit/35'
            : 'border-line-control hover:border-line-control-hover focus:border-focus-ring focus:ring-1 focus:ring-focus-ring/35',
          className,
        )}
        {...rest}
      />
    );
  },
);
TextInput.displayName = 'TextInput';

export type FormSelectProps = SelectProps;
export const FormSelect = Select;

export interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  hasError?: boolean;
  monospace?: boolean;
}

export const Textarea = forwardRef<HTMLTextAreaElement, TextareaProps>(
  (
    {
      hasError = false,
      monospace = false,
      spellCheck,
      value,
      defaultValue,
      onSelect,
      onSubmit,
      className,
      rows = 4,
      ...rest
    },
    ref,
  ) => {
    return (
      <SdkTextarea
        ref={ref}
        rows={rows}
        value={toTextValue(value)}
        defaultValue={toTextValue(defaultValue)}
        aria-invalid={hasError || undefined}
        render={(props) => (
          <textarea
            {...props}
            spellCheck={spellCheck ?? (monospace ? false : undefined)}
            onSelect={onSelect}
            onSubmit={onSubmit}
            aria-describedby={dedupeIdList(props['aria-describedby'])}
          />
        )}
        className={cn(
          CONTROL_BASE_CLASSES,
          'min-h-[96px] py-2.5 text-[1rem] md:text-[0.875rem]',
          monospace ? 'mono' : 'font-sans',
          hasError
            ? 'border-crit hover:border-crit focus:border-crit focus:ring-1 focus:ring-crit/35'
            : 'border-line-control hover:border-line-control-hover focus:border-focus-ring focus:ring-1 focus:ring-focus-ring/35',
          className,
        )}
        {...rest}
      />
    );
  },
);
Textarea.displayName = 'Textarea';
