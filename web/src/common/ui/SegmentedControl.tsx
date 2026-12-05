import { useRef } from 'react';
import type { KeyboardEvent, ReactNode } from 'react';
import {
  SegmentedControl as SdkSegmentedControl,
  SegmentedControlItem,
} from '@ui-sdk/react/segmented-control';
import { cn } from '@/common/cn';

export interface SegmentedOption<T extends string = string> {
  value: T;
  label: ReactNode;
  disabled?: boolean;
  'aria-label'?: string;
}

export interface SegmentedControlProps<T extends string = string> {
  value: T;
  onValueChange: (value: T) => void;
  options: readonly SegmentedOption<T>[];
  'aria-label': string;
  size?: 'sm' | 'md';
  disabled?: boolean;
  className?: string;
}

export function SegmentedControl<T extends string = string>({
  value,
  onValueChange,
  options,
  'aria-label': ariaLabel,
  size = 'sm',
  disabled = false,
  className,
}: SegmentedControlProps<T>) {
  const itemRefs = useRef<Array<HTMLButtonElement | null>>([]);

  const enabledIndices = options
    .map((opt, idx) => (!disabled && !opt.disabled ? idx : -1))
    .filter((idx) => idx >= 0);

  const handleBoundaryKeyDown = (event: KeyboardEvent<HTMLButtonElement>) => {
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
    <SdkSegmentedControl
      value={value}
      onValueChange={(next) => {
        if (next !== null && next !== value) {
          onValueChange(next as T);
        }
      }}
      disabled={disabled}
      loop
      aria-label={ariaLabel}
      className={cn(
        'inline-flex items-center gap-0.5 rounded-full border border-line-hairline bg-input p-0.5',
        className,
      )}
    >
      {options.map((opt, idx) => (
        <SegmentedControlItem
          key={opt.value}
          ref={(el) => {
            itemRefs.current[idx] = el;
          }}
          value={opt.value}
          disabled={opt.disabled}
          aria-label={opt['aria-label']}
          onKeyDown={handleBoundaryKeyDown}
          className={cn(
            'waygate-touch-target waygate-pill inline-flex items-center justify-center rounded-full border font-medium whitespace-nowrap select-none',
            'transition-[background-color,color,border-color] duration-150 ease-out',
            'disabled:cursor-not-allowed disabled:opacity-45 data-[disabled]:cursor-not-allowed data-[disabled]:opacity-45',
            size === 'sm' ? 'h-7 px-2.5 text-[0.75rem]' : 'h-8 px-3 text-[0.8125rem]',
            'leading-none',
            'border-transparent text-fg-secondary hover:text-fg',
            'data-[checked]:waygate-pill-active data-[checked]:border-accent-signal/35 data-[checked]:text-fg',
          )}
        >
          {typeof opt.label === 'string' ? (
            <span className="waygate-pill-label">{opt.label}</span>
          ) : (
            opt.label
          )}
        </SegmentedControlItem>
      ))}
    </SdkSegmentedControl>
  );
}
