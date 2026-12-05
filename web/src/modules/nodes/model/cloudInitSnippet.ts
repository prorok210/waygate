export type JoinOutputFormat = 'cli' | 'cloud-init';

export interface CloudInitJoinInput {
  serverUrl: string;
  token: string;
  caSha256: string;
  nodeName?: string;
  releaseBaseUrl?: string;
}

export const DEFAULT_AGENT_RELEASE_BASE_URL = 'https://github.com/prorok210/waygate/releases/latest/download';

function sanitizeSingleLine(value: string): string {
  return value.replace(/[\r\n\0\u0085\u2028\u2029]+/g, ' ').trim();
}

/**
 * Strips CR/LF/NUL and Unicode line separators and wraps a value in POSIX single
 * quotes so it cannot break YAML block indentation or inject shell commands/expansions.
 */
export function shellSingleQuote(value: string): string {
  const singleLine = sanitizeSingleLine(value);
  return `'${singleLine.replace(/'/g, "'\\''")}'`;
}

export function buildCloudInitSnippet(input: CloudInitJoinInput): string {
  const releaseBaseUrl = shellSingleQuote(input.releaseBaseUrl?.trim() || DEFAULT_AGENT_RELEASE_BASE_URL);
  const serverArg = shellSingleQuote(input.serverUrl);
  const tokenArg = shellSingleQuote(input.token);
  const caShaArg = shellSingleQuote(input.caSha256);
  const trimmedName = sanitizeSingleLine(input.nodeName ?? '');

  const joinLines = [
    `      sudo -u waygate-agent env WAYGATE_JOIN_TOKEN=${tokenArg} \\`,
    `        /usr/local/bin/waygate-agent join \\`,
    `        --server ${serverArg} \\`,
    `        --ca-sha256 ${caShaArg} \\`,
  ];
  if (trimmedName !== '') {
    joinLines.push(`        --name ${shellSingleQuote(trimmedName)} \\`);
  }
  joinLines.push(`        --config-dir /etc/waygate-agent \\`);
  joinLines.push(`        --data-dir /var/lib/waygate-agent`);

  return [
    '#cloud-config',
    'package_update: true',
    'packages:',
    '  - ca-certificates',
    '  - curl',
    '  - sudo',
    '',
    'write_files:',
    '  - path: /etc/systemd/system/waygate-agent.service',
    '    owner: root:root',
    '    permissions: "0644"',
    '    content: |',
    '      [Unit]',
    '      Description=Waygate Node Agent (waygate-agent)',
    '      Documentation=https://github.com/prorok210/waygate',
    '      After=network-online.target',
    '      Wants=network-online.target',
    '',
    '      [Service]',
    '      Type=simple',
    '      User=waygate-agent',
    '      Group=xray',
    '      ExecStart=/usr/local/bin/waygate-agent serve --config /etc/waygate-agent/agent.json',
    '      ExecReload=/bin/kill -HUP $MAINPID',
    '      Restart=on-failure',
    '      RestartSec=5s',
    '      TimeoutStopSec=20s',
    '      LimitNOFILE=65536',
    '      UMask=0077',
    '      NoNewPrivileges=yes',
    '      ProtectSystem=strict',
    '      ProtectHome=yes',
    '      PrivateTmp=yes',
    '      PrivateDevices=yes',
    '      ProtectKernelTunables=yes',
    '      ProtectKernelModules=yes',
    '      ProtectControlGroups=yes',
    '      RestrictNamespaces=yes',
    '      RestrictRealtime=yes',
    '      RestrictSUIDSGID=yes',
    '      LockPersonality=yes',
    '      MemoryDenyWriteExecute=yes',
    '      SystemCallArchitectures=native',
    '      CapabilityBoundingSet=',
    '      AmbientCapabilities=',
    '      MemoryMax=256M',
    '      ReadWritePaths=/etc/xray /var/lib/waygate-agent',
    '      ReadOnlyPaths=/etc/waygate-agent',
    '',
    '      [Install]',
    '      WantedBy=multi-user.target',
    '',
    '  - path: /etc/systemd/system/xray.service',
    '    owner: root:root',
    '    permissions: "0644"',
    '    content: |',
    '      [Unit]',
    '      Description=Xray Core (managed by waygate-agent)',
    '      After=network-online.target',
    '      Wants=network-online.target',
    '',
    '      [Service]',
    '      Type=simple',
    '      User=xray',
    '      Group=xray',
    '      ExecStart=/var/lib/waygate-agent/cores/xray/current run -c /etc/xray/config.json',
    '      Restart=on-failure',
    '      RestartSec=5s',
    '      LimitNOFILE=65536',
    '      NoNewPrivileges=yes',
    '      ProtectSystem=strict',
    '      ProtectHome=yes',
    '      PrivateTmp=yes',
    '      PrivateDevices=yes',
    '      ProtectKernelTunables=yes',
    '      ProtectKernelModules=yes',
    '      ProtectControlGroups=yes',
    '      RestrictNamespaces=yes',
    '      RestrictRealtime=yes',
    '      RestrictSUIDSGID=yes',
    '      LockPersonality=yes',
    '      SystemCallArchitectures=native',
    '      CapabilityBoundingSet=CAP_NET_BIND_SERVICE',
    '      AmbientCapabilities=CAP_NET_BIND_SERVICE',
    '',
    '      [Install]',
    '      WantedBy=multi-user.target',
    '',
    '  - path: /etc/polkit-1/rules.d/50-waygate-agent.rules',
    '    owner: root:root',
    '    permissions: "0644"',
    '    content: |',
    '      polkit.addRule(function(action, subject) {',
    '        if (action.id == "org.freedesktop.systemd1.manage-units" &&',
    '            subject.user == "waygate-agent") {',
    '          var unit = action.lookup("unit");',
    '          var verb = action.lookup("verb");',
    '          if ((unit == "xray.service" || unit == "haproxy.service") &&',
    '              (verb == "start" || verb == "stop" || verb == "restart" || verb == "reload")) {',
    '            return polkit.Result.YES;',
    '          }',
    '        }',
    '      });',
    '',
    'runcmd:',
    '  - - bash',
    '    - -euo',
    '    - pipefail',
    '    - -c',
    '    - |',
    `      RELEASE_BASE_URL=${releaseBaseUrl}`,
    '      NOLOGIN="$(command -v nologin || echo /usr/sbin/nologin)"',
    '',
    '      getent group xray >/dev/null || groupadd --system xray',
    '      getent group waygate-agent >/dev/null || groupadd --system waygate-agent',
    '      id -u xray >/dev/null 2>&1 || useradd --system --gid xray --no-create-home --shell "$NOLOGIN" xray',
    '      id -u waygate-agent >/dev/null 2>&1 || useradd --system --gid waygate-agent --groups xray --no-create-home --shell "$NOLOGIN" waygate-agent',
    '      usermod -aG xray waygate-agent',
    '',
    '      install -d -m 0700 -o waygate-agent -g waygate-agent /etc/waygate-agent',
    '      install -d -m 0750 -o waygate-agent -g xray /var/lib/waygate-agent /etc/xray',
    '',
    '      ARCH="$(uname -m)"',
    '      case "$ARCH" in',
    "        x86_64|amd64) ARCH='amd64' ;;",
    "        aarch64|arm64) ARCH='arm64' ;;",
    '        *) echo "unsupported architecture: $ARCH" >&2; exit 1 ;;',
    '      esac',
    '',
    '      WORKDIR="$(mktemp -d)"',
    '      trap \'rm -rf "$WORKDIR"\' EXIT',
    '      curl -fsSL --retry 3 --retry-delay 2 --proto \'=https\' --tlsv1.2 "${RELEASE_BASE_URL}/waygate-agent-linux-${ARCH}" -o "${WORKDIR}/waygate-agent-linux-${ARCH}"',
    '      curl -fsSL --retry 3 --retry-delay 2 --proto \'=https\' --tlsv1.2 "${RELEASE_BASE_URL}/SHA256SUMS" -o "${WORKDIR}/SHA256SUMS"',
    '      (',
    '        cd "$WORKDIR"',
    '        grep -E "^[0-9a-f]{64}  waygate-agent-linux-${ARCH}$" SHA256SUMS > SHA256SUMS.target',
    '        test -s SHA256SUMS.target',
    '        sha256sum -c SHA256SUMS.target',
    '      )',
    '      install -m 0755 -o root -g root "${WORKDIR}/waygate-agent-linux-${ARCH}" /usr/local/bin/waygate-agent',
    '',
    ...joinLines,
    '',
    '      systemctl daemon-reload',
    '      systemctl enable --now waygate-agent',
  ].join('\n');
}
