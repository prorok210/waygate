import type { ComponentPropsWithoutRef, ReactNode } from 'react';
import { cn } from '@/common/cn';
import { getPillLabelClass } from './pillTypography';

export interface PillLabelProps extends Omit<ComponentPropsWithoutRef<'span'>, 'children'> {
  children: string | number;
  truncate?: boolean;
}

/**
 * Wraps chip/badge label text with cap- or ex-trimmed typography classes so mixed-case
 * and lowercase-only labels optically align vertically inside badges and tabs.
 */
export function PillLabel({ children, truncate = false, className, ...rest }: PillLabelProps) {
  const text = String(children);
  return (
    <span className={cn(truncate && 'truncate', getPillLabelClass(text), className)} {...rest}>
      {text}
    </span>
  );
}

export type PillSize = 'xs' | 'sm' | 'md';

const SIZE_CLASSES: Record<PillSize, string> = {
  xs: 'h-5 gap-1 px-1.5 text-[0.6875rem]',
  sm: 'h-5 gap-1.5 px-2 text-[0.75rem]',
  md: 'h-6 gap-1.5 px-2.5 text-[0.75rem]',
};

export interface PillProps extends Omit<ComponentPropsWithoutRef<'span'>, 'children'> {
  size?: PillSize;
  icon?: ReactNode;
  truncate?: boolean;
  children: ReactNode;
}

/**
 * Crisp 6px chip container with soft borderless default, `leading-none`, and optical label trimming.
 */
export function Pill({ size = 'sm', icon, truncate = false, className, children, ...rest }: PillProps) {
  return (
    <span
      className={cn(
        'waygate-pill inline-flex items-center rounded-sm border border-transparent font-medium whitespace-nowrap',
        truncate ? 'min-w-0 max-w-full' : 'shrink-0',
        SIZE_CLASSES[size],
        'leading-none',
        className,
      )}
      {...rest}
    >
      {icon ? (
        <span className="inline-flex shrink-0 items-center justify-center" aria-hidden="true">
          {icon}
        </span>
      ) : null}
      {typeof children === 'string' || typeof children === 'number' ? (
        <PillLabel truncate={truncate}>{children}</PillLabel>
      ) : (
        children
      )}
    </span>
  );
}
