import { useId, useRef } from 'react';
import type { KeyboardEvent, ReactNode } from 'react';
import { Radio } from '@base-ui/react/radio';
import { RadioGroup } from '@base-ui/react/radio-group';
import { cn } from '@/common/cn';
import { PillLabel } from './Pill';

export interface SegmentedOption<T extends string = string> {
  value: T;
  label: ReactNode;
  disabled?: boolean;
  'aria-label'?: string;
}

export type SegmentedControlVariant = 'pill' | 'underline';

export interface SegmentedControlProps<T extends string = string> {
  value: T;
  onValueChange: (value: T) => void;
  options: readonly SegmentedOption<T>[];
  'aria-label': string;
  variant?: SegmentedControlVariant;
  size?: 'sm' | 'md';
  fullWidth?: boolean;
  disabled?: boolean;
  className?: string;
}

export function SegmentedControl<T extends string = string>({
  value,
  onValueChange,
  options,
  'aria-label': ariaLabel,
  variant = 'pill',
  size = 'sm',
  fullWidth = false,
  disabled = false,
  className,
}: SegmentedControlProps<T>) {
  const groupId = useId();
  const itemRefs = useRef<Array<HTMLButtonElement | null>>([]);

  const enabledIndices = options
    .map((opt, idx) => (!disabled && !opt.disabled ? idx : -1))
    .filter((idx) => idx >= 0);

  const handleBoundaryKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    if (enabledIndices.length <= 1) return;
    if (event.key !== 'Home' && event.key !== 'End') return;
    const targetIdx = event.key === 'Home' ? enabledIndices[0] : enabledIndices[enabledIndices.length - 1];
    if (targetIdx === undefined) return;
    const targetOption = options[targetIdx];
    if (!targetOption) return;
    event.preventDefault();
    if (targetOption.value !== value) {
      onValueChange(targetOption.value);
    }
    itemRefs.current[targetIdx]?.focus();
  };

  return (
    <RadioGroup
      value={value}
      onValueChange={(next) => {
        if (next !== null && next !== undefined && next !== value) {
          onValueChange(next as T);
        }
      }}
      disabled={disabled}
      aria-label={ariaLabel}
      className={cn(
        variant === 'underline'
          ? 'inline-flex flex-wrap items-center gap-5'
          : fullWidth
            ? 'grid w-full auto-cols-fr grid-flow-col items-center gap-1 rounded-md border border-line-hairline bg-input p-1'
            : 'inline-flex items-center gap-0.5 rounded-md border border-line-hairline bg-input p-0.5',
        className,
      )}
    >
      {options.map((opt, idx) => (
        <Radio.Root
          key={opt.value}
          render={(props) => (
            <button {...props} type="button" id={`${groupId}-${idx}`} aria-labelledby={undefined} />
          )}
          nativeButton
          ref={(el: HTMLButtonElement | null) => {
            itemRefs.current[idx] = el;
          }}
          value={opt.value}
          disabled={opt.disabled}
          aria-label={opt['aria-label']}
          onKeyDown={handleBoundaryKeyDown}
          className={cn(
            'waygate-touch-target inline-flex items-center justify-center font-medium whitespace-nowrap select-none',
            'transition-[background-color,color,border-color] duration-150 ease-out',
            'disabled:cursor-not-allowed disabled:opacity-45 data-[disabled]:cursor-not-allowed data-[disabled]:opacity-45',
            'leading-none',
            variant === 'underline'
              ? '-mb-px h-10 border-b-2 border-transparent px-1 text-[0.8125rem] text-fg-secondary hover:text-fg data-[checked]:border-accent-signal data-[checked]:text-accent-signal'
              : cn(
                  'waygate-pill rounded-sm border border-transparent text-fg-secondary hover:text-fg',
                  fullWidth && 'w-full',
                  size === 'sm' ? 'h-9 px-2.5 text-[0.75rem] md:h-7' : 'h-9 px-3 text-[0.8125rem] md:h-8',
                  'data-[checked]:waygate-pill-active data-[checked]:border-accent-signal/35 data-[checked]:text-fg',
                ),
          )}
        >
          {typeof opt.label === 'string' ? <PillLabel>{opt.label}</PillLabel> : opt.label}
        </Radio.Root>
      ))}
    </RadioGroup>
  );
}
