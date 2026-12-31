export type ProxyCoreKind = 'xray' | 'singbox' | 'haproxy' | 'none' | (string & {});

export function getCoreColorClass(coreType: ProxyCoreKind): string {
  switch (coreType) {
    case 'haproxy':
      return 'text-series-orchid';
    case 'singbox':
      return 'text-series-violet';
    case 'xray':
      return 'text-series-teal';
    case 'none':
    case '':
      return 'text-fg-muted';
    default:
      return 'text-info';
  }
}

export function getCoreTintClass(coreType: ProxyCoreKind): string {
  switch (coreType) {
    case 'haproxy':
      return 'bg-orchid-tint text-series-orchid';
    case 'singbox':
      return 'bg-violet-tint text-series-violet';
    case 'xray':
      return 'bg-teal-tint text-series-teal';
    case 'none':
    case '':
      return 'bg-muted-tint text-fg-muted';
    default:
      return 'bg-info-tint text-info';
  }
}

export function getCoreBorderTintClass(coreType: ProxyCoreKind): string {
  switch (coreType) {
    case 'haproxy':
      return 'border-series-orchid/35 bg-orchid-tint text-series-orchid';
    case 'singbox':
      return 'border-series-violet/35 bg-violet-tint text-series-violet';
    case 'xray':
      return 'border-series-teal/35 bg-teal-tint text-series-teal';
    default:
      return 'border-line-hairline bg-input text-fg-muted';
  }
}

export function getCoreDisplayName(coreType: ProxyCoreKind): string {
  switch (coreType) {
    case 'xray':
      return 'Xray';
    case 'singbox':
      return 'sing-box';
    case 'haproxy':
      return 'HAProxy';
    default:
      return coreType;
  }
}
