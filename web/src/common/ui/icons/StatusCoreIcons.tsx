import { Ban, CircleCheck, CirclePause, CircleX, GitFork, Hexagon, Info, TriangleAlert } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { getIconA11yProps } from './types';
import type { IconProps } from './types';

function renderStatusIcon(
  IconComponent: LucideIcon,
  { size = 16, strokeWidth = 1.75, title, ...rest }: IconProps,
) {
  const a11y = getIconA11yProps({ ...rest, title });
  return (
    <IconComponent size={size} strokeWidth={strokeWidth} {...a11y} {...rest}>
      {title ? <title>{title}</title> : null}
    </IconComponent>
  );
}

export function StatusOk(props: IconProps) {
  return renderStatusIcon(CircleCheck, props);
}

export function StatusWarn(props: IconProps) {
  return renderStatusIcon(TriangleAlert, props);
}

export function StatusCrit(props: IconProps) {
  return renderStatusIcon(CircleX, props);
}

export function StatusInfo(props: IconProps) {
  return renderStatusIcon(Info, props);
}

export function StatusMuted(props: IconProps) {
  return renderStatusIcon(CirclePause, props);
}

/** Official XTLS Xray-core C4 pinwheel mark (XTLS/Xray-docs-next logo-dark.svg). */
export function CoreXray({ size = 16, title, fill = 'currentColor', stroke = 'none', ...rest }: IconProps) {
  const a11y = getIconA11yProps({ ...rest, title });
  return (
    <svg width={size} height={size} viewBox="0 0 1000 1000" fill={fill} stroke={stroke} {...a11y} {...rest}>
      {title ? <title>{title}</title> : null}
      <polygon points="530,530 900,530 650,650 530,1000" />
      <polygon points="470,530 470,900 350,650 0,530" />
      <polygon points="530,470 530,100 650,350 1000,470" />
      <polygon points="470,470 100,470 350,350 470,0" />
    </svg>
  );
}

export function CoreHaproxy(props: IconProps) {
  return renderStatusIcon(GitFork, props);
}

export function GatewayHex(props: IconProps) {
  return renderStatusIcon(Hexagon, props);
}

export function EgressBlackhole(props: IconProps) {
  return renderStatusIcon(Ban, props);
}
