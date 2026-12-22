import type { ProviderCategory, ProviderSource } from '@/api/types';
import { cn } from '@/common/cn';
import { ProviderCloudflareIcon, ProviderDnsFallbackIcon } from '@/common/ui';

export interface ProviderLogoProps {
  kind: string;
  category?: ProviderCategory;
  source?: ProviderSource;
  size?: 'xs' | 'sm' | 'md' | 'lg';
  variant?: 'brand' | 'mono';
  className?: string;
}

const TILE_SIZES = {
  xs: { container: 'size-6 rounded-sm', icon: 14 },
  sm: { container: 'size-8 rounded-md', icon: 18 },
  md: { container: 'size-10 rounded-lg', icon: 22 },
  lg: { container: 'size-12 rounded-lg', icon: 26 },
} as const;

export function ProviderLogo({ kind, size = 'md', variant = 'brand', className }: ProviderLogoProps) {
  const normKind = kind.trim().toLowerCase();
  const dims = TILE_SIZES[size];
  const fallbackColorClass = variant === 'mono' ? 'text-fg-secondary' : 'text-series-violet';

  const icon =
    normKind === 'cloudflare' ? (
      <ProviderCloudflareIcon size={dims.icon} variant={variant} aria-hidden="true" />
    ) : (
      <ProviderDnsFallbackIcon size={dims.icon} className={fallbackColorClass} aria-hidden="true" />
    );

  return (
    <span
      aria-hidden="true"
      data-testid={`provider-logo-${normKind || 'unknown'}`}
      data-provider-logo={normKind || 'unknown'}
      className={cn(
        'inline-flex shrink-0 items-center justify-center border border-line-hairline bg-elevated',
        dims.container,
        className,
      )}
    >
      {icon}
    </span>
  );
}
