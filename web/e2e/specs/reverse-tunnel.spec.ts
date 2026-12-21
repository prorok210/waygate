import { execFile, spawn, type ChildProcess } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { promisify } from 'node:util';
import type { Page } from '@playwright/test';
import { expectToast } from '../fixtures/auth';
import { RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import {
  ApiTestClient,
  apiSeed,
  ensureWaygateAgentBinary,
  expect,
  loginViaAPI,
  REPO_ROOT,
  test,
} from '../fixtures/waygated-harness';

const execFileAsync = promisify(execFile);

async function openAuthedPage(
  page: Page,
  baseURL: string,
  username: string,
  password: string,
  urlPath: string,
) {
  const api = new ApiTestClient(baseURL);
  await loginViaAPI(api, username, password);
  await page.context().addCookies(api.toPlaywrightCookies());
  await page.goto(`${baseURL}${urlPath}`);
  return api;
}

function unquoteShellToken(raw: string): string {
  if (raw.startsWith("'") && raw.endsWith("'")) {
    return raw.slice(1, -1).replaceAll(`'"'"'`, "'");
  }
  return raw;
}

function parseJoinCommandFlags(cmd: string): {
  server: string;
  token: string;
  caSha256: string;
  name?: string;
} {
  const tokenMatch = cmd.match(/WAYGATE_JOIN_TOKEN=('(?:[^']|'"'"')*'|[^\s]+)/);
  const extract = (flag: string): string => {
    const match = cmd.match(new RegExp(`--${flag}\\s+('(?:[^']|'"'"')*'|[^\\s]+)`));
    return match?.[1] ? unquoteShellToken(match[1]) : '';
  };
  return {
    server: extract('server'),
    token: tokenMatch?.[1] ? unquoteShellToken(tokenMatch[1]) : '',
    caSha256: extract('ca-sha256'),
    name: extract('name') || undefined,
  };
}

test.describe('Reverse Tunnel Onboarding & Mixed Cluster (#196)', () => {
  test('generates and revokes join command in UI, enrolls real waygate-agent over reverse tunnel, and renders mixed-cluster status', async ({
    startIsolated,
    page,
  }) => {
    test.setTimeout(90_000);
    const agentBin = await ensureWaygateAgentBinary();
    const isolated = await startIsolated({ withReverseTunnel: true });

    const consoleErrors: string[] = [];
    const pageErrors: string[] = [];
    page.on('console', (msg) => {
      if (msg.type() === 'error') {
        if (
          msg.text() ===
            'Failed to load resource: the server responded with a status of 401 (Unauthorized)' &&
          msg.location().url.endsWith('/api/v1/auth/me')
        ) {
          return;
        }
        consoleErrors.push(msg.text());
      }
    });
    page.on('pageerror', (err) => pageErrors.push(err.message));

    const api = await openAuthedPage(
      page,
      isolated.baseURL,
      isolated.adminCredentials.username,
      isolated.adminCredentials.password,
      '/nodes',
    );

    // Seed a legacy direct node so we verify mixed-cluster rendering alongside reverse tunnel.
    const directNode = await apiSeed.createNode(api, isolated.agentAddr, {
      name: uniqueSuffix('direct-legacy'),
      core_type: 'none',
      wg_ip: RFC_NODES.alpha.wg_ip,
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      enabled: true,
    });

    await page.reload();
    await expect(page.getByTestId(`node-endpoints-${directNode.id}`)).toContainText(
      RFC_NODES.alpha.public_ipv4,
    );
    await expect(page.getByTestId(`node-endpoints-${directNode.id}`)).not.toContainText('mTLS');
    await expect(page.getByTestId(`node-conn-mode-${directNode.id}`)).toContainText('mTLS');
    await expect(page.getByTestId(`node-conn-mode-${directNode.id}`)).toContainText(isolated.agentAddr);

    // Open AddNodeDrawer: when agent_tunnel_listen is enabled, Reverse Tunnel mode is selected by default.
    await page.getByRole('button', { name: 'Add Node' }).click();
    const joinSection = page.getByTestId('reverse-tunnel-join-section');
    await expect(joinSection).toBeVisible();
    await expect(joinSection).toContainText('encrypted reverse tunnel');
    await expect(joinSection).not.toContainText(/yamux|mTLS 1\.3/i);

    const reverseNodeName = uniqueSuffix('rev-edge');
    await page.locator('#reverse-join-node-name').fill(reverseNodeName);
    await page.getByTestId('generate-join-command-btn').click();

    // Generating closes the creation dialog and opens the dedicated Node Join Command modal.
    const commandBox = page.getByTestId('reverse-join-command-box');
    await expect(commandBox).toBeVisible();
    await expect(joinSection).toBeHidden();
    await expect(page.getByTestId('reverse-join-command-text')).toContainText('install-agent.sh');
    await expect(page.getByTestId('reverse-join-command-text')).toContainText('WAYGATE_JOIN_TOKEN=');
    await expect(page.getByTestId('reverse-join-command-text')).toContainText('--ca-sha256');
    await expect(page.getByTestId('reverse-join-command-text')).not.toContainText('--token');
    await expect(commandBox).toContainText('Single-use token. The node generates its key locally');
    await expect(commandBox).not.toContainText(/SHA-256|\bCSR\b/);

    const manualToggle = page.getByTestId('toggle-manual-join-command-btn');
    await expect(manualToggle).toHaveAttribute('aria-expanded', 'false');
    await manualToggle.click();
    await expect(manualToggle).toHaveAttribute('aria-expanded', 'true');
    await expect(page.getByTestId('manual-join-command-text')).toContainText('waygate-agent join');
    await expect(page.getByTestId('manual-join-command-text')).toContainText('WAYGATE_JOIN_TOKEN=');
    await expect(page.getByTestId('manual-join-command-text')).not.toContainText('--token');

    // Revoke first token and verify Node Join Command dialog closes cleanly.
    await page.getByTestId('revoke-join-token-btn').click();
    await expect(commandBox).toBeHidden();

    // Re-open Add Node, configure onboarding presets (Host Label & Public Hostname), generate a fresh token,
    // and enroll a real waygate-agent process via `join` + `serve`.
    await page.getByRole('button', { name: 'Add Node' }).click();
    await expect(joinSection).toBeVisible();
    await page.locator('#reverse-join-node-name').fill(reverseNodeName);
    await page.getByTestId('node-settings-toggle').click();
    await page.locator('#add-node-label-base').fill('EU Reverse');
    await page.locator('#add-node-domain').fill(`${reverseNodeName}.example.com`);
    await page.getByTestId('generate-join-command-btn').click();
    await expect(commandBox).toBeVisible();
    await expect(page.getByTestId('reverse-join-preset-summary')).toContainText('EU Reverse');
    await expect(page.getByTestId('reverse-join-preset-summary')).toContainText(
      `${reverseNodeName}.example.com`,
    );

    const joinCmdText = (await page.getByTestId('reverse-join-command-text').textContent()) ?? '';
    const flags = parseJoinCommandFlags(joinCmdText);
    expect(flags.server).toContain('tls://127.0.0.1:');
    expect(flags.token.length).toBeGreaterThan(10);
    expect(flags.caSha256).toMatch(/^[0-9a-f]{64}$/i);

    const agentDataDir = path.join(isolated.metadata.runDir, 'reverse-agent');
    fs.mkdirSync(agentDataDir, { recursive: true, mode: 0o700 });

    const joinArgs = [
      'join',
      '--server',
      flags.server,
      '--ca-sha256',
      flags.caSha256,
      '--name',
      flags.name ?? reverseNodeName,
      '--data-dir',
      agentDataDir,
    ];
    await execFileAsync(agentBin, joinArgs, {
      cwd: REPO_ROOT,
      timeout: 15_000,
      env: { ...process.env, WAYGATE_JOIN_TOKEN: flags.token },
    });

    const agentConfigPath = path.join(agentDataDir, 'agent.json');
    expect(fs.existsSync(agentConfigPath)).toBe(true);

    let agentChild: ChildProcess | null = null;
    try {
      agentChild = spawn(agentBin, ['serve', '--config', agentConfigPath], {
        cwd: REPO_ROOT,
        stdio: ['ignore', 'pipe', 'pipe'],
      });

      // Close Node Join Command dialog and wait for the enrolled reverse-tunnel node to show as Connected.
      await page.getByRole('button', { name: 'Done' }).click();

      let reverseNodeId = 0;
      let enrolledHostLabel = '';
      let enrolledPublicDomain = '';
      await expect
        .poll(
          async () => {
            const listRes = await api.get<{
              items: Array<{
                id: number;
                name: string;
                host_label_base?: string;
                public_domain?: string;
                connection_mode?: string;
                tunnel?: { connected?: boolean; transport?: string };
              }>;
            }>('/api/v1/nodes');
            const found = listRes.items.find((n) => n.name === reverseNodeName);
            if (found) {
              reverseNodeId = found.id;
              enrolledHostLabel = found.host_label_base ?? '';
              enrolledPublicDomain = found.public_domain ?? '';
            }
            return Boolean(found && found.connection_mode === 'reverse' && found.tunnel?.connected === true);
          },
          { timeout: 15_000, intervals: [250, 500, 500] },
        )
        .toBe(true);

      // Verify One-Command onboarding presets were persisted atomically during agent enrollment.
      expect(enrolledHostLabel).toBe('EU Reverse');
      expect(enrolledPublicDomain).toBe(`${reverseNodeName}.example.com`);

      await page.reload();
      const table = page.locator('table');
      await expect(table.getByRole('link', { name: reverseNodeName })).toBeVisible();
      await expect(table.getByTestId(`node-conn-mode-${reverseNodeId}`)).toContainText('mTLS');
      await expect(table.getByTestId(`node-conn-mode-${directNode.id}`)).toContainText('mTLS');
      await expect(table.getByTestId(`node-conn-mode-${directNode.id}`)).toContainText(isolated.agentAddr);

      // Navigate to NodeDetailPage for both reverse and direct nodes and verify NodeDetailHeader badges.
      await page.goto(`${isolated.baseURL}/nodes/${reverseNodeId}`);
      await expect(page.getByTestId(`node-conn-mode-${reverseNodeId}`)).toContainText('Reverse · mTLS');
      await expect(page.getByTestId(`node-tunnel-uptime-${reverseNodeId}`)).toBeVisible();

      // Edit the reverse-tunnel node via EditNodeDrawer (agent_addr is empty; must save cleanly!).
      await page.getByTestId('node-edit-button').click();
      await expect(page.getByTestId('node-host-network-settings')).toBeVisible();
      await page.locator('#edit-node-ipv4').fill(RFC_NODES.beta.public_ipv4);
      await page.getByTestId('edit-node-save-btn').click();
      await expectToast(page, /settings saved/i, { timeout: 10_000 });
      await page.reload();
      await page.getByTestId('node-edit-button').click();
      await expect(page.locator('#edit-node-ipv4')).toHaveValue(RFC_NODES.beta.public_ipv4);
      await page.keyboard.press('Escape');

      // Verify Russian locale + narrow mobile viewport (390x844) has zero horizontal overflow
      // on NodeDetailHeader and AddNodeDrawer (both Reverse Tunnel and Direct tabs).
      await page.setViewportSize({ width: 390, height: 844 });
      await page.evaluate(() => {
        window.localStorage.setItem('waygate.lang', 'ru');
      });
      await page.reload();
      await expect(page.getByTestId(`node-conn-mode-${reverseNodeId}`)).toBeVisible();
      const detailOverflow = await page.evaluate(
        () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
      );
      expect(detailOverflow).toBe(false);

      await page.goto(`${isolated.baseURL}/nodes`);
      await page.getByRole('button', { name: /Добавить узел|Add Node/i }).click();
      const ruJoinSection = page.getByTestId('reverse-tunnel-join-section');
      await expect(ruJoinSection).toBeVisible();
      await expect(ruJoinSection).toContainText('зашифрованному обратному туннелю');
      await expect(ruJoinSection).not.toContainText(/yamux|mTLS 1\.3/i);
      const drawerOverflow = await page.evaluate(
        () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
      );
      expect(drawerOverflow).toBe(false);

      // Generate token in RU mobile viewport to verify post-generation reverseOneTimeNote copy and layout.
      await page.getByTestId('generate-join-command-btn').click();
      const ruCommandBox = page.getByTestId('reverse-join-command-box');
      await expect(ruCommandBox).toBeVisible();
      await expect(ruCommandBox).toContainText('Одноразовый токен. Узел локально создаст ключ');
      await expect(ruCommandBox).not.toContainText(/SHA-256|\bCSR\b/);
      await page.getByTestId('toggle-manual-join-command-btn').click();
      await expect(page.getByTestId('manual-join-command-text')).toContainText('waygate-agent join');
      const drawerGeneratedOverflow = await page.evaluate(
        () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
      );
      expect(drawerGeneratedOverflow).toBe(false);
      await page.getByTestId('revoke-join-token-btn').click();
      await expect(ruCommandBox).toBeHidden();

      await page.evaluate(() => {
        window.localStorage.setItem('waygate.lang', 'en');
      });
      await page.setViewportSize({ width: 1280, height: 800 });

      await page.goto(`${isolated.baseURL}/nodes/${directNode.id}`);
      await expect(page.getByTestId(`node-conn-mode-${directNode.id}`)).toContainText('mTLS');
      await expect(page.getByTestId(`node-conn-mode-${directNode.id}`)).toContainText(isolated.agentAddr);
    } finally {
      if (agentChild && agentChild.exitCode === null) {
        agentChild.kill('SIGTERM');
        await new Promise<void>((resolve) => {
          const timer = setTimeout(() => {
            try {
              agentChild?.kill('SIGKILL');
            } catch {
              // already exited
            }
            resolve();
          }, 3_000);
          agentChild?.once('exit', () => {
            clearTimeout(timer);
            resolve();
          });
        });
      }
    }

    expect(consoleErrors).toEqual([]);
    expect(pageErrors).toEqual([]);
  });
});
