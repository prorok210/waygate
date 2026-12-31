import type { Schemas } from '@/api/types';
import { ProtocolBadge } from '@/common/ui';

export interface IngressProtocolBadgeProps {
  protocol: Schemas['UpstreamProtocol'];
  className?: string;
}

const PROTOCOL_LABELS: Record<Schemas['UpstreamProtocol'], string> = {
  vless: 'VLESS',
  shadowsocks: 'Shadowsocks (SS)',
  vmess: 'VMess',
  trojan: 'Trojan',
  wireguard: 'WireGuard',
  socks: 'SOCKS5',
  http: 'HTTP',
};

export function IngressProtocolBadge({ protocol, className }: IngressProtocolBadgeProps) {
  return (
    <ProtocolBadge
      protocol={protocol}
      label={PROTOCOL_LABELS[protocol]}
      showIcon
      size="sm"
      className={className}
    />
  );
}
