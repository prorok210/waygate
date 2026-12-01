import type { ReactNode } from 'react';
import { getIconA11yProps } from './types';
import type { IconProps } from './types';

function NavSvg({ size = 20, title, children, ...rest }: IconProps & { children: ReactNode }) {
  const a11y = getIconA11yProps({ ...rest, title });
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
      {...a11y}
      {...rest}
    >
      {title ? <title>{title}</title> : null}
      {children}
    </svg>
  );
}

export function NavOverview(props: IconProps) {
  return (
    <NavSvg {...props}>
      <rect x="3" y="3" width="6" height="6" rx="1.5" />
      <rect x="11" y="3" width="6" height="6" rx="1.5" />
      <rect x="3" y="11" width="6" height="6" rx="1.5" />
      <rect x="11" y="11" width="6" height="6" rx="1.5" />
    </NavSvg>
  );
}

export function NavNodes(props: IconProps) {
  return (
    <NavSvg {...props}>
      <rect x="2.5" y="3" width="15" height="5.5" rx="1.5" />
      <rect x="2.5" y="11.5" width="15" height="5.5" rx="1.5" />
      <circle cx="5.5" cy="5.75" r="0.75" fill="currentColor" stroke="none" />
      <circle cx="5.5" cy="14.25" r="0.75" fill="currentColor" stroke="none" />
    </NavSvg>
  );
}

export function NavChains(props: IconProps) {
  return (
    <NavSvg {...props}>
      <rect x="2.5" y="4" width="5" height="5" rx="1" />
      <rect x="12.5" y="11" width="5" height="5" rx="1" />
      <path d="M7.5 6.5H10V13.5H12.5" />
    </NavSvg>
  );
}

export function NavGateways(props: IconProps) {
  return (
    <NavSvg {...props}>
      <path d="M10 2.5L16.5 6.25V13.75L10 17.5L3.5 13.75V6.25Z" />
      <path d="M2 10H11" />
      <path d="M8.5 7.5L11 10L8.5 12.5" />
    </NavSvg>
  );
}

export function NavUsers(props: IconProps) {
  return (
    <NavSvg {...props}>
      <circle cx="10" cy="6.5" r="3" />
      <path d="M4 17C4 13.8 6.7 12 10 12C13.3 12 16 13.8 16 17" />
    </NavSvg>
  );
}

export function NavSubs(props: IconProps) {
  return (
    <NavSvg {...props}>
      <rect x="2.5" y="4.5" width="15" height="11" rx="2" />
      <path d="M2.5 8.5H17.5" />
      <path d="M6 12H10" />
      <path d="M13 12H14.5" />
    </NavSvg>
  );
}

export function NavAlerts(props: IconProps) {
  return (
    <NavSvg {...props}>
      <path d="M6 8.5A4 4 0 0 1 14 8.5C14 12.5 16 14 16 14H4C4 14 6 12.5 6 8.5Z" />
      <path d="M8.5 16.5A1.5 1.5 0 0 0 11.5 16.5" />
    </NavSvg>
  );
}

export function NavIPLifecycle(props: IconProps) {
  return (
    <NavSvg {...props}>
      <circle cx="10" cy="10" r="7.2" />
      <ellipse cx="10" cy="10" rx="3" ry="7.2" />
      <path d="M2.8 10H17.2" />
    </NavSvg>
  );
}

export function NavProviders(props: IconProps) {
  return (
    <NavSvg {...props}>
      <path d="M6.5 15.5H14A3.2 3.2 0 0 0 14.5 9.2A4.5 4.5 0 0 0 6 8.2A3.3 3.3 0 0 0 6.5 15.5Z" />
    </NavSvg>
  );
}

export function NavAudit(props: IconProps) {
  return (
    <NavSvg {...props}>
      <rect x="4" y="2.5" width="12" height="15" rx="2" />
      <path d="M7 7H13" />
      <path d="M7 10.5H13" />
      <path d="M7 14H10.5" />
    </NavSvg>
  );
}

export function NavSettings(props: IconProps) {
  return (
    <NavSvg {...props}>
      <path d="M3 5.5H5.25M8.75 5.5H17" />
      <circle cx="7" cy="5.5" r="1.75" />
      <path d="M3 10H11.25M14.75 10H17" />
      <circle cx="13" cy="10" r="1.75" />
      <path d="M3 14.5H6.75M10.25 14.5H17" />
      <circle cx="8.5" cy="14.5" r="1.75" />
    </NavSvg>
  );
}

export function NavAdmins(props: IconProps) {
  return (
    <NavSvg {...props}>
      <path d="M10 2.5L16.5 5V9.5C16.5 13.5 13.8 16.4 10 17.5C6.2 16.4 3.5 13.5 3.5 9.5V5Z" />
    </NavSvg>
  );
}

export function NavAccount(props: IconProps) {
  return (
    <NavSvg {...props}>
      <path d="M10 2.5L16.5 5V9.5C16.5 13.5 13.8 16.4 10 17.5C6.2 16.4 3.5 13.5 3.5 9.5V5Z" />
      <circle cx="10" cy="9.2" r="1.5" />
      <path d="M10 10.7V13" />
    </NavSvg>
  );
}
