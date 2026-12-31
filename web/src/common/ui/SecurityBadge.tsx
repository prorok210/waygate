import type { ComponentPropsWithoutRef } from 'react';
import { cn } from '@/common/cn';
import { Pill, type PillSize } from './Pill';

export type SecurityModeKind = 'reality' | 'tls' | 'none' | (string & {});

export interface SecurityBadgeProps extends Omit<ComponentPropsWithoutRef<'span'>, 'children'> {
  mode: SecurityModeKind;
  /** Localized display label (defaults to `REALITY` / `TLS 1.3` / `None`). */
  label?: string;
  size?: PillSize;
}

function defaultSecurityLabel(mode: SecurityModeKind): string {
  switch (mode.trim().toLowerCase()) {
    case 'tls':
      return 'TLS 1.3';
    case 'none':
      return 'None';
    case 'reality':
      return 'REALITY';
    default:
      return mode;
  }
}

/**
 * Standardized inbound / transit security mode pill (`REALITY`, `TLS 1.3`, `None`).
 * Highlights `none` in amber warning tone while keeping encrypted modes calm and scannable.
 */
export function SecurityBadge({ mode, label, size = 'sm', className, ...rest }: SecurityBadgeProps) {
  const normalized = mode.trim().toLowerCase();
  const toneClass =
    normalized === 'none'
      ? 'border-transparent bg-warn-tint text-warn'
      : 'border-line-hairline bg-input text-fg';

  return (
    <Pill size={size} className={cn(toneClass, className)} {...rest}>
      {label ?? defaultSecurityLabel(mode)}
    </Pill>
  );
}
