import { cn } from '../../lib/cn';

export interface SkeletonProps {
  variant?: 'card' | 'row' | 'chart' | 'text';
  width?: string;
  height?: string;
  className?: string;
}

const VARIANT_DEFAULTS: Record<'card' | 'row' | 'chart' | 'text', string> = {
  card: 'h-36 w-full rounded-[16px]',
  row: 'h-12 w-full rounded-[12px]',
  chart: 'h-64 w-full rounded-[16px]',
  text: 'h-4 w-32 rounded-[8px]',
};

export function Skeleton({ variant = 'text', width, height, className }: SkeletonProps) {
  return (
    <div
      aria-hidden="true"
      className={cn('animate-shimmer bg-[#171721]', VARIANT_DEFAULTS[variant], className)}
      style={{
        width,
        height,
      }}
    />
  );
}
