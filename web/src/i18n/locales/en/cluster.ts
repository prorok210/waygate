export const clusterEn = {
  pendingBar: {
    title: 'Pending core changes',
    summaryDisruptive:
      '{{count}} node awaiting apply ({{disruptive}} will restart/reload and drop active connections)',
    summaryDisruptiveFew:
      '{{count}} nodes awaiting apply ({{disruptive}} will restart/reload and drop active connections)',
    summaryDisruptivePlural:
      '{{count}} nodes awaiting apply ({{disruptive}} will restart/reload and drop active connections)',
    summaryGraceful: '{{count}} node awaiting graceful HAProxy reload (active connections preserved)',
    summaryGracefulFew: '{{count}} nodes awaiting graceful HAProxy reload (active connections preserved)',
    summaryGracefulPlural: '{{count}} nodes awaiting graceful HAProxy reload (active connections preserved)',
    moreNodes: '+{{count}} more',
    reviewApply: 'Apply Changes',
  },
  applyModal: {
    title: 'Apply & Restart Affected Cores',
    description:
      'Changes below are saved in the control plane and will be pushed in reverse topological order (exit → relay → entry).',
    orderCaption: 'Execution sequence ({{count}} nodes)',
    disruptiveWarning:
      'Restarting Xray or reloading sing-box drops active proxy connections on those nodes while the core restarts.',
    gracefulInfo:
      'Only graceful HAProxy reloads are queued; active connections are preserved without interruption.',
    applyErrorTitle: 'Failed to apply pending changes',
    applyErrorFallback: 'Failed to apply cluster changes. Affected nodes remain queued for retry.',
    previousErrorLabel: 'Last failure: {{error}}',
    showDiff: 'Show diff',
    hideDiff: 'Hide diff',
    diffLoading: 'Loading config diff…',
    diffError: 'Unable to load node config diff.',
    diffNoChanges: 'Rendered config matches deployed hash.',
    diffTruncated: 'Preview truncated — open the core editor for the full diff.',
    diffOpenEditor: 'Open core editor',
    emptyState: 'All enabled nodes are up to date.',
    cancel: 'Cancel',
    confirm: 'Apply & Restart',
    confirmGraceful: 'Apply & Reload',
    applying: 'Applying…',
    restartMode: {
      restart: 'Full core restart',
      reload_disruptive: 'Disruptive reload',
      reload_graceful: 'Graceful reload',
    },
    reason: {
      not_applied: 'Initial config apply required',
      config_changed: 'Structural config updated',
      observed_drift: 'On-disk config drifted from target',
    },
    toastSuccessTitle: 'Changes applied',
    toastSuccessDescriptionOne: 'Updated configuration applied on {{count}} node.',
    toastSuccessDescriptionFew: 'Updated configuration applied on {{count}} nodes.',
    toastSuccessDescription: 'Updated configuration applied on {{count}} nodes.',
    toastErrorTitle: 'Apply failed',
  },
} as const;
