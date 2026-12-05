export const nodesCoreEn = {
  coreTab: {
    configHashLabel: 'Config',
    hostBinariesLabel: 'Host binaries',
    deactivateCore: 'Deactivate Core',
    deactivateConfirmTitle: 'Deactivate core on {{name}}?',
    deactivateConfirmDescription:
      'Stops the active proxy core ({{core}}) on the agent and switches this node to agent-only mode (core_type: none). Host telemetry will continue.',
    deactivateConfirmAction: 'Deactivate Core',
    deactivatedTitle: 'Core deactivated',
    deactivatedDescription: 'Node {{name}} switched to agent-only mode.',
    cannotDeactivateTitle: 'Cannot Deactivate Core · 409 Conflict',
    cannotDeactivateDescription: 'Active chains block deactivating the proxy core: {{reason}}',
  },
  coreSetup: {
    title: 'Choose a Proxy Core to Activate',
    subtitle:
      'This host is currently connected in agent-only mode. Select a core to activate on the agent and open the configuration workbench.',
    xrayTitle: 'Xray (VLESS)',
    xraySummary:
      'Client termination with REALITY / XHTTP / Vision and multi-hop transit routing with live user accounting.',
    haproxyTitle: 'HAProxy (L4)',
    haproxySummary:
      'High-throughput L4 TCP/TLS SNI passthrough relay for front-end entry nodes ahead of Xray exits.',
    activateAndConfigure: 'Activate & Configure',
    activating: 'Activating…',
    installedBadge: 'Installed · {{version}}',
    installedNoVersion: 'Installed on host',
    notInstalledBadge: 'Not installed on host',
    unknownBadge: 'Not detected yet',
    notInstalledHint:
      'Binary was not reported on this agent. Activation may fail until installed on the host.',
  },
  coreDriver: {
    label: 'Core Driver:',
    ariaLabel: 'Node core driver',
    noneOption: 'None',
    xrayOption: 'Xray (VLESS)',
    haproxyOption: 'HAProxy (L4)',
    confirmTitle: 'Switch core driver on {{name}} to {{target}}?',
    confirmDescription:
      'Resets old core settings, re-renders config for {{target}}, and applies to the node.',
    confirmDisableDescription:
      'Stops the active proxy core on the agent and switches this node to agent-only mode (core_type: none). Host telemetry will continue.',
    confirmNotInstalledWarning:
      'Warning: {{target}} is not reported as installed on this agent. Switching may fail with a conflict error until the core binary is installed.',
    confirmAction: 'Switch Core Driver',
    switchedTitle: 'Core driver switched',
    switchedDescription: 'Node {{name}} now uses {{target}}.',
    conflictTitle: 'Cannot Switch Core Driver · 409 Conflict',
    conflictDescription: 'Active chains block switching to {{target}}: {{reason}}',
    unavailableDescription: 'Agent cannot activate {{target}}: {{reason}}',
    switchFailedTitle: 'Failed to switch core driver',
    switchFailedFallback: 'Unable to update core driver.',
  },
} as const;
