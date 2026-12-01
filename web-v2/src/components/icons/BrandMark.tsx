import { useId } from 'react';
import { getIconA11yProps } from './types';
import type { IconProps } from './types';

export interface BrandMarkProps extends IconProps {
  variant?: 'gradient' | 'mono';
}

export function BrandMark({ size = 24, variant = 'gradient', className, title, ...rest }: BrandMarkProps) {
  const uid = useId().replace(/:/g, '');
  const archGradId = `wg-arch-${uid}`;
  const wayGradId = `wg-way-${uid}`;
  const a11y = getIconA11yProps({ ...rest, title });

  const archFill = variant === 'gradient' ? `url(#${archGradId})` : 'currentColor';
  const wayFill = variant === 'gradient' ? `url(#${wayGradId})` : 'currentColor';

  return (
    <svg width={size} height={size} viewBox="0 0 32 32" fill="none" className={className} {...a11y} {...rest}>
      {title ? <title>{title}</title> : null}
      {variant === 'gradient' ? (
        <defs>
          <linearGradient id={archGradId} x1="5" y1="4.5" x2="27" y2="27" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#7B61FF" />
            <stop offset="100%" stopColor="#6D4FF2" />
          </linearGradient>
          <linearGradient id={wayGradId} x1="16" y1="11.5" x2="16" y2="27" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#4FD1C5" />
            <stop offset="100%" stopColor="#7B61FF" />
          </linearGradient>
        </defs>
      ) : null}
      {/* Outer portal arch ("gate") */}
      <path d="M5 27V14.5C5 8.15 9.15 4.5 14.7 4.5V9.5C11.8 9.5 10 11.4 10 14.8V27H5Z" fill={archFill} />
      <path d="M27 27V14.5C27 8.15 22.85 4.5 17.3 4.5V9.5C20.2 9.5 22 11.4 22 14.8V27H27Z" fill={archFill} />
      {/* Inner directional transit beam ("way") */}
      <path d="M16 11.8L20.8 27H17.6L16 20.6L14.4 27H11.2L16 11.8Z" fill={wayFill} />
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
        className="font-display text-[1.25rem] leading-none tracking-[-0.02em] text-[#F8FAFC]"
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
        className="font-display text-[1.75rem] leading-none tracking-[-0.02em] text-[#F8FAFC]"
      >
        waygate
      </span>
    </div>
  );
}
