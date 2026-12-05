import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { buildCloudInitSnippet, shellSingleQuote } from './cloudInitSnippet';

const SAMPLE_CA = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';
const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../..');

describe('shellSingleQuote', () => {
  it('wraps safe values in single quotes', () => {
    expect(shellSingleQuote('edge-eu-01')).toBe("'edge-eu-01'");
  });

  it('escapes embedded single quotes and neutralizes newlines and Unicode line separators', () => {
    expect(shellSingleQuote("edge'01\nrm -rf /")).toBe("'edge'\\''01 rm -rf /'");
    expect(shellSingleQuote('edge\u202801\u202902\u008503')).toBe("'edge 01 02 03'");
  });
});

describe('buildCloudInitSnippet', () => {
  it('stays in exact parity with deploy/cloud-init/waygate-agent.yaml', () => {
    const templatePath = path.join(REPO_ROOT, 'deploy/cloud-init/waygate-agent.yaml');
    const canonicalBody = fs
      .readFileSync(templatePath, 'utf8')
      .split('\n')
      .filter((line, idx) => idx === 0 || !line.startsWith('#'))
      .join('\n')
      .replace(/^#cloud-config\n+/, '#cloud-config\n')
      .trimEnd();

    const generated = buildCloudInitSnippet({
      serverUrl: 'tls://tunnel.example.com:9443',
      token: 'REPLACE_WITH_JOIN_TOKEN',
      caSha256: 'REPLACE_WITH_64_HEX_CA_SHA256',
      nodeName: 'edge-eu-01',
    }).trimEnd();

    expect(generated).toBe(canonicalBody);
  });

  it('renders hardened #cloud-config pre-filled with server, token via env, CA SHA-256, and node name', () => {
    const yaml = buildCloudInitSnippet({
      serverUrl: 'tls://tunnel.example.com:9443',
      token: 'wgj_test_example_token',
      caSha256: SAMPLE_CA,
      nodeName: 'edge-eu-01',
    });

    expect(yaml.startsWith('#cloud-config\n')).toBe(true);
    expect(yaml).toContain('  - sudo');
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
    expect(yaml).not.toContain('TMPDIR=');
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
      nodeName: "edge'1\ninjected: true\u2028more",
    });

    expect(yaml).toContain("WAYGATE_JOIN_TOKEN='tok'\\''with$(cmd)'");
    expect(yaml).toContain("--name 'edge'\\''1 injected: true more'");
    expect(yaml).not.toMatch(/^injected:/m);
  });
});
