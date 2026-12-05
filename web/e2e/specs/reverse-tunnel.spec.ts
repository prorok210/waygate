import { execFile, spawn, type ChildProcess } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { promisify } from 'node:util';
import type { Page } from '@playwright/test';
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

function parseJoinCommandFlags(cmd: string): {
  server: string;
  token: string;
  caSha256: string;
  name?: string;
} {
  const extract = (flag: string): string => {
    const match = cmd.match(new RegExp(`--${flag}\\s+['"]?([^\\s'"]+)['"]?`));
    return match?.[1] ?? '';
  };
  return {
    server: extract('server'),
    token: extract('token'),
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
      `mTLS ${isolated.agentAddr}`,
    );

    // Open AddNodeDrawer: when agent_tunnel_listen is enabled, Reverse Tunnel mode is selected by default.
    await page.getByRole('button', { name: 'Add Node' }).click();
    await expect(page.getByTestId('reverse-tunnel-join-section')).toBeVisible();

    const reverseNodeName = uniqueSuffix('rev-edge');
    await page.locator('#reverse-join-node-name').fill(reverseNodeName);
    await page.getByTestId('generate-join-command-btn').click();

    const commandBox = page.getByTestId('reverse-join-command-box');
    await expect(commandBox).toBeVisible();
    await expect(page.getByTestId('reverse-join-command-text')).toContainText('waygate-agent join');
    await expect(page.getByTestId('reverse-join-command-text')).toContainText('--ca-sha256');

    // Toggle to Cloud-Init output and verify pre-filled #cloud-config snippet (non-root, no --token CLI arg).
    await commandBox.getByRole('radio', { name: 'Cloud-Init' }).click();
    const cloudInitPre = page.getByTestId('reverse-join-command-text');
    await expect(cloudInitPre).toHaveAttribute('data-format', 'cloud-init');
    await expect(cloudInitPre).toContainText('#cloud-config');
    await expect(cloudInitPre).toContainText('WAYGATE_JOIN_TOKEN=');
    await expect(cloudInitPre).toContainText('sudo -u waygate-agent');
    await expect(cloudInitPre).toContainText(`--name '${reverseNodeName}'`);
    await expect(cloudInitPre).toContainText('ReadOnlyPaths=/etc/waygate-agent');
    await expect(cloudInitPre).toContainText('SHA256SUMS');
    const cloudInitRaw = (await cloudInitPre.textContent()) ?? '';
    expect(cloudInitRaw).not.toContain('--token ');
    await expect(page.getByTestId('copy-join-command-btn')).toContainText('Copy cloud-init');

    // Switch back to CLI output before revoking.
    await commandBox.getByRole('radio', { name: 'CLI' }).click();
    await expect(cloudInitPre).toHaveAttribute('data-format', 'cli');
    await expect(cloudInitPre).toContainText('waygate-agent join');

    // Revoke first token and verify command box clears cleanly.
    await page.getByTestId('revoke-join-token-btn').click();
    await expect(commandBox).toBeHidden();

    // Generate a fresh token and enroll a real waygate-agent process via `join` + `serve`.
    await page.getByTestId('generate-join-command-btn').click();
    await expect(commandBox).toBeVisible();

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
      '--token',
      flags.token,
      '--ca-sha256',
      flags.caSha256,
      '--name',
      reverseNodeName,
      '--data-dir',
      agentDataDir,
    ];
    await execFileAsync(agentBin, joinArgs, { cwd: REPO_ROOT, timeout: 15_000 });

    const agentConfigPath = path.join(agentDataDir, 'agent.json');
    expect(fs.existsSync(agentConfigPath)).toBe(true);

    let agentChild: ChildProcess | null = null;
    try {
      agentChild = spawn(agentBin, ['serve', '--config', agentConfigPath], {
        cwd: REPO_ROOT,
        stdio: ['ignore', 'pipe', 'pipe'],
      });

      // Close drawer and wait for the enrolled reverse-tunnel node to show as Connected in NodesTable.
      await page.getByRole('button', { name: 'Done' }).click();

      let reverseNodeId = 0;
      await expect
        .poll(
          async () => {
            const listRes = await api.get<{
              items: Array<{
                id: number;
                name: string;
                connection_mode?: string;
                tunnel?: { connected?: boolean; transport?: string };
              }>;
            }>('/api/v1/nodes');
            const found = listRes.items.find((n) => n.name === reverseNodeName);
            if (found) reverseNodeId = found.id;
            return Boolean(found && found.connection_mode === 'reverse' && found.tunnel?.connected === true);
          },
          { timeout: 15_000, intervals: [250, 500, 500] },
        )
        .toBe(true);

      await page.reload();
      const table = page.locator('table');
      await expect(table.getByRole('link', { name: reverseNodeName })).toBeVisible();
      await expect(table.getByTestId(`node-conn-mode-${reverseNodeId}`)).toContainText('mTLS');
      await expect(table.getByTestId(`node-endpoints-${directNode.id}`)).toContainText(
        `mTLS ${isolated.agentAddr}`,
      );

      // Navigate to NodeDetailPage for both reverse and direct nodes and verify NodeDetailHeader badges.
      await page.goto(`${isolated.baseURL}/nodes/${reverseNodeId}`);
      await expect(page.getByTestId(`node-conn-mode-${reverseNodeId}`)).toContainText('Reverse · mTLS');
      await expect(page.getByTestId(`node-tunnel-uptime-${reverseNodeId}`)).toBeVisible();

      // Edit the reverse-tunnel node in Chains & Topology tab (agent_addr is empty; must save cleanly!).
      await page.getByRole('tab', { name: /Chains|Topology/i }).click();
      await page.locator('#topo-ipv4').fill(RFC_NODES.beta.public_ipv4);
      await page.getByRole('button', { name: /Save Settings/i }).click();
      await expect(page.getByText(/Settings saved/i)).toBeVisible({ timeout: 10_000 });
      await page.reload();
      await page.getByRole('tab', { name: /Chains|Topology/i }).click();
      await expect(page.locator('#topo-ipv4')).toHaveValue(RFC_NODES.beta.public_ipv4);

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
      await expect(page.getByTestId('reverse-tunnel-join-section')).toBeVisible();
      await page.getByTestId('generate-join-command-btn').click();
      await expect(page.getByTestId('reverse-join-command-box')).toBeVisible();
      await page.getByTestId('reverse-join-command-box').getByRole('radio', { name: 'Cloud-Init' }).click();
      await expect(page.getByTestId('reverse-join-command-text')).toContainText('#cloud-config');
      await expect(page.getByTestId('copy-join-command-btn')).toContainText('Копировать cloud-init');
      const drawerOverflow = await page.evaluate(
        () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
      );
      expect(drawerOverflow).toBe(false);
      await page.getByTestId('revoke-join-token-btn').click();
      await page.evaluate(() => {
        window.localStorage.setItem('waygate.lang', 'en');
      });
      await page.setViewportSize({ width: 1280, height: 800 });

      await page.goto(`${isolated.baseURL}/nodes/${directNode.id}`);
      await expect(page.getByTestId(`node-conn-mode-${directNode.id}`)).toContainText('Direct');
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
