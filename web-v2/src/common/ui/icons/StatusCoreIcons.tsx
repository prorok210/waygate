import {
  Ban,
  CircleCheck,
  CirclePause,
  CircleX,
  GitFork,
  Hexagon,
  Info,
  Sparkle,
  TriangleAlert,
} from 'lucide-react';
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

export function CoreXray({ size = 16, title, fill = 'currentColor', stroke = 'none', ...rest }: IconProps) {
  const a11y = getIconA11yProps({ ...rest, title });
  return (
    <Sparkle size={size} fill={fill} stroke={stroke} {...a11y} {...rest}>
      {title ? <title>{title}</title> : null}
    </Sparkle>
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
