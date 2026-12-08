import { forwardRef } from 'react';
import type { ButtonHTMLAttributes, MouseEvent, ReactNode } from 'react';
import { Button as PrimitiveButton } from '@ui-sdk/react/button';
import { cn } from '@/common/cn';
import { useReducedMotion } from '@/common/hooks/useReducedMotion';
import { CloseIcon, StatusInfo } from './icons';

export type ButtonVariant =
  'primary' | 'secondary' | 'ghost' | 'danger' | 'danger-outline' | 'danger-ghost' | 'icon-only';

export type ButtonSize = 'sm' | 'md';

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  loading?: boolean;
  leftIcon?: ReactNode;
  rightIcon?: ReactNode;
}

const VARIANT_CLASSES: Record<ButtonVariant, string> = {
  primary: 'waygate-cta-primary border border-white/15 text-btn-primary-text hover:border-white/25',
  secondary:
    'bg-btn-secondary-bg border border-btn-secondary-border text-btn-secondary-text hover:bg-elevated-hover hover:border-line-control-hover',
  ghost:
    'bg-transparent border border-transparent text-btn-ghost-text hover:bg-btn-ghost-hover hover:text-fg',
  danger: 'bg-btn-danger-bg border border-crit/35 text-btn-primary-text hover:bg-btn-danger-hover',
  'danger-outline': 'bg-crit-tint/85 border border-crit/40 text-crit hover:bg-crit/20 hover:border-crit/60',
  'danger-ghost':
    'bg-transparent border border-transparent text-fg-secondary hover:bg-crit-tint hover:text-crit',
  'icon-only':
    'bg-elevated/75 border border-line-hairline text-fg-secondary hover:bg-elevated-hover hover:border-line-rim hover:text-fg',
};

const SIZE_CLASSES: Record<ButtonSize, string> = {
  sm: 'h-8 px-3 text-[0.75rem] font-medium gap-1.5',
  md: 'h-9 px-4 text-[0.8125rem] font-medium gap-2',
};

const ICON_ONLY_SIZE_CLASSES: Record<ButtonSize, string> = {
  sm: 'size-8 p-0',
  md: 'size-9 p-0',
};

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(
  (
    {
      variant = 'secondary',
      size = 'md',
      loading = false,
      disabled,
      leftIcon,
      rightIcon,
      children,
      className,
      type = 'button',
      onClick,
      ...rest
    },
    ref,
  ) => {
    const reducedMotion = useReducedMotion();
    const isIconOnly = variant === 'icon-only';
    const isDisabled = Boolean(disabled || loading);

    return (
      <PrimitiveButton
        ref={ref}
        type={type}
        disabled={isDisabled}
        aria-busy={loading || undefined}
        data-variant={variant}
        onClick={
          onClick
            ? (event) => {
                onClick(event as MouseEvent<HTMLButtonElement>);
              }
            : undefined
        }
        className={cn(
          'waygate-touch-target inline-flex shrink-0 items-center justify-center rounded-md whitespace-nowrap select-none',
          'transition-[transform,opacity,background-color,border-color,color,box-shadow] duration-150 ease-out',
          'active:scale-[0.98] active:brightness-95 disabled:cursor-not-allowed disabled:opacity-45 disabled:active:scale-100 disabled:active:brightness-100',
          VARIANT_CLASSES[variant],
          isIconOnly ? ICON_ONLY_SIZE_CLASSES[size] : SIZE_CLASSES[size],
          className,
        )}
        {...rest}
      >
        {loading ? (
          reducedMotion ? (
            <StatusInfo size={14} className="shrink-0" />
          ) : (
            <span
              aria-hidden="true"
              className="animate-spin-fast inline-block size-3.5 shrink-0 rounded-full border-2 border-current border-t-transparent"
            />
          )
        ) : leftIcon ? (
          <span className="inline-flex shrink-0 items-center">{leftIcon}</span>
        ) : null}
        {children}
        {!loading && rightIcon ? (
          <span className="inline-flex shrink-0 items-center">{rightIcon}</span>
        ) : null}
      </PrimitiveButton>
    );
  },
);

Button.displayName = 'Button';

export interface CloseButtonProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children'> {
  'aria-label'?: string;
}

export const CloseButton = forwardRef<HTMLButtonElement, CloseButtonProps>(
  ({ 'aria-label': ariaLabel = 'Close', className, type = 'button', onClick, ...rest }, ref) => {
    return (
      <PrimitiveButton
        ref={ref}
        type={type}
        aria-label={ariaLabel}
        onClick={
          onClick
            ? (event) => {
                onClick(event as MouseEvent<HTMLButtonElement>);
              }
            : undefined
        }
        className={cn(
          'waygate-touch-target grid size-8 shrink-0 place-items-center rounded-md p-0',
          'border border-line-hairline bg-transparent text-fg-secondary',
          'hover:border-line-rim hover:bg-elevated-hover hover:text-fg',
          'transition-[transform,background-color,border-color,color] duration-150 ease-out',
          'active:scale-[0.96] disabled:cursor-not-allowed disabled:opacity-45 disabled:active:scale-100',
          className,
        )}
        {...rest}
      >
        <CloseIcon size={16} />
      </PrimitiveButton>
    );
  },
);

CloseButton.displayName = 'CloseButton';
