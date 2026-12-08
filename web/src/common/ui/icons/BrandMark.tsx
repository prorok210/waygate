import { useId } from 'react';
import { cn } from '@/common/cn';
import { getIconA11yProps } from './types';
import type { IconProps } from './types';

export interface BrandMarkProps extends IconProps {
  variant?: 'gradient' | 'mono';
}

export function BrandMark({ size = 24, variant = 'gradient', className, title, ...rest }: BrandMarkProps) {
  const uid = useId().replace(/:/g, '');
  const w1GradId = `wg-w1-${uid}`;
  const w2GradId = `wg-w2-${uid}`;
  const w3GradId = `wg-w3-${uid}`;
  const w4GradId = `wg-w4-${uid}`;
  const a11y = getIconA11yProps({ ...rest, title });

  const isGrad = variant === 'gradient';

  return (
    <svg width={size} height={size} viewBox="0 0 32 32" fill="none" className={className} {...a11y} {...rest}>
      {title ? <title>{title}</title> : null}
      {isGrad ? (
        <defs>
          <linearGradient id={w1GradId} x1="3" y1="7.5" x2="12.2" y2="24.5" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="var(--brand-facet-1-start)" />
            <stop offset="100%" stopColor="var(--brand-facet-1-end)" />
          </linearGradient>
          <linearGradient id={w2GradId} x1="7.6" y1="24.5" x2="18.3" y2="7.5" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="var(--brand-facet-2-start)" />
            <stop offset="100%" stopColor="var(--brand-facet-2-end)" />
          </linearGradient>
          <linearGradient id={w3GradId} x1="13.7" y1="7.5" x2="24.4" y2="24.5" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="var(--brand-facet-3-start)" />
            <stop offset="100%" stopColor="var(--brand-facet-3-end)" />
          </linearGradient>
          <linearGradient id={w4GradId} x1="19.8" y1="24.5" x2="29" y2="7.5" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="var(--brand-facet-4-start)" />
            <stop offset="100%" stopColor="var(--brand-facet-4-end)" />
          </linearGradient>
        </defs>
      ) : null}
      <path
        d="M3 7.5L7.6 7.5L12.2 24.5L7.6 24.5Z"
        fill={isGrad ? `url(#${w1GradId})` : 'currentColor'}
        fillOpacity={isGrad ? undefined : 0.72}
      />
      <path
        d="M13.7 7.5L18.3 7.5L24.4 24.5L19.8 24.5Z"
        fill={isGrad ? `url(#${w3GradId})` : 'currentColor'}
        fillOpacity={isGrad ? undefined : 0.76}
      />
      <path d="M7.6 24.5L12.2 24.5L18.3 7.5L13.7 7.5Z" fill={isGrad ? `url(#${w2GradId})` : 'currentColor'} />
      <path d="M19.8 24.5L24.4 24.5L29 7.5L24.4 7.5Z" fill={isGrad ? `url(#${w4GradId})` : 'currentColor'} />
    </svg>
  );
}

export interface BrandLockupProps {
  markSize?: number;
  variant?: 'gradient' | 'mono';
  className?: string;
  wordmarkClassName?: string;
}

export function BrandLockupHorizontal({
  markSize = 24,
  variant = 'gradient',
  className,
  wordmarkClassName,
}: BrandLockupProps) {
  return (
    <span className={cn('inline-flex items-center gap-2.5', className)}>
      <span className="inline-grid size-8 place-items-center rounded-md border border-line-hairline bg-elevated">
        <BrandMark size={markSize} variant={variant} />
      </span>
      <span
        translate="no"
        className={cn(
          'font-display text-[1.25rem] font-bold leading-none tracking-[-0.03em] text-fg',
          wordmarkClassName,
        )}
      >
        waygate
      </span>
    </span>
  );
}

export function BrandLockupStacked({ markSize = 56, variant = 'gradient', className }: BrandLockupProps) {
  return (
    <div className={cn('flex flex-col items-center gap-3', className)}>
      <span className="inline-grid size-20 place-items-center rounded-xl border border-line-hairline bg-elevated">
        <BrandMark size={markSize} variant={variant} />
      </span>
      <span
        translate="no"
        className="font-display text-[1.75rem] font-bold leading-none tracking-[-0.03em] text-fg"
      >
        waygate
      </span>
    </div>
  );
}
