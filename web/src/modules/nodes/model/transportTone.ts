export function getProtocolToneClass(protocol: string): string {
  switch (protocol) {
    case 'xhttp':
    case 'vless':
      return 'bg-accent-tint text-accent-signal';
    case 'vision':
    case 'tuic':
    case 'tcp':
      return 'bg-info-tint text-info';
    case 'ws':
    case 'hysteria2':
      return 'bg-violet-tint text-series-violet';
    case 'grpc':
      return 'bg-orchid-tint text-series-orchid';
    case 'httpupgrade':
    case 'anytls':
    case 'udp':
      return 'bg-teal-tint text-series-teal';
    default:
      return 'bg-capsule text-fg-secondary';
  }
}
