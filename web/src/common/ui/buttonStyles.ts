import { cn } from '@/common/cn';

export type ButtonVariant =
  'primary' | 'secondary' | 'ghost' | 'danger' | 'danger-outline' | 'danger-ghost' | 'icon-only';

export type ButtonSize = 'sm' | 'md';

const VARIANT_CLASSES: Record<ButtonVariant, string> = {
  primary:
    'waygate-cta-primary border border-btn-primary-text/15 text-btn-primary-text hover:border-btn-primary-text/25',
  secondary:
    'bg-btn-secondary-bg border border-btn-secondary-border text-btn-secondary-text hover:bg-elevated-hover hover:border-line-control-hover',
  ghost:
    'bg-transparent border border-transparent text-btn-ghost-text hover:bg-btn-ghost-hover hover:text-fg',
  danger: 'bg-btn-danger-bg border border-crit/35 text-btn-primary-text hover:bg-btn-danger-hover',
  'danger-outline': 'bg-crit-tint/85 border border-crit/40 text-crit hover:bg-crit/20 hover:border-crit/60',
  'danger-ghost': 'bg-transparent border border-transparent text-crit/85 hover:bg-crit-tint hover:text-crit',
  'icon-only':
    'bg-elevated/75 border border-line-hairline text-fg-secondary hover:bg-elevated-hover hover:border-line-rim hover:text-fg',
};

const SIZE_CLASSES: Record<ButtonSize, string> = {
  sm: 'h-9 px-3 text-[0.75rem] font-medium gap-1.5 md:h-8',
  md: 'h-9 px-4 text-[0.8125rem] font-medium gap-2',
};

const ICON_ONLY_SIZE_CLASSES: Record<ButtonSize, string> = {
  sm: 'size-9 p-0 md:size-8',
  md: 'size-9 p-0',
};

export function getButtonClassName(
  variant: ButtonVariant = 'secondary',
  size: ButtonSize = 'md',
  className?: string,
): string {
  const isIconOnly = variant === 'icon-only';
  return cn(
    'waygate-touch-target inline-flex shrink-0 items-center justify-center rounded-md whitespace-nowrap select-none',
    'transition-[transform,opacity,background-color,border-color,color,box-shadow] duration-150 ease-out',
    'active:scale-[0.98] active:brightness-95 disabled:cursor-not-allowed disabled:opacity-45 disabled:active:scale-100 disabled:active:brightness-100',
    VARIANT_CLASSES[variant],
    isIconOnly ? ICON_ONLY_SIZE_CLASSES[size] : SIZE_CLASSES[size],
    className,
  );
}
