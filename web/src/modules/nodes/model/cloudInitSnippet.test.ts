import { describe, expect, it } from 'vitest';
import { buildCloudInitSnippet, shellSingleQuote } from './cloudInitSnippet';

const SAMPLE_CA = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';

describe('shellSingleQuote', () => {
  it('wraps safe values in single quotes', () => {
    expect(shellSingleQuote('edge-eu-01')).toBe("'edge-eu-01'");
  });

  it('escapes embedded single quotes and neutralizes newlines', () => {
    expect(shellSingleQuote("edge'01\nrm -rf /")).toBe("'edge'\\''01 rm -rf /'");
  });
});

describe('buildCloudInitSnippet', () => {
  it('renders hardened #cloud-config pre-filled with server, token via env, CA SHA-256, and node name', () => {
    const yaml = buildCloudInitSnippet({
      serverUrl: 'tls://tunnel.example.com:9443',
      token: 'wgj_test_example_token',
      caSha256: SAMPLE_CA,
      nodeName: 'edge-eu-01',
    });

    expect(yaml.startsWith('#cloud-config\n')).toBe(true);
    expect(yaml).toContain('User=waygate-agent');
    expect(yaml).toContain('Group=xray');
    expect(yaml).toContain('ReadOnlyPaths=/etc/waygate-agent');
    expect(yaml).toContain('ReadWritePaths=/etc/xray /var/lib/waygate-agent');
    expect(yaml).toContain('/etc/systemd/system/xray.service');
    expect(yaml).toContain('/etc/polkit-1/rules.d/50-waygate-agent.rules');
    expect(yaml).toContain('install -d -m 0700 -o waygate-agent -g waygate-agent /etc/waygate-agent');
    expect(yaml).toContain('install -d -m 0750 -o waygate-agent -g xray /var/lib/waygate-agent /etc/xray');
    expect(yaml).toContain('SHA256SUMS');
    expect(yaml).toContain('sha256sum -c');
    expect(yaml).toContain("sudo -u waygate-agent env WAYGATE_JOIN_TOKEN='wgj_test_example_token'");
    expect(yaml).toContain("--server 'tls://tunnel.example.com:9443'");
    expect(yaml).toContain(`--ca-sha256 '${SAMPLE_CA}'`);
    expect(yaml).toContain("--name 'edge-eu-01'");
    expect(yaml).toContain('--config-dir /etc/waygate-agent');
    expect(yaml).toContain('--data-dir /var/lib/waygate-agent');
    expect(yaml).not.toContain('--token ');
    expect(yaml).not.toContain('--token=');
    expect(yaml).toContain('systemctl enable --now waygate-agent');
  });

  it('omits --name flag when nodeName is empty or whitespace', () => {
    const yaml = buildCloudInitSnippet({
      serverUrl: 'wss://tunnel.example.com/agent/tunnel',
      token: 'wgj_test_example_token',
      caSha256: SAMPLE_CA,
      nodeName: '   ',
    });

    expect(yaml).toContain("--server 'wss://tunnel.example.com/agent/tunnel'");
    expect(yaml).not.toContain('--name ');
  });

  it('safely quotes special characters without breaking YAML indentation', () => {
    const yaml = buildCloudInitSnippet({
      serverUrl: 'tls://tunnel.example.com:9443',
      token: "tok'with$(cmd)",
      caSha256: SAMPLE_CA,
      nodeName: "edge'1\ninjected: true",
    });

    expect(yaml).toContain("WAYGATE_JOIN_TOKEN='tok'\\''with$(cmd)'");
    expect(yaml).toContain("--name 'edge'\\''1injected: true'");
    expect(yaml).not.toMatch(/^injected:/m);
  });
});
