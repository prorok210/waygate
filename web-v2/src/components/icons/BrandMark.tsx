import { useId } from 'react';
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
            <stop offset="0%" stopColor="#5B40DF" />
            <stop offset="100%" stopColor="#7B61FF" />
          </linearGradient>
          <linearGradient id={w2GradId} x1="7.6" y1="24.5" x2="18.3" y2="7.5" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#A78BFA" />
            <stop offset="100%" stopColor="#7B61FF" />
          </linearGradient>
          <linearGradient id={w3GradId} x1="13.7" y1="7.5" x2="24.4" y2="24.5" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#6D4FF2" />
            <stop offset="100%" stopColor="#4F35C8" />
          </linearGradient>
          <linearGradient id={w4GradId} x1="19.8" y1="24.5" x2="29" y2="7.5" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#4FD1C5" />
            <stop offset="100%" stopColor="#7B61FF" />
          </linearGradient>
        </defs>
      ) : null}
      {/* Facet 1: left outer descending ribbon */}
      <path
        d="M3 7.5L7.6 7.5L12.2 24.5L7.6 24.5Z"
        fill={isGrad ? `url(#${w1GradId})` : 'currentColor'}
        fillOpacity={isGrad ? undefined : 0.72}
      />
      {/* Facet 2b: center-right descending back fold */}
      <path
        d="M13.7 7.5L18.3 7.5L24.4 24.5L19.8 24.5Z"
        fill={isGrad ? `url(#${w3GradId})` : 'currentColor'}
        fillOpacity={isGrad ? undefined : 0.76}
      />
      {/* Facet 2a: center-left ascending front fold */}
      <path d="M7.6 24.5L12.2 24.5L18.3 7.5L13.7 7.5Z" fill={isGrad ? `url(#${w2GradId})` : 'currentColor'} />
      {/* Facet 3: right outer ascending transit leg */}
      <path d="M19.8 24.5L24.4 24.5L29 7.5L24.4 7.5Z" fill={isGrad ? `url(#${w4GradId})` : 'currentColor'} />
    </svg>
  );
}

export interface BrandLockupProps {
  markSize?: number;
  variant?: 'gradient' | 'mono';
  className?: string;
}

export function BrandLockupHorizontal({
  markSize = 24,
  variant = 'gradient',
  className = '',
}: BrandLockupProps) {
  return (
    <span className={`inline-flex items-center gap-2.5 ${className}`}>
      <span className="inline-grid size-8 place-items-center rounded-[10px] border border-white/10 bg-[#171721]">
        <BrandMark size={markSize} variant={variant} />
      </span>
      <span
        translate="no"
        className="font-display text-[1.25rem] font-bold leading-none tracking-[-0.03em] text-[#F8FAFC]"
      >
        waygate
      </span>
    </span>
  );
}

export function BrandLockupStacked({
  markSize = 56,
  variant = 'gradient',
  className = '',
}: BrandLockupProps) {
  return (
    <div className={`flex flex-col items-center gap-3 ${className}`}>
      <span className="inline-grid size-20 place-items-center rounded-[20px] border border-white/10 bg-[#171721]">
        <BrandMark size={markSize} variant={variant} />
      </span>
      <span
        translate="no"
        className="font-display text-[1.75rem] font-bold leading-none tracking-[-0.03em] text-[#F8FAFC]"
      >
        waygate
      </span>
    </div>
  );
}
