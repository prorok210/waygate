import type { ReactNode } from 'react';
import { getIconA11yProps } from './types';
import type { IconProps } from './types';

function ActionSvg({ size = 16, title, children, ...rest }: IconProps & { children: ReactNode }) {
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

export function Lock(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <rect x="3.5" y="7.2" width="9" height="6.5" rx="1.5" />
      <path d="M5.5 7.2V5.2A2.5 2.5 0 0 1 10.5 5.2V7.2" />
    </ActionSvg>
  );
}

export function Key(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <circle cx="5.5" cy="10.5" r="2.5" />
      <path d="M7.3 8.7L13 3" />
      <path d="M10.8 5.2L12.3 6.7M12.2 3.8L13.7 5.3" />
    </ActionSvg>
  );
}

export function Copy(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <rect x="5.5" y="5.5" width="7.5" height="8" rx="1.5" />
      <path d="M10.5 5.5V3.8A1.3 1.3 0 0 0 9.2 2.5H3.8A1.3 1.3 0 0 0 2.5 3.8V9.2A1.3 1.3 0 0 0 3.8 10.5H5.5" />
    </ActionSvg>
  );
}

export function EyeOpen(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M1.8 8C3.5 4.8 5.6 3.5 8 3.5C10.4 3.5 12.5 4.8 14.2 8C12.5 11.2 10.4 12.5 8 12.5C5.6 12.5 3.5 11.2 1.8 8Z" />
      <circle cx="8" cy="8" r="1.8" />
    </ActionSvg>
  );
}

export function EyeOff(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M2.5 2.5L13.5 13.5" />
      <path d="M6.4 3.8C6.9 3.6 7.45 3.5 8 3.5C10.4 3.5 12.5 4.8 14.2 8C13.6 9.1 12.9 10 12.1 10.7" />
      <path d="M4.2 5.2C3.2 6 2.4 6.9 1.8 8C3.5 11.2 5.6 12.5 8 12.5C9.1 12.5 10.1 12.2 11 11.6" />
    </ActionSvg>
  );
}

export function Refresh(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M13 8A5 5 0 1 1 11.5 4.5" />
      <path d="M13 2.5V5.2H10.3" />
    </ActionSvg>
  );
}

export function Probe(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M1.8 8H4.5L6.2 3.8L9.6 12.2L11.5 8H14.2" />
    </ActionSvg>
  );
}

export function Rollback(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M3.2 6.2H6.2M3.2 6.2V3.2" />
      <path d="M3.4 6.2A5 5 0 1 1 4.5 11.5" />
    </ActionSvg>
  );
}

export function Terminal(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <rect x="2.2" y="3" width="11.6" height="10" rx="1.8" />
      <path d="M5 6.5L7 8L5 9.5" />
      <path d="M8.2 9.5H11" />
    </ActionSvg>
  );
}

export function ExternalLink(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M9 3H13V7" />
      <path d="M13 3L7.5 8.5" />
      <path d="M11 9.5V12.2A1 1 0 0 1 10 13.2H3.8A1 1 0 0 1 2.8 12.2V6A1 1 0 0 1 3.8 5H6.5" />
    </ActionSvg>
  );
}

export function Menu(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M2.5 4.5H13.5" />
      <path d="M2.5 8H13.5" />
      <path d="M2.5 11.5H13.5" />
    </ActionSvg>
  );
}

export function MoreVertical(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <circle cx="8" cy="3.5" r="1" fill="currentColor" stroke="none" />
      <circle cx="8" cy="8" r="1" fill="currentColor" stroke="none" />
      <circle cx="8" cy="12.5" r="1" fill="currentColor" stroke="none" />
    </ActionSvg>
  );
}

export function PauseIcon(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M5.5 3.5V12.5M10.5 3.5V12.5" />
    </ActionSvg>
  );
}

export function PlayIcon(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M5 3.5L12.5 8L5 12.5Z" fill="currentColor" />
    </ActionSvg>
  );
}

export interface ChevronProps extends IconProps {
  direction?: 'down' | 'right' | 'up' | 'left';
}

export function Chevron({ direction = 'down', ...props }: ChevronProps) {
  const rotation = direction === 'right' ? -90 : direction === 'up' ? 180 : direction === 'left' ? 90 : 0;

  return (
    <ActionSvg {...props}>
      <g style={{ transform: `rotate(${rotation}deg)`, transformOrigin: 'center' }}>
        <path d="M4.2 6L8 9.8L11.8 6" />
      </g>
    </ActionSvg>
  );
}

export function CloseIcon(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M4.5 4.5L11.5 11.5M11.5 4.5L4.5 11.5" />
    </ActionSvg>
  );
}

export function Plus(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M8 3.2V12.8M3.2 8H12.8" />
    </ActionSvg>
  );
}

export function ArrowUpRight(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M4.8 11.2L11.2 4.8M6 4.8H11.2V10" />
    </ActionSvg>
  );
}

export function Search(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <circle cx="7" cy="7" r="4.2" />
      <path d="M10.2 10.2L13.5 13.5" />
    </ActionSvg>
  );
}

export function Check(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <path d="M3.2 8.4L6.4 11.6L12.8 4.8" />
    </ActionSvg>
  );
}

export function PanelLeft(props: IconProps) {
  return (
    <ActionSvg {...props}>
      <rect x="2.2" y="2.6" width="11.6" height="10.8" rx="1.8" />
      <path d="M6 2.6V13.4" />
    </ActionSvg>
  );
}
