import type { ReactNode } from 'react';
import type { UpstreamProtocol } from '../../api/types';
import { cn } from '../../lib/cn';
import { CoreXray, GatewayHex, Lock, Probe, StatusInfo } from '../icons';

export interface IngressProtocolBadgeProps {
  protocol: UpstreamProtocol;
  className?: string;
}

const PROTOCOL_CONFIG: Record<UpstreamProtocol, { label: string; classes: string; icon: ReactNode }> = {
  vless: {
    label: 'VLESS',
    classes: 'bg-[#122C2D] text-[#4FD1C5] border-[#4FD1C5]/35',
    icon: <CoreXray size={14} />,
  },
  shadowsocks: {
    label: 'Shadowsocks (SS)',
    classes: 'bg-[#211C38] text-[#9D86FF] border-[#9D86FF]/35',
    icon: <Lock size={14} />,
  },
  vmess: {
    label: 'VMess',
    classes: 'bg-[#18263D] text-[#60A5FA] border-[#60A5FA]/35',
    icon: <GatewayHex size={14} />,
  },
  trojan: {
    label: 'Trojan',
    classes: 'bg-[#2B1B36] text-[#D67BE8] border-[#D67BE8]/35',
    icon: <Lock size={14} />,
  },
  wireguard: {
    label: 'WireGuard',
    classes: 'bg-[#102C26] text-[#34D399] border-[#34D399]/35',
    icon: <Probe size={14} />,
  },
  socks: {
    label: 'SOCKS5',
    classes: 'bg-[#2D2514] text-[#FBBF24] border-[#FBBF24]/35',
    icon: <GatewayHex size={14} />,
  },
  http: {
    label: 'HTTP',
    classes: 'bg-[#1B1C26] text-[#A0A4B8] border-[#A0A4B8]/30',
    icon: <StatusInfo size={14} />,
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
      <span className="inline-flex shrink-0 items-center" aria-hidden="true">
        {cfg.icon}
      </span>
      <span translate="no">{cfg.label}</span>
    </span>
  );
}
