export const ipEn = {
  checks: {
    nodeFallback: 'Node #{{id}}',
    statusReachable: 'Reachable',
    statusFailed: 'Failed',
  },
  toasts: {
    checksZeroTitle: 'IP checks completed (0 probes)',
    checksZeroDesc: 'No probe targets active — enable a non-blackhole chain on an entry node.',
    checksDoneTitle: 'IP checks completed ({{count}} probes)',
    checksFailedDesc: '{{failed}} probe(s) reported unreachable.',
    checksAllOkDesc: 'All probed IPs are reachable.',
    checksErrorTitle: 'Failed to run IP checks',
  },
} as const;
