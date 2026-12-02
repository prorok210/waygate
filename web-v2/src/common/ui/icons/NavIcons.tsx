import {
  Bell,
  Cloud,
  CreditCard,
  FileText,
  Globe,
  LayoutGrid,
  Server,
  Shield,
  ShieldUser,
  SlidersHorizontal,
  Users,
  Waypoints,
  Workflow,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { getIconA11yProps } from './types';
import type { IconProps } from './types';

function renderNavIcon(
  IconComponent: LucideIcon,
  { size = 20, strokeWidth = 1.75, title, ...rest }: IconProps,
) {
  const a11y = getIconA11yProps({ ...rest, title });
  return (
    <IconComponent size={size} strokeWidth={strokeWidth} {...a11y} {...rest}>
      {title ? <title>{title}</title> : null}
    </IconComponent>
  );
}

export function NavOverview(props: IconProps) {
  return renderNavIcon(LayoutGrid, props);
}

export function NavNodes(props: IconProps) {
  return renderNavIcon(Server, props);
}

export function NavChains(props: IconProps) {
  return renderNavIcon(Workflow, props);
}

export function NavGateways(props: IconProps) {
  return renderNavIcon(Waypoints, props);
}

export function NavUsers(props: IconProps) {
  return renderNavIcon(Users, props);
}

export function NavSubs(props: IconProps) {
  return renderNavIcon(CreditCard, props);
}

export function NavAlerts(props: IconProps) {
  return renderNavIcon(Bell, props);
}

export function NavIPLifecycle(props: IconProps) {
  return renderNavIcon(Globe, props);
}

export function NavProviders(props: IconProps) {
  return renderNavIcon(Cloud, props);
}

export function NavAudit(props: IconProps) {
  return renderNavIcon(FileText, props);
}

export function NavSettings(props: IconProps) {
  return renderNavIcon(SlidersHorizontal, props);
}

export function NavAdmins(props: IconProps) {
  return renderNavIcon(Shield, props);
}

export function NavAccount(props: IconProps) {
  return renderNavIcon(ShieldUser, props);
}
