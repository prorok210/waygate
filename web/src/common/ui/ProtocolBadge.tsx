import type { ComponentPropsWithoutRef, ReactNode } from 'react';
import { cn } from '@/common/cn';
import { getProtocolToneClass } from '@/common/protocolTone';
import {
  ProtocolHttpIcon,
  ProtocolShadowsocksIcon,
  ProtocolSocksIcon,
  ProtocolTrojanIcon,
  ProtocolVlessIcon,
  ProtocolVmessIcon,
  ProtocolWireguardIcon,
} from './icons/ProtocolIcons';
import { Pill, type PillSize } from './Pill';

function getProtocolIcon(protocol: string, size: number): ReactNode | undefined {
  switch (protocol.trim().toLowerCase()) {
    case 'vless':
      return <ProtocolVlessIcon size={size} />;
    case 'shadowsocks':
    case 'ss':
      return <ProtocolShadowsocksIcon size={size} />;
    case 'vmess':
      return <ProtocolVmessIcon size={size} />;
    case 'trojan':
      return <ProtocolTrojanIcon size={size} />;
    case 'wireguard':
    case 'wg':
      return <ProtocolWireguardIcon size={size} />;
    case 'socks':
    case 'socks5':
      return <ProtocolSocksIcon size={size} />;
    case 'http':
    case 'https':
      return <ProtocolHttpIcon size={size} />;
    default:
      return undefined;
  }
}

export interface ProtocolBadgeProps extends Omit<ComponentPropsWithoutRef<'span'>, 'children'> {
  protocol: string;
  /** Optional secondary transport suffix rendered inline (e.g. `vless · vision`). */
  suffix?: string;
  /** Optional display label override (defaults to `protocol`, or `${protocol} · ${suffix}`). */
  label?: string;
  /** Show protocol glyph icon when available (e.g. gateway ingress badges). */
  showIcon?: boolean;
  /** Use monospace typography (defaults to true unless `showIcon` is set without explicit `mono`). */
  mono?: boolean;
  size?: PillSize;
  truncate?: boolean;
}

/**
 * Standardized protocol and transport badge guaranteeing consistent color encoding across the app.
 */
export function ProtocolBadge({
  protocol,
  suffix,
  label,
  showIcon = false,
  mono,
  size = 'sm',
  truncate = false,
  className,
  ...rest
}: ProtocolBadgeProps) {
  const normalized = protocol.trim();
  const displayLabel = label ?? (suffix?.trim() ? `${normalized} · ${suffix.trim()}` : normalized);
  const iconSize = size === 'xs' ? 12 : 14;
  const icon = showIcon ? getProtocolIcon(normalized, iconSize) : undefined;
  const useMono = mono ?? !showIcon;

  return (
    <Pill
      size={size}
      icon={icon}
      truncate={truncate}
      translate="no"
      className={cn(useMono && 'mono', 'border-transparent', getProtocolToneClass(normalized), className)}
      {...rest}
    >
      {displayLabel}
    </Pill>
  );
}
