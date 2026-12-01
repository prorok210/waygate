import { forwardRef } from 'react';
import type { InputHTMLAttributes, ReactNode, SelectHTMLAttributes, TextareaHTMLAttributes } from 'react';
import { cn } from '../../lib/cn';
import { StatusCrit } from '../icons';

export interface FormFieldProps {
  id: string;
  label: string;
  required?: boolean;
  optional?: boolean;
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
  helperText,
  error,
  children,
  className,
}: FormFieldProps) {
  const helperId = helperText ? `${id}-helper` : undefined;
  const errorId = error ? `${id}-error` : undefined;

  return (
    <div className={cn('flex flex-col gap-1.5', className)} data-invalid={error ? 'true' : undefined}>
      <div className="flex items-center justify-between gap-2">
        <label htmlFor={id} className="type-table text-[#F8FAFC]">
          {label}
          {required ? (
            <span className="ml-1 text-[#F87171]" aria-hidden="true">
              *
            </span>
          ) : null}
        </label>
        {!required && optional ? <span className="type-meta text-[#8B8FA3]">Optional</span> : null}
      </div>

      {children}

      {error ? (
        <p id={errorId} className="type-meta flex items-center gap-1.5 text-[#F87171]" role="alert">
          <StatusCrit size={14} className="shrink-0" />
          <span>{error}</span>
        </p>
      ) : helperText ? (
        <p id={helperId} className="type-meta text-[#A0A4B8]">
          {helperText}
        </p>
      ) : null}
    </div>
  );
}

const CONTROL_BASE_CLASSES =
  'w-full rounded-[12px] border bg-[#0D0D14] px-3 text-[#F8FAFC] placeholder:text-[#8B8FA3] transition-[border-color,background-color] duration-150 ease-out hover:border-[#8388A6] focus-visible:outline-2 focus-visible:outline-[#9D86FF] focus-visible:outline-offset-0 disabled:cursor-not-allowed disabled:opacity-50';

export interface TextInputProps extends InputHTMLAttributes<HTMLInputElement> {
  hasError?: boolean;
  monospace?: boolean;
}

export const TextInput = forwardRef<HTMLInputElement, TextInputProps>(
  ({ hasError = false, monospace = false, className, ...rest }, ref) => {
    return (
      <input
        ref={ref}
        aria-invalid={hasError || undefined}
        className={cn(
          CONTROL_BASE_CLASSES,
          'h-11 md:h-10 text-[1rem] md:text-[0.875rem]',
          monospace ? 'mono' : 'font-sans',
          hasError ? 'border-[#F87171] hover:border-[#F87171]' : 'border-[#626780]',
          className,
        )}
        {...rest}
      />
    );
  },
);
TextInput.displayName = 'TextInput';

export interface SelectProps extends SelectHTMLAttributes<HTMLSelectElement> {
  hasError?: boolean;
}

export const Select = forwardRef<HTMLSelectElement, SelectProps>(
  ({ hasError = false, className, children, ...rest }, ref) => {
    return (
      <select
        ref={ref}
        aria-invalid={hasError || undefined}
        className={cn(
          CONTROL_BASE_CLASSES,
          'h-11 md:h-10 text-[1rem] md:text-[0.875rem]',
          hasError ? 'border-[#F87171] hover:border-[#F87171]' : 'border-[#626780]',
          className,
        )}
        {...rest}
      >
        {children}
      </select>
    );
  },
);
Select.displayName = 'Select';

export interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  hasError?: boolean;
  monospace?: boolean;
}

export const Textarea = forwardRef<HTMLTextAreaElement, TextareaProps>(
  ({ hasError = false, monospace = false, className, rows = 4, ...rest }, ref) => {
    return (
      <textarea
        ref={ref}
        rows={rows}
        aria-invalid={hasError || undefined}
        className={cn(
          CONTROL_BASE_CLASSES,
          'min-h-[96px] py-2.5 text-[1rem] md:text-[0.875rem]',
          monospace ? 'mono' : 'font-sans',
          hasError ? 'border-[#F87171] hover:border-[#F87171]' : 'border-[#626780]',
          className,
        )}
        {...rest}
      />
    );
  },
);
Textarea.displayName = 'Textarea';
