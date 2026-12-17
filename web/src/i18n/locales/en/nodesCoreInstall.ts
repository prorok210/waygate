export const nodesCoreInstallEn = {
  installXray: 'Install Xray',
  upgradeReinstallXray: 'Update / Reinstall Xray',
  installSingbox: 'Install sing-box',
  upgradeReinstallSingbox: 'Update / Reinstall sing-box',
  managedByAgent: 'Managed by agent',
  agentOwnedBadge: 'waygate-agent',
  haproxySystemPackage: 'Managed via OS system package',
  haproxySystemPackageShort: 'System package',
  dialog: {
    installTitle: 'Install Xray on {{name}}',
    upgradeTitle: 'Update / Reinstall Xray on {{name}}',
    singboxInstallTitle: 'Install sing-box on {{name}}',
    singboxUpgradeTitle: 'Update / Reinstall sing-box on {{name}}',
    description:
      'Downloads a SHA-256-verified Xray release binary onto the node agent with atomic swap and automatic rollback on failure.',
    singboxDescription:
      'Downloads a SHA-256-verified sing-box release archive onto the node agent with atomic swap and automatic rollback on failure.',
    currentVersionLabel: 'Current binary:',
    notInstalledValue: 'Not installed',
    versionLabel: 'Xray Version',
    singboxVersionLabel: 'sing-box Version',
    versionPlaceholder: 'v25.5.1',
    singboxVersionPlaceholder: '1.12.0',
    versionHelper: 'Strict semver release tag (for example v25.5.1).',
    singboxVersionHelper: 'Strict semver release version (for example 1.12.0).',
    sha256Label: 'Artifact SHA-256',
    sha256Placeholder: '64-character hex SHA-256 digest',
    sha256Helper: 'Mandatory 64-character hexadecimal SHA-256 checksum of the release archive or binary.',
    deliveryLabel: 'Delivery Mode',
    deliveryAriaLabel: 'Xray binary delivery mode',
    deliveryDirect: 'Direct on node',
    deliveryProxyViaCp: 'Via Control Plane',
    deliveryDirectHelper: 'Node agent downloads the allowlisted GitHub release directly over HTTPS.',
    deliveryProxyHelper:
      'Control Plane downloads, verifies SHA-256, and streams the artifact to the node over mTLS.',
    sourceUrlLabel: 'Release URL Override',
    sourceUrlOptional: 'Optional',
    sourceUrlPlaceholder: 'https://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip',
    singboxSourceUrlPlaceholder:
      'https://github.com/SagerNet/sing-box/releases/download/v1.12.0/sing-box-1.12.0-linux-amd64.tar.gz',
    sourceUrlHelper:
      'Leave blank to derive automatically from version and node architecture (amd64/arm64). Strictly restricted to XTLS/Xray-core GitHub releases.',
    singboxSourceUrlHelper:
      'Leave blank to derive automatically from version and node architecture (amd64/arm64). Strictly restricted to SagerNet/sing-box GitHub releases.',
    reinstallLabel: 'Reinstall even if this version is already installed',
    reinstallSameVersionHint:
      'Matches currently installed version ({{version}}). Enable Reinstall to overwrite the active binary.',
    submitInstall: 'Install Xray',
    submitUpgrade: 'Update / Reinstall Xray',
    submitting: 'Starting installation…',
    enableReinstallAction: 'Enable Reinstall',
  },
  validation: {
    versionRequired: 'Xray version is required.',
    versionTooLong: 'Version must be 64 characters or fewer.',
    versionInvalid: 'Version must match semver format (for example v25.5.1).',
    sha256Required: 'SHA-256 digest is required.',
    sha256Invalid: 'SHA-256 must be exactly 64 hexadecimal characters.',
    sourceUrlInvalid:
      'Release URL must be an HTTPS URL under https://github.com/XTLS/Xray-core/releases/download/ without path traversal.',
    singboxSourceUrlInvalid:
      'Release URL must be an HTTPS URL under https://github.com/SagerNet/sing-box/releases/download/ without path traversal.',
  },
  errors: {
    installInProgressTitle: 'Installation already in progress',
    installInProgressMessage:
      'Another Xray installation job is currently running on this node. Wait for it to finish before starting a new one.',
    versionAlreadyInstalledTitle: 'Version already installed',
    versionAlreadyInstalledMessage:
      'This Xray version is already active on the node. Enable the Reinstall option to overwrite it.',
    sha256MismatchTitle: 'SHA-256 checksum mismatch',
    sha256MismatchMessage:
      'The downloaded artifact did not match the provided SHA-256 digest and was rejected.',
    unsupportedTitle: 'Installation unsupported on agent',
    unsupportedMessage:
      'The node agent does not support managed Xray binary installation. Upgrade waygate-agent first.',
    payloadTooLargeTitle: 'Artifact too large',
    payloadTooLargeMessage: 'The release artifact exceeds the 64 MiB safety limit.',
    genericTitle: 'Failed to start Xray installation',
    genericFallback: 'Unable to start Xray binary installation on this node.',
  },
  stages: {
    downloading: 'Downloading',
    verifying: 'Verifying SHA-256',
    testing: 'Testing config',
    switching: 'Switching',
    restarting: 'Restarting',
  },
  progress: {
    installingTitle: 'Installing Xray {{version}}',
    reinstallingTitle: 'Reinstalling Xray {{version}}',
    installingGeneric: 'Installing Xray binary',
    reinstallingGeneric: 'Reinstalling Xray binary',
    versionTransition: '{{previous}} → {{target}}',
    progressBarAria: 'Xray installation progress',
    succeededTitle: 'Xray binary updated',
    succeededInstalledMessage: 'Xray {{version}} was installed and verified on the node.',
    succeededUpgradedMessage: 'Xray was updated from {{previous}} to {{version}} and verified.',
    succeededReinstalledMessage: 'Xray {{version}} was reinstalled and verified on the node.',
    succeededFallbackMessage: 'Xray binary installation completed successfully.',
    rolledBackTitle: 'Installation rolled back automatically',
    rolledBackVersionMessage:
      'The new binary failed verification and the agent automatically restored previous version {{previous}}.',
    rolledBackGenericMessage:
      'The new binary failed verification and the agent automatically restored the previous binary.',
    failedTitle: 'Xray installation failed',
    failedVersionMessage: 'Failed to install Xray {{version}}: {{error}}',
    failedGenericMessage: 'Xray binary installation failed: {{error}}',
    failedNoDetail: 'Installation aborted by node agent.',
  },
} as const;
