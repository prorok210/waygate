import type { ComponentType } from 'react';
import {
  NavAccount,
  NavAdmins,
  NavAlerts,
  NavAudit,
  NavChains,
  NavGateways,
  NavIPLifecycle,
  NavNodes,
  NavOverview,
  NavProviders,
  NavSettings,
  NavUsers,
} from '@/common/ui';
import type { IconProps } from '@/common/ui';
import type { NavIconId } from '../model/navConfig';

function NavCoresIcon({ size = 20, className, title, ...rest }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.5}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden={title ? undefined : true}
      role={title ? 'img' : undefined}
      className={className}
      {...rest}
    >
      {title ? <title>{title}</title> : null}
      <rect x="5" y="5" width="10" height="10" rx="2" />
      <rect x="8" y="8" width="4" height="4" rx="0.75" />
      <path d="M8 2.5V5M12 2.5V5M8 15V17.5M12 15V17.5M2.5 8H5M2.5 12H5M15 8H17.5M15 12H17.5" />
    </svg>
  );
}

const NAV_ICON_MAP: Record<NavIconId, ComponentType<IconProps>> = {
  overview: NavOverview,
  nodes: NavNodes,
  cores: NavCoresIcon,
  gateways: NavGateways,
  providers: NavProviders,
  chains: NavChains,
  users: NavUsers,
  alerts: NavAlerts,
  'ip-lifecycle': NavIPLifecycle,
  audit: NavAudit,
  settings: NavSettings,
  admins: NavAdmins,
  account: NavAccount,
};

export interface NavIconProps extends IconProps {
  id: NavIconId;
}

export function NavIcon({ id, ...props }: NavIconProps) {
  const Component = NAV_ICON_MAP[id];
  return <Component {...props} />;
}
