import { getIconA11yProps } from './types';
import type { IconProps } from './types';

function SmallStrokeSvg({ size = 16, title, children, ...rest }: IconProps & { children: React.ReactNode }) {
  const a11y = getIconA11yProps({ ...rest, title });
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 16 16"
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

export function StatusOk(props: IconProps) {
  return (
    <SmallStrokeSvg {...props}>
      <circle cx="8" cy="8" r="6.25" />
      <path d="M5.5 8.2L7.2 10L10.8 6.2" />
    </SmallStrokeSvg>
  );
}

export function StatusWarn(props: IconProps) {
  return (
    <SmallStrokeSvg {...props}>
      <path d="M8 2.2L14.2 13.2H1.8Z" />
      <path d="M8 6.2V9.4" />
      <circle cx="8" cy="11.4" r="0.65" fill="currentColor" stroke="none" />
    </SmallStrokeSvg>
  );
}

export function StatusCrit(props: IconProps) {
  return (
    <SmallStrokeSvg {...props}>
      <circle cx="8" cy="8" r="6.25" />
      <path d="M5.8 5.8L10.2 10.2M10.2 5.8L5.8 10.2" />
    </SmallStrokeSvg>
  );
}

export function StatusInfo(props: IconProps) {
  return (
    <SmallStrokeSvg {...props}>
      <circle cx="8" cy="8" r="6.25" />
      <path d="M8 7.5V11.2" />
      <circle cx="8" cy="5.2" r="0.65" fill="currentColor" stroke="none" />
    </SmallStrokeSvg>
  );
}

export function StatusMuted(props: IconProps) {
  return (
    <SmallStrokeSvg {...props}>
      <circle cx="8" cy="8" r="6.25" />
      <path d="M6.5 5.8V10.2M9.5 5.8V10.2" />
    </SmallStrokeSvg>
  );
}

/**
 * Official Project X / Xray 4-pointed C4 pinwheel star logo.
 * Solid fill, zero stroke.
 */
export function CoreXray({ size = 16, title, ...rest }: IconProps) {
  const a11y = getIconA11yProps({ ...rest, title });
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 100 100"
      fill="currentColor"
      stroke="none"
      {...a11y}
      {...rest}
    >
      {title ? <title>{title}</title> : null}
      <path d="M50 50L40 37L50 6L56 39Z" />
      <path d="M50 50L63 40L94 50L61 56Z" />
      <path d="M50 50L60 63L50 94L44 61Z" />
      <path d="M50 50L37 60L6 50L39 44Z" />
    </svg>
  );
}

/**
 * Centered 1->2 load-balancer fork for HAProxy.
 * Explicitly contains NO "L4" text anywhere.
 */
export function CoreHaproxy(props: IconProps) {
  return (
    <SmallStrokeSvg {...props}>
      <circle cx="3" cy="8" r="1.25" />
      <path d="M4.25 8H7" />
      <path d="M7 8L10.6 4.4H11.9" />
      <circle cx="13" cy="4.4" r="1.1" />
      <path d="M7 8L10.6 11.6H11.9" />
      <circle cx="13" cy="11.6" r="1.1" />
    </SmallStrokeSvg>
  );
}

export function GatewayHex(props: IconProps) {
  return (
    <SmallStrokeSvg {...props}>
      <path d="M8 1.8L13.5 5V11L8 14.2L2.5 11V5Z" />
      <circle cx="8" cy="8" r="1.8" />
    </SmallStrokeSvg>
  );
}

export function EgressBlackhole(props: IconProps) {
  return (
    <SmallStrokeSvg {...props}>
      <path d="M8 2.5V8" />
      <path d="M3.5 8H12.5" />
      <path d="M5.2 10.5H10.8" />
      <path d="M6.8 13H9.2" />
    </SmallStrokeSvg>
  );
}
