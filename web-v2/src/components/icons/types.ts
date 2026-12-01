import type { SVGAttributes } from 'react';

export interface IconProps extends Omit<SVGAttributes<SVGSVGElement>, 'children'> {
  size?: number;
  title?: string;
}

export function getIconA11yProps(props: Pick<IconProps, 'aria-label' | 'aria-hidden' | 'title'>) {
  const ariaLabel = props['aria-label'] ?? props.title;
  const ariaHidden = props['aria-hidden'] !== undefined ? props['aria-hidden'] : ariaLabel ? undefined : true;

  return {
    'aria-label': ariaLabel,
    'aria-hidden': ariaHidden,
    role: ariaLabel ? ('img' as const) : undefined,
    focusable: false as const,
  };
}
