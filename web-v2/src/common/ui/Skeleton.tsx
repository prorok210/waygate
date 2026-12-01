import { cn } from '@/common/cn';

export interface SkeletonProps {
  variant?: 'card' | 'row' | 'chart' | 'text';
  width?: string;
  height?: string;
  className?: string;
}

const VARIANT_DEFAULTS: Record<'card' | 'row' | 'chart' | 'text', string> = {
  card: 'h-36 w-full rounded-lg',
  row: 'h-12 w-full rounded-md',
  chart: 'h-64 w-full rounded-lg',
  text: 'h-4 w-32 rounded-sm',
};

export function Skeleton({ variant = 'text', width, height, className }: SkeletonProps) {
  return (
    <div
      aria-hidden="true"
      className={cn('animate-shimmer bg-elevated', VARIANT_DEFAULTS[variant], className)}
      style={{
        width,
        height,
      }}
    />
  );
}
