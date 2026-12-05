import type { ReactNode } from 'react';
import type { UpstreamProtocol } from '@/api/types';
import { cn } from '@/common/cn';
import {
  ProtocolHttpIcon,
  ProtocolShadowsocksIcon,
  ProtocolSocksIcon,
  ProtocolTrojanIcon,
  ProtocolVlessIcon,
  ProtocolVmessIcon,
  ProtocolWireguardIcon,
} from '@/common/ui';

export interface IngressProtocolBadgeProps {
  protocol: UpstreamProtocol;
  className?: string;
}

const PROTOCOL_CONFIG: Record<UpstreamProtocol, { label: string; classes: string; icon: ReactNode }> = {
  vless: {
    label: 'VLESS',
    classes: 'bg-teal-tint text-series-teal border-series-teal/35',
    icon: <ProtocolVlessIcon size={14} />,
  },
  shadowsocks: {
    label: 'Shadowsocks (SS)',
    classes: 'bg-violet-tint text-accent-signal border-accent-signal/35',
    icon: <ProtocolShadowsocksIcon size={14} />,
  },
  vmess: {
    label: 'VMess',
    classes: 'bg-info-tint text-info border-info/35',
    icon: <ProtocolVmessIcon size={14} />,
  },
  trojan: {
    label: 'Trojan',
    classes: 'bg-orchid-tint text-series-orchid border-series-orchid/35',
    icon: <ProtocolTrojanIcon size={14} />,
  },
  wireguard: {
    label: 'WireGuard',
    classes: 'bg-ok-tint text-ok border-ok/35',
    icon: <ProtocolWireguardIcon size={14} />,
  },
  socks: {
    label: 'SOCKS5',
    classes: 'bg-warn-tint text-warn border-warn/35',
    icon: <ProtocolSocksIcon size={14} />,
  },
  http: {
    label: 'HTTP',
    classes: 'bg-muted-tint text-fg-secondary border-fg-secondary/30',
    icon: <ProtocolHttpIcon size={14} />,
  },
};

export function IngressProtocolBadge({ protocol, className }: IngressProtocolBadgeProps) {
  const cfg = PROTOCOL_CONFIG[protocol];
  return (
    <span
      className={cn(
        'waygate-pill inline-flex h-6 shrink-0 items-center gap-1.5 rounded-full border px-2.5 text-[0.75rem] font-medium whitespace-nowrap',
        cfg.classes,
        className,
      )}
    >
      <span className="inline-flex size-3.5 shrink-0 items-center justify-center" aria-hidden="true">
        {cfg.icon}
      </span>
      <span translate="no" className="leading-none">
        {cfg.label}
      </span>
    </span>
  );
}
