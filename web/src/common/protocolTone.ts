/**
 * Single source of truth for protocol and transport badge color tokens.
 * Every proxy protocol has its own distinct color pair across dark and light themes.
 */
export function getProtocolToneClass(protocol: string): string {
  switch (protocol.trim().toLowerCase()) {
    // Proxy protocols (10 distinct hues)
    case 'vless':
      return 'bg-teal-tint text-series-teal';
    case 'hysteria2':
      return 'bg-violet-tint text-series-violet';
    case 'anytls':
      return 'bg-cyan-tint text-series-cyan';
    case 'tuic':
      return 'bg-info-tint text-info';
    case 'trojan':
      return 'bg-rose-tint text-series-rose';
    case 'vmess':
      return 'bg-indigo-tint text-series-indigo';
    case 'shadowsocks':
    case 'ss':
      return 'bg-warn-tint text-warn';
    case 'wireguard':
    case 'wg':
      return 'bg-ok-tint text-ok';
    case 'socks':
    case 'socks5':
      return 'bg-coral-tint text-series-coral';
    case 'http':
    case 'https':
      return 'bg-muted-tint text-fg-secondary';
    // Transports & L4 protocols
    case 'xhttp':
      return 'bg-accent-tint text-accent-signal';
    case 'vision':
      return 'bg-info-tint text-info';
    case 'ws':
      return 'bg-violet-tint text-series-violet';
    case 'grpc':
      return 'bg-orchid-tint text-series-orchid';
    case 'httpupgrade':
      return 'bg-cyan-tint text-series-cyan';
    case 'tcp':
      return 'bg-indigo-tint text-series-indigo';
    case 'udp':
      return 'bg-coral-tint text-series-coral';
    default:
      return 'bg-capsule text-fg-secondary';
  }
}
