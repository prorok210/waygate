import { forwardRef } from 'react';
import type { ButtonHTMLAttributes, MouseEvent, ReactNode } from 'react';
import { Button as BaseButton } from '@base-ui/react/button';
import { cn } from '@/common/cn';
import { useOverlayLabels } from '@/common/overlayLabels';
import { useReducedMotion } from '@/common/hooks/useReducedMotion';
import { type ButtonSize, type ButtonVariant, getButtonClassName } from './buttonStyles';
import { CloseIcon } from './icons/ActionIcons';
import { StatusInfo } from './icons/StatusCoreIcons';

export type { ButtonSize, ButtonVariant };

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  loading?: boolean;
  leftIcon?: ReactNode;
  rightIcon?: ReactNode;
}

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
    const isDisabled = Boolean(disabled || loading);

    return (
      <BaseButton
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
        className={getButtonClassName(variant, size, className)}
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
      </BaseButton>
    );
  },
);

Button.displayName = 'Button';

export interface CloseButtonProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children'> {
  'aria-label'?: string;
}

export const CloseButton = forwardRef<HTMLButtonElement, CloseButtonProps>(
  ({ 'aria-label': ariaLabel, className, type = 'button', onClick, ...rest }, ref) => {
    const overlayLabels = useOverlayLabels();
    return (
      <BaseButton
        ref={ref}
        type={type}
        aria-label={ariaLabel ?? overlayLabels.close}
        onClick={
          onClick
            ? (event) => {
                onClick(event as MouseEvent<HTMLButtonElement>);
              }
            : undefined
        }
        className={cn(
          'waygate-touch-target grid size-9 shrink-0 place-items-center rounded-md p-0 md:size-8',
          'border border-line-hairline bg-transparent text-fg-secondary',
          'hover:border-line-rim hover:bg-elevated-hover hover:text-fg',
          'transition-[transform,background-color,border-color,color] duration-150 ease-out',
          'active:scale-[0.96] disabled:cursor-not-allowed disabled:opacity-45 disabled:active:scale-100',
          className,
        )}
        {...rest}
      >
        <CloseIcon size={16} />
      </BaseButton>
    );
  },
);

CloseButton.displayName = 'CloseButton';
