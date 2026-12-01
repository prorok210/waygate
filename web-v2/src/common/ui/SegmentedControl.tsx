import { useRef } from 'react';
import type { KeyboardEvent, ReactNode } from 'react';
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
  const buttonRefs = useRef<Array<HTMLButtonElement | null>>([]);

  const enabledIndices = options
    .map((opt, idx) => (!disabled && !opt.disabled ? idx : -1))
    .filter((idx) => idx >= 0);

  const handleKeyDown = (event: KeyboardEvent<HTMLButtonElement>, currentIdx: number) => {
    if (enabledIndices.length <= 1) return;
    const pos = enabledIndices.indexOf(currentIdx);
    if (pos === -1) return;

    let nextIdx: number | null = null;
    if (event.key === 'ArrowRight' || event.key === 'ArrowDown') {
      nextIdx = enabledIndices[(pos + 1) % enabledIndices.length] ?? null;
    } else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') {
      nextIdx = enabledIndices[(pos - 1 + enabledIndices.length) % enabledIndices.length] ?? null;
    } else if (event.key === 'Home') {
      nextIdx = enabledIndices[0] ?? null;
    } else if (event.key === 'End') {
      nextIdx = enabledIndices[enabledIndices.length - 1] ?? null;
    }

    if (nextIdx === null) return;
    event.preventDefault();
    const targetOption = options[nextIdx];
    if (targetOption) {
      onValueChange(targetOption.value);
      buttonRefs.current[nextIdx]?.focus();
    }
  };

  const activeIdx = options.findIndex((opt) => opt.value === value);
  const tabbableIdx = activeIdx >= 0 ? activeIdx : (enabledIndices[0] ?? 0);

  return (
    <div
      role="radiogroup"
      aria-label={ariaLabel}
      className={cn(
        'inline-flex items-center gap-0.5 rounded-full border border-line-hairline bg-input p-0.5',
        className,
      )}
    >
      {options.map((opt, idx) => {
        const selected = opt.value === value;
        const optDisabled = disabled || Boolean(opt.disabled);
        return (
          <button
            key={opt.value}
            ref={(el) => {
              buttonRefs.current[idx] = el;
            }}
            type="button"
            role="radio"
            aria-checked={selected}
            aria-label={opt['aria-label']}
            disabled={optDisabled}
            tabIndex={idx === tabbableIdx ? 0 : -1}
            onClick={() => {
              if (!optDisabled && opt.value !== value) {
                onValueChange(opt.value);
              }
            }}
            onKeyDown={(e) => handleKeyDown(e, idx)}
            className={cn(
              'waygate-touch-target inline-flex items-center justify-center rounded-full border font-medium whitespace-nowrap select-none',
              'transition-[background-color,color,border-color] duration-150 ease-out',
              'disabled:cursor-not-allowed disabled:opacity-45',
              size === 'sm' ? 'h-7 px-2.5 text-[0.75rem]' : 'h-8 px-3 text-[0.8125rem]',
              selected
                ? 'waygate-pill-active border-accent-signal/35 text-fg'
                : 'border-transparent text-fg-secondary hover:text-fg',
            )}
          >
            {opt.label}
          </button>
        );
      })}
    </div>
  );
}
