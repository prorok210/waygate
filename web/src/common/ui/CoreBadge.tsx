import type { ComponentPropsWithoutRef } from 'react';
import { cn } from '@/common/cn';
import { getCoreColorClass, getCoreDisplayName, getCoreTintClass, type ProxyCoreKind } from './coreTone';
import { CoreHaproxy, CoreSingbox, CoreXray, StatusNeutral } from './icons/StatusCoreIcons';
import { Pill, type PillSize } from './Pill';

export interface CoreIconProps {
  coreType: ProxyCoreKind;
  size?: number;
  colored?: boolean;
  title?: string;
  className?: string;
}

/**
 * Standardized proxy core glyph with canonical brand color token.
 */
export function CoreIcon({ coreType, size = 15, colored = true, title, className }: CoreIconProps) {
  const colorClass = colored ? getCoreColorClass(coreType) : undefined;
  const merged = cn('shrink-0', colorClass, className);
  const ariaHidden = title ? undefined : true;

  if (coreType === 'none' || coreType === '') {
    return <StatusNeutral size={size} className={merged} title={title} aria-hidden={ariaHidden} />;
  }
  if (coreType === 'haproxy') {
    return <CoreHaproxy size={size} className={merged} title={title} aria-hidden={ariaHidden} />;
  }
  if (coreType === 'singbox') {
    return <CoreSingbox size={size} className={merged} title={title} aria-hidden={ariaHidden} />;
  }
  return <CoreXray size={size} className={merged} title={title} aria-hidden={ariaHidden} />;
}

export interface CoreBadgeProps extends Omit<ComponentPropsWithoutRef<'span'>, 'children'> {
  coreType: ProxyCoreKind;
  label?: string;
  size?: PillSize;
}

/**
 * Standardized proxy core pill combining CoreIcon, brand tint, and canonical label.
 */
export function CoreBadge({ coreType, label, size = 'sm', className, ...rest }: CoreBadgeProps) {
  const iconSize = size === 'xs' ? 12 : 14;
  return (
    <Pill
      size={size}
      icon={<CoreIcon coreType={coreType} size={iconSize} colored={false} />}
      className={cn('border-transparent', getCoreTintClass(coreType), className)}
      {...rest}
    >
      {label ?? getCoreDisplayName(coreType)}
    </Pill>
  );
}
