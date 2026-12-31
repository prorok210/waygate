import { forwardRef } from 'react';
import type { ButtonHTMLAttributes, ReactNode } from 'react';
import { cn } from '@/common/cn';
import { Button } from './Button';

export interface RowActionsGroupProps {
  children: ReactNode;
  className?: string;
  testId?: string;
}

/**
 * Standardized right-aligned container for desktop table/list row icon actions.
 * Automatically stops click propagation so row actions never trigger parent onRowClick.
 */
export function RowActionsGroup({ children, className, testId }: RowActionsGroupProps) {
  return (
    <div
      data-testid={testId}
      className={cn('flex flex-nowrap items-center justify-end gap-1', className)}
      onClick={(event) => event.stopPropagation()}
    >
      {children}
    </div>
  );
}

export interface RowActionButtonProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children'> {
  icon: ReactNode;
  label: string;
  tone?: 'default' | 'danger' | 'active';
  loading?: boolean;
  testId?: string;
}

/**
 * Standardized compact icon button for desktop table/list row actions.
 * Enforces unified geometry (36px mobile touch target, 28px desktop),
 * variant (`icon-only` vs `danger-ghost` vs `primary`), and accessible label/tooltip.
 */
export const RowActionButton = forwardRef<HTMLButtonElement, RowActionButtonProps>(
  (
    { icon, label, tone = 'default', loading = false, title, className, testId, type = 'button', ...rest },
    ref,
  ) => {
    const variant = tone === 'danger' ? 'danger-ghost' : tone === 'active' ? 'primary' : 'icon-only';
    return (
      <Button
        ref={ref}
        type={type}
        variant={variant}
        size="sm"
        loading={loading}
        aria-label={label}
        title={title ?? label}
        data-testid={testId}
        className={cn('size-9 p-0 md:size-7', className)}
        {...rest}
      >
        {!loading ? icon : null}
      </Button>
    );
  },
);

RowActionButton.displayName = 'RowActionButton';
