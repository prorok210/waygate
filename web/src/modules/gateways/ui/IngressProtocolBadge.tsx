import type { ReactNode } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Pill,
  PillLabel,
  ProtocolHttpIcon,
  ProtocolShadowsocksIcon,
  ProtocolSocksIcon,
  ProtocolTrojanIcon,
  ProtocolVlessIcon,
  ProtocolVmessIcon,
  ProtocolWireguardIcon,
} from '@/common/ui';

export interface IngressProtocolBadgeProps {
  protocol: Schemas['UpstreamProtocol'];
  className?: string;
}

const PROTOCOL_CONFIG: Record<
  Schemas['UpstreamProtocol'],
  { label: string; classes: string; icon: ReactNode }
> = {
  vless: {
    label: 'VLESS',
    classes: 'bg-teal-tint text-series-teal',
    icon: <ProtocolVlessIcon size={14} />,
  },
  shadowsocks: {
    label: 'Shadowsocks (SS)',
    classes: 'bg-violet-tint text-series-violet',
    icon: <ProtocolShadowsocksIcon size={14} />,
  },
  vmess: {
    label: 'VMess',
    classes: 'bg-info-tint text-info',
    icon: <ProtocolVmessIcon size={14} />,
  },
  trojan: {
    label: 'Trojan',
    classes: 'bg-orchid-tint text-series-orchid',
    icon: <ProtocolTrojanIcon size={14} />,
  },
  wireguard: {
    label: 'WireGuard',
    classes: 'bg-ok-tint text-ok',
    icon: <ProtocolWireguardIcon size={14} />,
  },
  socks: {
    label: 'SOCKS5',
    classes: 'bg-warn-tint text-warn',
    icon: <ProtocolSocksIcon size={14} />,
  },
  http: {
    label: 'HTTP',
    classes: 'bg-muted-tint text-fg-secondary',
    icon: <ProtocolHttpIcon size={14} />,
  },
};

export function IngressProtocolBadge({ protocol, className }: IngressProtocolBadgeProps) {
  const cfg = PROTOCOL_CONFIG[protocol];
  return (
    <Pill size="sm" icon={cfg.icon} className={cn(cfg.classes, className)}>
      <PillLabel translate="no">{cfg.label}</PillLabel>
    </Pill>
  );
}
