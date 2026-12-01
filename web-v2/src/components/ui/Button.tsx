import { forwardRef } from 'react';
import type { ButtonHTMLAttributes, ReactNode } from 'react';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import { cn } from '../../lib/cn';
import { CloseIcon, StatusInfo } from '../icons';

export type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'danger-outline' | 'icon-only';

export type ButtonSize = 'sm' | 'md';

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  loading?: boolean;
  leftIcon?: ReactNode;
  rightIcon?: ReactNode;
}

const VARIANT_CLASSES: Record<ButtonVariant, string> = {
  primary: 'waygate-cta-primary border border-white/20 text-white hover:border-white/30',
  secondary: 'bg-[#171721] border border-[#626780] text-[#F8FAFC] hover:bg-[#1F1F2D] hover:border-[#8388A6]',
  ghost:
    'bg-transparent border border-transparent text-[#A0A4B8] hover:bg-[rgba(123,97,255,0.14)] hover:text-[#F8FAFC]',
  danger: 'bg-[#B91C1C] border border-[#F87171]/35 text-white hover:bg-[#991B1B]',
  'danger-outline': 'bg-[#311B22] border border-[#F87171] text-[#F87171] hover:bg-[#3D212A]',
  'icon-only': 'bg-[#171721] border border-white/12 text-[#F8FAFC] hover:bg-[#222232] hover:border-[#9D86FF]',
};

const SIZE_CLASSES: Record<ButtonSize, string> = {
  sm: 'h-8 px-3 text-[0.75rem] font-medium gap-1.5',
  md: 'h-10 px-[18px] text-[0.8125rem] font-medium gap-2',
};

const ICON_ONLY_SIZE_CLASSES: Record<ButtonSize, string> = {
  sm: 'size-8 p-0',
  md: 'size-10 p-0',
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
      ...rest
    },
    ref,
  ) => {
    const reducedMotion = useReducedMotion();
    const isIconOnly = variant === 'icon-only';
    const isDisabled = Boolean(disabled || loading);

    return (
      <button
        ref={ref}
        type={type}
        disabled={isDisabled}
        aria-busy={loading || undefined}
        className={cn(
          'waygate-touch-target inline-flex shrink-0 items-center justify-center rounded-full whitespace-nowrap select-none',
          'transition-[transform,opacity,background-color,border-color,box-shadow] duration-150 ease-out',
          'disabled:opacity-45 disabled:cursor-not-allowed',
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
      </button>
    );
  },
);

Button.displayName = 'Button';

export interface CloseButtonProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children'> {
  'aria-label'?: string;
}

export const CloseButton = forwardRef<HTMLButtonElement, CloseButtonProps>(
  ({ 'aria-label': ariaLabel = 'Close', className, type = 'button', ...rest }, ref) => {
    return (
      <button
        ref={ref}
        type={type}
        aria-label={ariaLabel}
        className={cn(
          'waygate-touch-target grid size-8 shrink-0 place-items-center rounded-full p-0',
          'border border-white/12 bg-[#171721] text-[#F8FAFC]',
          'hover:border-[#9D86FF] hover:bg-[#222232]',
          'transition-[background-color,border-color] duration-150 ease-out',
          'disabled:cursor-not-allowed disabled:opacity-45',
          className,
        )}
        {...rest}
      >
        <CloseIcon size={16} />
      </button>
    );
  },
);

CloseButton.displayName = 'CloseButton';
