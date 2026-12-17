export function getProtocolToneClass(protocol: string): string {
  switch (protocol) {
    case 'xhttp':
      return 'bg-accent-tint text-accent-signal';
    case 'vision':
      return 'bg-info-tint text-info';
    case 'ws':
      return 'bg-violet-tint text-series-violet';
    case 'grpc':
      return 'bg-orchid-tint text-series-orchid';
    case 'httpupgrade':
      return 'bg-teal-tint text-series-teal';
    default:
      return 'bg-capsule text-fg-secondary';
  }
}
