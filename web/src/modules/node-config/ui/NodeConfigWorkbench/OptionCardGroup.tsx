import { useId, useRef } from 'react';
import type { KeyboardEvent } from 'react';
import { cn } from '@/common/cn';

export interface OptionCardItem<T extends string = string> {
  value: T;
  label: string;
  description: string;
}

export interface OptionCardGroupProps<T extends string = string> {
  value: T;
  onValueChange: (value: T) => void;
  options: readonly OptionCardItem<T>[];
  'aria-label': string;
  columns?: 2 | 3;
  className?: string;
}

export function OptionCardGroup<T extends string = string>({
  value,
  onValueChange,
  options,
  'aria-label': ariaLabel,
  columns = 3,
  className,
}: OptionCardGroupProps<T>) {
  const baseId = useId();
  const itemRefs = useRef<Array<HTMLButtonElement | null>>([]);

  const handleKeyDown = (event: KeyboardEvent<HTMLButtonElement>, idx: number) => {
    const count = options.length;
    if (count <= 1) return;
    let nextIdx: number | null = null;
    if (event.key === 'ArrowRight' || event.key === 'ArrowDown') {
      nextIdx = (idx + 1) % count;
    } else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') {
      nextIdx = (idx - 1 + count) % count;
    } else if (event.key === 'Home') {
      nextIdx = 0;
    } else if (event.key === 'End') {
      nextIdx = count - 1;
    }
    if (nextIdx === null) return;
    event.preventDefault();
    const target = options[nextIdx];
    if (!target) return;
    if (target.value !== value) {
      onValueChange(target.value);
    }
    itemRefs.current[nextIdx]?.focus();
  };

  return (
    <div
      role="radiogroup"
      aria-label={ariaLabel}
      className={cn(
        'grid grid-cols-1 gap-2.5',
        columns === 3 ? 'sm:grid-cols-3' : 'sm:grid-cols-2',
        className,
      )}
    >
      {options.map((opt, idx) => {
        const active = opt.value === value;
        const titleId = `${baseId}-title-${opt.value}`;
        const descId = `${baseId}-desc-${opt.value}`;
        return (
          <button
            key={opt.value}
            ref={(el) => {
              itemRefs.current[idx] = el;
            }}
            type="button"
            role="radio"
            aria-checked={active}
            aria-labelledby={titleId}
            aria-describedby={descId}
            tabIndex={active ? 0 : -1}
            onClick={() => {
              if (!active) onValueChange(opt.value);
            }}
            onKeyDown={(e) => handleKeyDown(e, idx)}
            className={cn(
              'group flex cursor-pointer flex-col gap-1 rounded-md border px-3.5 py-2.5 text-left transition-colors',
              'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring',
              active
                ? 'border-accent-signal/55 bg-teal-tint/45'
                : 'border-line-hairline bg-input/40 hover:border-line-control hover:bg-input/70',
            )}
          >
            <span className="flex items-center gap-2">
              <span
                aria-hidden="true"
                className={cn(
                  'inline-flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-full border transition-colors',
                  active
                    ? 'border-accent-signal bg-accent-signal'
                    : 'border-line-control group-hover:border-fg-secondary',
                )}
              >
                {active ? <span className="h-1.5 w-1.5 rounded-full bg-surface" /> : null}
              </span>
              <span
                id={titleId}
                className={cn(
                  'text-[0.8125rem] font-medium transition-colors',
                  active ? 'text-fg' : 'text-fg-secondary group-hover:text-fg',
                )}
              >
                {opt.label}
              </span>
            </span>
            <span id={descId} className="type-meta pl-5.5 text-fg-secondary">
              {opt.description}
            </span>
          </button>
        );
      })}
    </div>
  );
}
