import { execFile, spawn, type ChildProcess } from 'node:child_process';
import fs from 'node:fs';
import https from 'node:https';
import net from 'node:net';
import path from 'node:path';
import { promisify } from 'node:util';
import type { Page } from '@playwright/test';
import { uniqueSuffix } from '../fixtures/test-data';
import {
  ApiTestClient,
  apiSeed,
  ensureWaygateAgentBinary,
  expect,
  expectToast,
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

async function reserveLoopbackPort(): Promise<number> {
  return new Promise<number>((resolve, reject) => {
    const srv = net.createServer();
    srv.on('error', reject);
    srv.listen(0, '127.0.0.1', () => {
      const addr = srv.address();
      if (!addr || typeof addr === 'string') {
        srv.close(() => reject(new Error('Failed to reserve loopback port')));
        return;
      }
      const { port } = addr;
      srv.close((err) => {
        if (err) reject(err);
        else resolve(port);
      });
    });
  });
}

async function generateEphemeralMirrorCert(
  dir: string,
  domain: string,
): Promise<{ certPEM: string; keyPEM: string }> {
  const keyPath = path.join(dir, `${domain}.key`);
  const certPath = path.join(dir, `${domain}.crt`);
  await execFileAsync(
    'openssl',
    [
      'req',
      '-x509',
      '-newkey',
      'ec',
      '-pkeyopt',
      'ec_paramgen_curve:P-256',
      '-nodes',
      '-days',
      '30',
      '-subj',
      `/CN=${domain}`,
      '-addext',
      `subjectAltName=DNS:${domain}`,
      '-keyout',
      keyPath,
      '-out',
      certPath,
    ],
    { timeout: 15_000 },
  );
  return {
    certPEM: fs.readFileSync(certPath, 'utf8'),
    keyPEM: fs.readFileSync(keyPath, 'utf8'),
  };
}

function fetchViaMirrorTLS(
  port: number,
  serverName: string,
  caPEM: string,
  requestPath: string,
): Promise<{ status: number; body: string }> {
  return new Promise((resolve, reject) => {
    const req = https.request(
      {
        host: '127.0.0.1',
        port,
        path: requestPath,
        method: 'GET',
        servername: serverName,
        ca: caPEM,
        rejectUnauthorized: true,
        headers: { Host: `${serverName}:${port}` },
      },
      (res) => {
        const chunks: Buffer[] = [];
        res.on('data', (chunk: Buffer) => chunks.push(chunk));
        res.on('end', () => {
          resolve({
            status: res.statusCode ?? 0,
            body: Buffer.concat(chunks).toString('utf8'),
          });
        });
      },
    );
    req.setTimeout(5_000, () => {
      req.destroy(new Error(`HTTPS request timed out: ${requestPath}`));
    });
    req.on('error', reject);
    req.end();
  });
}

async function expectListenerClosed(port: number, serverName: string, caPEM: string): Promise<void> {
  await expect
    .poll(
      async () => {
        try {
          await fetchViaMirrorTLS(port, serverName, caPEM, '/healthz');
          return false;
        } catch {
          return true;
        }
      },
      { timeout: 10_000, intervals: [200, 300, 500] },
    )
    .toBe(true);
}

async function closeDrawerDiscardingIfDirty(page: Page): Promise<void> {
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
  const discardBtn = page.getByRole('button', { name: /Discard changes/i });
  if (await discardBtn.isVisible({ timeout: 500 }).catch(() => false)) {
    await discardBtn.click();
  }
  await expect(page.getByRole('dialog')).toHaveCount(0);
}

test.describe('Managed Subscription Mirrors (#216)', () => {
  test('deploys HTTPS mirror on real reverse agent, manages settings zones, edits via row click, toggles, deletes, and renders RU/mobile cleanly', async ({
    startIsolated,
    page,
  }) => {
    test.setTimeout(120_000);
    const agentBin = await ensureWaygateAgentBinary(false);
    const isolated = await startIsolated({ withReverseTunnel: true });

    const consoleErrors: string[] = [];
    const pageErrors: string[] = [];
    page.on('console', (msg) => {
      if (msg.type() === 'error') {
        const txt = msg.text();
        if (
          txt === 'Failed to load resource: the server responded with a status of 401 (Unauthorized)' &&
          msg.location().url.endsWith('/api/v1/auth/me')
        ) {
          return;
        }
        // Offline E2E Cloudflare token fails live zone listing before falling back to manual zone binding
        if (
          txt.startsWith('Failed to load resource: the server responded with a status of') &&
          msg.location().url.includes('/api/v1/providers/zones')
        ) {
          return;
        }
        consoleErrors.push(txt);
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

    // Seed cluster baseline (direct xray node + chain + user + subscription token)
    const seeded = await apiSeed.seedClusterBaseline(api, isolated.agentAddr);

    // Enroll a real reverse-tunnel node via UI Join command + real waygate-agent process
    await page.getByRole('button', { name: 'Add Node' }).click();
    const reverseNodeName = uniqueSuffix('rev-mirror');
    await page.locator('#reverse-join-node-name').fill(reverseNodeName);
    await page.getByTestId('generate-join-command-btn').click();
    await expect(page.getByTestId('reverse-join-command-text')).toContainText('install-agent.sh');
    await expect(page.getByTestId('reverse-join-command-text')).toContainText('WAYGATE_JOIN_TOKEN=');
    await expect(page.getByTestId('reverse-join-command-text')).not.toContainText('--token');
    const joinCmdText = (await page.getByTestId('reverse-join-command-text').textContent()) ?? '';
    const flags = parseJoinCommandFlags(joinCmdText);

    const agentDataDir = path.join(isolated.metadata.runDir, 'mirror-agent');
    fs.mkdirSync(agentDataDir, { recursive: true, mode: 0o700 });

    await execFileAsync(
      agentBin,
      [
        'join',
        '--server',
        flags.server,
        '--ca-sha256',
        flags.caSha256,
        '--name',
        flags.name ?? reverseNodeName,
        '--data-dir',
        agentDataDir,
      ],
      {
        cwd: REPO_ROOT,
        timeout: 15_000,
        env: { ...process.env, WAYGATE_JOIN_TOKEN: flags.token },
      },
    );

    // Pin mirror listener host to loopback for sandboxed E2E execution.
    const agentConfigPath = path.join(agentDataDir, 'agent.json');
    const agentCfg = JSON.parse(fs.readFileSync(agentConfigPath, 'utf8')) as Record<string, unknown>;
    agentCfg.mirror_listen_host = '127.0.0.1';
    fs.writeFileSync(agentConfigPath, JSON.stringify(agentCfg, null, 2), { mode: 0o600 });

    let agentChild: ChildProcess | null = null;
    let agentLogs = '';
    try {
      agentChild = spawn(agentBin, ['serve', '--config', agentConfigPath], {
        cwd: REPO_ROOT,
        stdio: ['ignore', 'pipe', 'pipe'],
      });
      agentChild.stdout?.on('data', (chunk: Buffer) => {
        agentLogs += chunk.toString('utf8');
      });
      agentChild.stderr?.on('data', (chunk: Buffer) => {
        agentLogs += chunk.toString('utf8');
      });
      await page.getByRole('button', { name: 'Done' }).click();

      let reverseNodeId = 0;
      await expect
        .poll(
          async () => {
            if (agentChild && agentChild.exitCode !== null) {
              throw new Error(`waygate-agent exited early (${agentChild.exitCode}): ${agentLogs}`);
            }
            const listRes = await api.get<{
              items: Array<{
                id: number;
                name: string;
                connection_mode?: string;
                tunnel?: { connected?: boolean };
              }>;
            }>('/api/v1/nodes');
            const found = listRes.items.find((n) => n.name === reverseNodeName);
            if (found) reverseNodeId = found.id;
            return Boolean(found && found.connection_mode === 'reverse' && found.tunnel?.connected);
          },
          { timeout: 15_000, intervals: [250, 500, 500] },
        )
        .toBe(true);

      // Direct node keeps clean 5 tabs and hides Make Subscription Mirror action
      await page.goto(`${isolated.baseURL}/nodes/${seeded.node.id}`);
      await expect(page.getByRole('tab', { name: 'Overview' })).toBeVisible();
      await expect(page.getByRole('tab', { name: /Mirrors/i })).toHaveCount(0);
      await expect(page.getByTestId('node-make-mirror-button')).toHaveCount(0);

      // Reverse node keeps clean 5 tabs and exposes Make Subscription Mirror header action
      await page.goto(`${isolated.baseURL}/nodes/${reverseNodeId}`);
      await expect(page.getByRole('tab', { name: /Mirrors/i })).toHaveCount(0);
      await page.getByTestId('node-make-mirror-button').click();

      const mirrorDomain = `${uniqueSuffix('sub-m1')}.example.com`;
      const mirrorPort = await reserveLoopbackPort();
      const editPort = await reserveLoopbackPort();
      const certDir = path.join(isolated.metadata.runDir, 'mirror-certs');
      fs.mkdirSync(certDir, { recursive: true, mode: 0o700 });
      const { certPEM, keyPEM } = await generateEphemeralMirrorCert(certDir, mirrorDomain);

      await page.locator('#mirror-domain').fill(mirrorDomain);
      await page.getByTestId('mirror-advanced-toggle').click();
      // On a core_type=none reverse node, Create defaults to Dedicated on :443.
      // Auto-preflight fires automatically and surfaces CAP_NET_BIND_SERVICE hint on unprivileged E2E agent.
      await expect(page.locator('#mirror-listen-mode')).toContainText(/Dedicated/i);
      await expect(page.locator('#mirror-listen-port')).toHaveValue('443');
      await expect(page.locator('#mirror-listen-port')).toBeEnabled();
      const preflightResult = page.getByTestId('mirror-preflight-result');
      await expect(preflightResult).toBeVisible({ timeout: 10_000 });
      await expect(preflightResult).toContainText('Tunnel online');

      // Switch to Custom PEM and an unprivileged loopback port in E2E sandbox
      await page.locator('#mirror-tls-mode').click();
      await page.getByRole('option', { name: /Custom PEM/i }).click();
      await page.locator('#mirror-listen-port').fill(String(mirrorPort));
      await page.locator('#mirror-cert-pem').fill(certPEM);
      await page.locator('#mirror-key-pem').fill(keyPEM);
      await page.getByTestId('mirror-submit-button').click();

      const expectedOrigin = `https://${mirrorDomain}:${mirrorPort}`;
      await expectToast(page, /Mirror created/i, { timeout: 15_000 });

      // Verify real HTTPS SNI listener on waygate-agent serves healthz + subscription formats over reverse yamux
      await expect
        .poll(
          async () => {
            try {
              const res = await fetchViaMirrorTLS(mirrorPort, mirrorDomain, certPEM, '/healthz');
              return res.status;
            } catch {
              return 0;
            }
          },
          { timeout: 10_000, intervals: [200, 300, 500] },
        )
        .toBe(200);

      const subToken = seeded.subscription.sub_token;
      const vlessRes = await fetchViaMirrorTLS(
        mirrorPort,
        mirrorDomain,
        certPEM,
        `/sub/${subToken}?format=vless`,
      );
      expect(vlessRes.status).toBe(200);
      expect(Buffer.from(vlessRes.body, 'base64').toString('utf8')).toContain('vless://');

      for (const tc of [
        { format: 'singbox', marker: '"outbounds"' },
        { format: 'clash', marker: 'proxies:' },
        { format: 'html', marker: '<!DOCTYPE html>' },
      ]) {
        const res = await fetchViaMirrorTLS(
          mirrorPort,
          mirrorDomain,
          certPEM,
          `/sub/${subToken}?format=${tc.format}`,
        );
        expect(res.status).toBe(200);
        expect(res.body).toContain(tc.marker);
      }

      // Admin API route MUST return 404 through mirror listener
      const adminLeak = await fetchViaMirrorTLS(mirrorPort, mirrorDomain, certPEM, '/api/v1/nodes');
      expect(adminLeak.status).toBe(404);

      // Nodes table displays mirror indicator for reverse node (clickable -> /subscriptions?tab=mirrors) and row menu action
      await page.goto(`${isolated.baseURL}/nodes`);
      const nodesTable = page.locator('table');
      const revRow = nodesTable.locator('tr', { hasText: reverseNodeName });
      const indicator = revRow.getByTestId('node-mirror-indicator');
      await expect(indicator).toContainText('/1');
      const directRow = nodesTable.locator('tr', { hasText: seeded.node.name });
      await expect(directRow.getByTestId('node-mirror-indicator')).toHaveCount(0);

      await revRow.locator('[data-testid^="node-actions-menu-"]').click();
      const revMirrorBtn = page.getByRole('menuitem', { name: 'Make Subscription Mirror', exact: true });
      await expect(revMirrorBtn).toBeVisible();
      await expect(revMirrorBtn).toBeEnabled();
      await page.keyboard.press('Escape');

      await directRow.locator('[data-testid^="node-actions-menu-"]').click();
      const directMirrorBtn = page.getByRole('menuitem', {
        name: 'Make Subscription Mirror',
        exact: true,
      });
      await expect(directMirrorBtn).toBeVisible();
      await expect(directMirrorBtn).toHaveAttribute('aria-disabled', 'true');
      await expect(directMirrorBtn).toHaveAttribute('title', /reverse-tunnel/i);
      await page.keyboard.press('Escape');

      await indicator.click();
      await expect(page).toHaveURL(/\/subscriptions\?tab=mirrors/);
      const mirrorsTable = page.locator('table');
      await expect(mirrorsTable).toContainText(expectedOrigin);

      // Manual healthcheck button (inline, no 3-dots menu)
      await mirrorsTable.getByRole('button', { name: `Check ${mirrorDomain}` }).click();
      await expectToast(page, /Healthcheck completed/i, { timeout: 10_000 });

      // Switch to Manual URLs segment: adding a URL saves immediately with no duplicate Save button
      await page.getByRole('radio', { name: /Manual URLs \(0\)/i }).click();
      const extUrl = 'https://cdn-e2e.example.com';
      await page.locator('#mirrors-external-sub-mirror-urls').fill(extUrl);
      await page.getByTestId('add-external-mirror-url-button').click();
      await expectToast(page, /General settings saved/i, { timeout: 10_000 });
      await expect(page.getByTestId('external-mirror-url-list')).toContainText(extUrl);
      await expect(page.getByRole('radio', { name: /Manual URLs \(1\)/i })).toBeVisible();

      // Subscription JSON via mirror includes the external manual URL
      const jsonRes = await fetchViaMirrorTLS(
        mirrorPort,
        mirrorDomain,
        certPEM,
        `/sub/${subToken}?format=json`,
      );
      expect(jsonRes.status).toBe(200);
      expect(jsonRes.body).toContain(extUrl);

      // General settings no longer duplicates manual mirror URLs textarea; link leads back to Subscriptions -> Mirrors
      await page.goto(`${isolated.baseURL}/settings?tab=general`);
      await expect(page.locator('#general-sub-mirror-urls')).toHaveCount(0);
      await expect(page.getByRole('tab', { name: 'Mirrors' })).toHaveCount(0);
      await page.getByRole('link', { name: /Manage mirrors/i }).click();
      await expect(page).toHaveURL(/\/subscriptions\?tab=mirrors/);
      await expect(mirrorsTable).toContainText(expectedOrigin);

      // Click table row to open read-only detail drawer, transition to Edit, test Replace Cert cancel toggle and edit port without self-conflict
      await mirrorsTable.locator('tbody tr', { hasText: mirrorDomain }).click();
      await expect(page.getByTestId('mirror-detail-drawer')).toBeVisible();
      await page.getByTestId('mirror-detail-edit-button').click();
      await expect(page.getByRole('dialog')).toBeVisible();
      await page.getByTestId('mirror-replace-cert-button').click();
      await expect(page.locator('#mirror-cert-pem')).toBeVisible();
      await page.getByTestId('mirror-cancel-replace-cert-button').click();
      await expect(page.locator('#mirror-cert-pem')).toHaveCount(0);

      await page.locator('#mirror-listen-port').fill(String(editPort));
      await page.getByTestId('mirror-submit-button').click();

      const updatedOrigin = `https://${mirrorDomain}:${editPort}`;
      await expect(mirrorsTable).toContainText(updatedOrigin, { timeout: 10_000 });
      await expectListenerClosed(mirrorPort, mirrorDomain, certPEM);
      await expect
        .poll(
          async () => {
            try {
              const res = await fetchViaMirrorTLS(editPort, mirrorDomain, certPEM, '/healthz');
              return res.status;
            } catch {
              return 0;
            }
          },
          { timeout: 10_000, intervals: [200, 300, 500] },
        )
        .toBe(200);

      // Row overflow menu Disable stops HTTPS listener; Enable brings it back
      await mirrorsTable.getByRole('button', { name: `Mirror actions for ${mirrorDomain}` }).click();
      await page.getByRole('menuitem', { name: `Disable ${mirrorDomain}` }).click();
      await expectToast(page, 'Mirror disabled', { timeout: 10_000 });
      await expectListenerClosed(editPort, mirrorDomain, certPEM);

      await mirrorsTable.getByRole('button', { name: `Mirror actions for ${mirrorDomain}` }).click();
      await page.getByRole('menuitem', { name: `Enable ${mirrorDomain}` }).click();
      await expectToast(page, 'Mirror enabled', { timeout: 10_000 });
      await expect
        .poll(
          async () => {
            try {
              const res = await fetchViaMirrorTLS(editPort, mirrorDomain, certPEM, '/healthz');
              return res.status;
            } catch {
              return 0;
            }
          },
          { timeout: 10_000, intervals: [200, 300, 500] },
        )
        .toBe(200);

      // Verify Russian localization and mobile viewport 390x844 has zero horizontal overflow
      await page.setViewportSize({ width: 390, height: 844 });
      await page.evaluate(() => {
        window.localStorage.setItem('waygate.lang', 'ru');
      });
      await page.reload();
      await expect(page.getByRole('radio', { name: /Управляемые \(1\)/i })).toBeVisible();
      await expect(page.getByRole('radio', { name: /Внешние URL \(1\)/i })).toBeVisible();
      await page.getByRole('radio', { name: /Внешние URL \(1\)/i }).click();
      await expect(page.getByRole('heading', { name: 'Внешние / ручные URL зеркал' })).toBeVisible();
      const mobileOverflow = await page.evaluate(
        () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
      );
      expect(mobileOverflow).toBe(false);

      // Switch back to EN desktop for Subscriptions -> Mirrors -> Defaults & Zones, bound zone, and Stage 3 checks
      await page.evaluate(() => {
        window.localStorage.setItem('waygate.lang', 'en');
      });
      await page.setViewportSize({ width: 1280, height: 800 });
      await page.reload();

      // Node overview Associations card on reverse node lists the bound mirror, opens read-only detail drawer on click, transitions to edit drawer, and preserves 4-tab invariant
      await page.goto(`${isolated.baseURL}/nodes/${reverseNodeId}`);
      await expect(page.getByRole('tab', { name: /Mirrors/i })).toHaveCount(0);
      const nodeMirrorsCard = page.getByTestId('node-mirrors-card');
      await expect(nodeMirrorsCard).toBeVisible();
      await expect(nodeMirrorsCard).toContainText(mirrorDomain);
      await nodeMirrorsCard.getByRole('button', { name: mirrorDomain }).click();
      await expect(page.getByTestId('mirror-detail-drawer')).toBeVisible();
      await page.getByTestId('mirror-detail-edit-button').click();
      await expect(page.getByRole('dialog')).toBeVisible();
      await expect(page.locator('#mirror-listen-port')).toHaveValue(String(editPort));
      await page.keyboard.press('Escape');

      // Provision a real Cloudflare DNS provider via API and bind a DNS zone in Subscriptions -> Mirrors -> Defaults & Zones
      await apiSeed.createProvider(
        api,
        {
          name: 'cf-dns-e2e',
          kind: 'cloudflare',
          config: { api_token: 'example-cloudflare-e2e-token', zone_id: 'example-zone-001' },
        },
        isolated.adminCredentials.password,
      );
      await page.goto(`${isolated.baseURL}/providers`);
      await expect(page).toHaveURL(/\/settings\?tab=infrastructure&section=dns$/);
      await expect(page.getByRole('table').getByText('cf-dns-e2e')).toBeVisible({ timeout: 10_000 });

      // Legacy /settings?tab=mirrors bookmark redirects cleanly to Subscriptions -> Mirrors -> Defaults & Zones
      await page.goto(`${isolated.baseURL}/settings?tab=mirrors`);
      await expect(page).toHaveURL(/\/subscriptions\?tab=mirrors&section=defaults/);
      await expect(page.getByTestId('settings-mirror-defaults-tab')).toBeVisible();
      await page.getByTestId('toggle-zone-picker-button').click();
      await expect(page.locator('#mirror-manual-zone-name')).toBeVisible({ timeout: 10_000 });
      await page.locator('#mirror-manual-zone-name').fill('example.com');
      await page.locator('#mirror-manual-zone-id').fill('example-zone-001');
      await page.getByTestId('bind-manual-zone-button').click();
      await expect(page.getByTestId('bound-zone-row-example.com')).toBeVisible();
      await expect(page.getByTestId('mirror-subdomain-preview')).toContainText('.example.com');
      await page.getByRole('button', { name: 'Save Mirror Settings' }).click();
      await expectToast(page, /Mirror settings saved/i, { timeout: 10_000 });
      await page.reload();
      await expect(page.getByTestId('bound-zone-row-example.com')).toBeVisible();

      // Switch back to Managed segment in-place: defaults bar reflects the bound zone and Create Drawer pre-fills subdomain + ACME DNS-01
      await page.getByRole('radio', { name: /Managed \(\d+\)/i }).click();
      await expect(page.getByTestId('mirrors-defaults-bar')).toContainText('*.example.com');
      await expect(page.getByTestId('mirrors-defaults-bar')).toContainText('cf-dns-e2e');
      await expect(page.locator('body')).not.toContainText(/yamux/i);

      await page.getByTestId('add-mirror-button').click();
      const subdomainInput = page.locator('#mirror-subdomain');
      await expect(subdomainInput).toBeVisible();
      await page.getByTestId('mirror-advanced-toggle').click();
      const generatedSub = await subdomainInput.inputValue();
      expect(generatedSub).toMatch(/^[a-z0-9-]+$/);
      await expect(page.locator('#mirror-tls-mode')).toContainText(/ACME DNS-01/i);
      await expect(page.locator('#mirror-cert-pem')).toHaveCount(0);
      await expect(page.locator('#mirror-acme-provider')).toBeVisible();
      await expect(page.locator('#mirror-acme-email')).toBeVisible();
      await expect(page.getByTestId('mirror-auto-dns-checkbox')).toBeChecked();
      await expect(page.getByTestId('mirror-dns-proxied-checkbox')).toBeEnabled();

      // Auto-preflight on core_type=none Dedicated :443 surfaces CAP_NET_BIND_SERVICE drop-in snippet on unprivileged E2E agent
      await expect(page.locator('#mirror-listen-mode')).toContainText(/Dedicated/i);
      await expect(page.locator('#mirror-listen-port')).toBeEnabled();
      await expect(page.locator('#mirror-listen-port')).toHaveValue('443');
      const preflightPanel = page.getByTestId('mirror-preflight-result');
      await expect(preflightPanel).toBeVisible({ timeout: 10_000 });
      await expect(page.getByTestId('mirror-preflight-cap-dropin')).toContainText(
        'AmbientCapabilities=CAP_NET_BIND_SERVICE',
      );

      // Switching to ACME TLS-ALPN-01 keeps :443 locked and disables Cloudflare orange-cloud proxy
      await page.locator('#mirror-tls-mode').click();
      await page.getByRole('option', { name: /ACME TLS-ALPN-01/i }).click();
      await expect(page.locator('#mirror-listen-port')).toHaveValue('443');
      await expect(page.getByTestId('mirror-dns-proxied-checkbox')).toBeDisabled();

      // Switching to manual domain mode exposes full domain input and DNS Provider list
      await page.getByTestId('mirror-switch-manual-domain').click();
      await expect(page.locator('#mirror-domain')).toBeVisible();
      await page.locator('#mirror-tls-mode').click();
      await page.getByRole('option', { name: /ACME DNS-01/i }).click();
      await page.locator('#mirror-dns-provider').click();
      const cfOption = page.getByRole('option', { name: /cf-dns-e2e/i });
      await expect(cfOption).toBeVisible();
      await expect(cfOption).toContainText(/TXT supported/i);
      await page.keyboard.press('Escape');

      await closeDrawerDiscardingIfDirty(page);

      // Stage 3 smart auto-select & preflight hints on dedicated HAProxy and Xray(exit_sni_mux=false) reverse nodes
      const enrollReverseVariant = async (
        prefix: string,
        patchBody: Record<string, unknown>,
        configBody: Record<string, unknown>,
      ): Promise<{ id: number; name: string }> => {
        const nodeName = uniqueSuffix(prefix);
        const jt = await api.post<{
          token: string;
          server_url: string;
          ca_sha256: string;
        }>('/api/v1/node-join-tokens', { node_name: nodeName, ttl_minutes: 15 });
        const tmpAgentDir = path.join(isolated.metadata.runDir, `${nodeName}-agent`);
        fs.mkdirSync(tmpAgentDir, { recursive: true, mode: 0o700 });
        await execFileAsync(
          agentBin,
          [
            'join',
            '--server',
            jt.server_url,
            '--token',
            jt.token,
            '--ca-sha256',
            jt.ca_sha256,
            '--name',
            nodeName,
            '--data-dir',
            tmpAgentDir,
          ],
          { cwd: REPO_ROOT, timeout: 15_000 },
        );
        const listRes = await api.get<{ items: Array<{ id: number; name: string }> }>('/api/v1/nodes');
        const created = listRes.items.find((n) => n.name === nodeName);
        if (!created) {
          throw new Error(`Enrolled node ${nodeName} not found in /api/v1/nodes`);
        }
        await api.patch(`/api/v1/nodes/${created.id}`, patchBody);
        await api.put(`/api/v1/nodes/${created.id}/config`, configBody);
        return created;
      };

      const kp = await api.post<{ public_key: string; private_key: string }>(
        '/api/v1/nodes/reality-keygen',
        {},
      );
      const xrayNoMuxNode = await enrollReverseVariant(
        'rev-xray-nomux',
        {
          public_ipv4: '198.51.100.91',
          reality_public_key: kp.public_key,
          reality_private_key: kp.private_key,
        },
        {
          core_type: 'xray',
          core_config: {
            reality_mode: 'self_steal',
            reality_sni: 'www.example.com',
            reality_dest: 'www.example.com:443',
            direct_port: 8443,
            exit_sni_mux: false,
          },
          apply: false,
        },
      );
      const haRevNode = await enrollReverseVariant(
        'rev-haproxy',
        {
          public_ipv4: '198.51.100.92',
        },
        {
          core_type: 'haproxy',
          apply: false,
        },
      );
      await page.reload();
      await page.getByTestId('add-mirror-button').click();
      await expect(page.locator('#mirror-subdomain')).toBeVisible();
      await page.getByTestId('mirror-advanced-toggle').click();

      await page.locator('#mirror-node-id').click();
      await page.getByRole('option', { name: new RegExp(haRevNode.name) }).click();
      await expect(page.locator('#mirror-listen-mode')).toContainText(/Shared/i);
      await expect(page.locator('#mirror-listen-port')).toHaveValue('443');
      await expect(page.locator('#mirror-listen-port')).toBeDisabled();

      await page.locator('#mirror-node-id').click();
      await page.getByRole('option', { name: new RegExp(xrayNoMuxNode.name) }).click();
      await expect(page.locator('#mirror-listen-mode')).toContainText(/Dedicated/i);
      await expect(page.locator('#mirror-listen-port')).toHaveValue('8443');
      // agent_sni_mux option is removed; entering :443 on Xray node surfaces port conflict without CAP_NET_BIND_SERVICE drop-in
      await page.locator('#mirror-listen-mode').click();
      await expect(page.getByRole('option', { name: /Agent SNI Mux/i })).toHaveCount(0);
      await page.keyboard.press('Escape');
      await page.locator('#mirror-listen-port').fill('443');
      await expect(page.getByTestId('mirror-preflight-result')).toContainText(/occupied by Xray/i, {
        timeout: 10_000,
      });
      await expect(page.getByTestId('mirror-preflight-cap-dropin')).toHaveCount(0);
      await closeDrawerDiscardingIfDirty(page);

      await api.delete(`/api/v1/nodes/${xrayNoMuxNode.id}`);
      await api.delete(`/api/v1/nodes/${haRevNode.id}`);

      // Alerts Rules page includes seeded Stage 2 mirror rules and New Rule exposes mirror metrics
      await page.goto(`${isolated.baseURL}/alerts?tab=rules`);
      const alertsRulesTable = page.locator('table');
      await expect(alertsRulesTable).toContainText('Mirror down');
      await expect(alertsRulesTable).toContainText('Mirror TLS cert < 14d');
      await page.getByRole('button', { name: 'New Rule', exact: true }).first().click();
      await page.locator('#rule-metric').click();
      await expect(page.getByRole('option', { name: /Mirror Down/i })).toBeVisible();
      await expect(page.getByRole('option', { name: /Mirror TLS Cert Expiry/i })).toBeVisible();
      await page.keyboard.press('Escape');
      await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();

      // Back to Mirrors tab for the remainder of the lifecycle checks (row overflow Delete action)
      await page.goto(`${isolated.baseURL}/subscriptions?tab=mirrors`);

      await mirrorsTable.getByRole('button', { name: `Mirror actions for ${mirrorDomain}` }).click();
      await page.getByRole('menuitem', { name: `Delete ${mirrorDomain}` }).click();
      const confirmDialog = page.getByRole('alertdialog');
      await expect(confirmDialog).toBeVisible();
      await confirmDialog.getByRole('button', { name: 'Delete Mirror' }).click();
      await expect(page.getByTestId('settings-mirrors-tab')).not.toContainText(updatedOrigin, {
        timeout: 10_000,
      });
      await expect(page.getByText('No managed mirrors yet')).toBeVisible({ timeout: 10_000 });
      await expectListenerClosed(editPort, mirrorDomain, certPEM);

      expect(consoleErrors).toEqual([]);
      expect(pageErrors).toEqual([]);
    } finally {
      if (agentChild && agentChild.exitCode === null) {
        agentChild.kill('SIGTERM');
        await new Promise<void>((resolve) => {
          const timer = setTimeout(() => {
            try {
              agentChild?.kill('SIGKILL');
            } catch {
              // ignored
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
  });
});
