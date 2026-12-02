import fs from 'node:fs';
import path from 'node:path';
import type { Page } from '@playwright/test';
import type { AlertEventListResponse, NodeDetailDTO } from '../../src/api/types';
import { buildHaproxyNodePayload, uniqueSuffix } from '../fixtures/test-data';
import {
  type ApiTestClient,
  apiSeed,
  assertNoSymlinksOnPath,
  expect,
  test,
} from '../fixtures/waygated-harness';

async function injectSessionCookies(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

function attachPageErrorGuards(page: Page): () => void {
  const pageErrors: string[] = [];
  const consoleErrors: string[] = [];
  page.on('pageerror', (err) => pageErrors.push(err.message));
  page.on('console', (msg) => {
    if (msg.type() === 'error') {
      consoleErrors.push(msg.text());
    }
  });
  return () => {
    expect(pageErrors, `Unexpected pageerror(s): ${pageErrors.join('; ')}`).toEqual([]);
    expect(consoleErrors, `Unexpected console.error(s): ${consoleErrors.join('; ')}`).toEqual([]);
  };
}

const SCREENSHOT_OUT_DIR = process.env.WAYGATE_WP6_SCREENSHOT_DIR?.trim() || '';

async function maybeCaptureScreenshot(page: Page, filename: string): Promise<void> {
  if (!SCREENSHOT_OUT_DIR) return;
  fs.mkdirSync(SCREENSHOT_OUT_DIR, { recursive: true, mode: 0o700 });
  assertNoSymlinksOnPath(SCREENSHOT_OUT_DIR);
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
  const target = path.join(SCREENSHOT_OUT_DIR, filename);
  await page.screenshot({ path: target, fullPage: false });
}

async function waitForNodeMetrics(
  api: Parameters<typeof apiSeed.createNode>[0],
  nodeId: number,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const detail = await api.get<NodeDetailDTO>(`/api/v1/nodes/${nodeId}/detail`);
        return detail.latest_metrics !== null;
      },
      { timeout: 20_000, intervals: [300, 500, 1_000] },
    )
    .toBe(true);
}

test.describe('WP6 — Redesign Parity, /cores, i18n, SSE & Mobile', () => {
  test.setTimeout(90_000);

  test('WP6.1 Overview surfaces C1 node last_error, C4 resolved alert transition, and Recent Audit', async ({
    api,
    harness,
    mockAgent,
    secondaryMockAgent,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-edge-01',
      public_domain: 'eu-edge-01.example.com',
      public_ipv4: '198.51.100.11',
      public_ipv6: '2001:db8::11',
    });
    const haproxyNode = await api.post<{ id: number; name: string }>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-relay-01',
        public_domain: 'de-relay-01.example.com',
        public_ipv4: '198.51.100.21',
        public_ipv6: '2001:db8::21',
      }),
    );
    const chain = await api.post<{ id: number; name: string }>('/api/v1/chains', {
      name: 'eu-relay-path',
      label: 'DE Relay -> EU Edge',
      entry_port: 0,
      enabled: true,
      egress_mode: 'direct',
      hops: [
        { kind: 'node', node_id: haproxyNode.id, transit_family: 'ipv4' },
        { kind: 'node', node_id: xrayNode.id, transit_family: 'ipv4' },
      ],
    });
    const user = await apiSeed.createUser(api, { username: 'operator_one' });
    await apiSeed.createSubscription(api, user.id, { name: 'EU Relay Access', chain_ids: [chain.id] });

    await waitForNodeMetrics(api, xrayNode.id);
    await waitForNodeMetrics(api, haproxyNode.id);

    // C1: Trigger a real agent apply error so node.last_error is persisted in SQLite
    await mockAgent.setOptions({ failApply: true });
    const failedSync = await api.requestRaw('POST', `/api/v1/nodes/${xrayNode.id}/sync`);
    expect(failedSync.status).toBeGreaterThanOrEqual(400);

    await injectSessionCookies(page, api);
    await page.goto('/');

    const fleetRow = page.getByTestId(`fleet-node-row-${xrayNode.id}`);
    await expect(fleetRow).toBeVisible();
    await expect(fleetRow).toHaveAttribute('data-attention', 'true');
    const errorBox = page.getByTestId(`node-error-box-${xrayNode.id}`);
    await expect(errorBox).toBeVisible();
    await expect(errorBox).toContainText('simulated agent apply failure');

    // Suppress "All clear · No alerts firing" when a node requires attention
    await expect(page.getByText('All clear · No alerts firing')).toHaveCount(0);
    await expect(page.getByText(/need attention/i).first()).toBeVisible();
    await expect(page.getByText('1 node err')).toBeVisible();

    // Recover node cleanly before verifying C4 resolved transition
    await mockAgent.setOptions({ failApply: false });
    await secondaryMockAgent.setOptions({ failApply: false });
    const okSync = await api.requestRaw('POST', `/api/v1/nodes/${xrayNode.id}/sync`);
    expect(okSync.status).toBe(200);

    // C4: Trigger a real alert rule to fire and then resolve cleanly
    const ruleName = uniqueSuffix('WP6HighCPU');
    const rule = await api.post<{ id: number }>('/api/v1/alerts/rules', {
      name: ruleName,
      metric: 'cpu_pct',
      operator: '>',
      threshold: 80,
      duration_sec: 0,
      severity: 'warning',
      enabled: true,
    });

    await mockAgent.setOptions({ cpuPct: 94 });
    await expect
      .poll(
        async () => {
          const evs = await api.get<AlertEventListResponse>('/api/v1/alerts/events?state=firing&limit=50');
          return evs.items.some((e) => e.rule_name === ruleName && e.state === 'firing');
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(true);

    await mockAgent.setOptions({ cpuPct: 19.5 });
    await expect
      .poll(
        async () => {
          const evs = await api.get<AlertEventListResponse>('/api/v1/alerts/events?state=resolved&limit=50');
          return evs.items.some((e) => e.rule_name === ruleName && e.state === 'resolved');
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(true);

    await page.reload();
    await expect(page.getByRole('heading', { level: 1, name: 'Cluster Overview' })).toBeVisible();
    await expect(page.getByTestId(`node-error-box-${xrayNode.id}`)).toHaveCount(0);

    const recentAlertsSection = page.locator('section[aria-label="Recent Alert Transitions"]');
    const resolvedRow = recentAlertsSection
      .locator('[data-testid^="alert-row-"][data-state="resolved"]', { hasText: ruleName })
      .first();
    await expect(resolvedRow).toBeVisible();
    await expect(resolvedRow.getByText('Resolved')).toBeVisible();
    await expect(resolvedRow.getByRole('link', { name: 'Inspect' })).toBeVisible();
    await expect(recentAlertsSection.getByText(/0 firing · [1-9]\d* recently resolved/)).toBeVisible();

    // Recent Audit Activity card renders seeded audit rows and drills into /audit
    const recentAuditSection = page.locator('section[aria-label="Recent Audit Activity"]');
    await expect(recentAuditSection).toBeVisible();
    await expect(recentAuditSection.getByText('No recent audit entries.')).toHaveCount(0);
    await expect(recentAuditSection.getByRole('link', { name: 'Open Audit Log' })).toHaveAttribute(
      'href',
      '/audit',
    );

    await maybeCaptureScreenshot(page, 'overview-1440.png');
    await api.delete(`/api/v1/alerts/rules/${rule.id}`);
    assertNoErrors();
  });

  test('WP6.2 /cores renders Xray & HAProxy driver cards, NodeCoreMatrix, templates, and zero Primary CTAs', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-edge-01',
      public_domain: 'eu-edge-01.example.com',
      public_ipv4: '198.51.100.12',
    });
    const haproxyNode = await api.post<{ id: number; name: string }>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-relay-01',
        public_domain: 'de-relay-01.example.com',
        public_ipv4: '198.51.100.22',
      }),
    );
    await api.post('/api/v1/chains', {
      name: 'eu-cores-chain',
      label: 'Relay -> Edge',
      entry_port: 0,
      enabled: true,
      egress_mode: 'direct',
      hops: [
        { kind: 'node', node_id: haproxyNode.id, transit_family: 'ipv4' },
        { kind: 'node', node_id: xrayNode.id, transit_family: 'ipv4' },
      ],
    });

    await injectSessionCookies(page, api);
    await page.goto('/cores');

    await expect(page.getByRole('heading', { level: 1, name: 'Cores & Templates' })).toBeVisible();
    await expect(page).toHaveTitle(/Cores & Templates/);

    // Driver cards for both Xray & HAProxy
    await expect(page.getByText(/type: xray/i)).toBeVisible();
    await expect(page.getByText(/type: haproxy/i)).toBeVisible();
    await expect(page.getByText('Client Termination').first()).toBeVisible();
    await expect(page.getByText('L4 Passthrough').first()).toBeVisible();

    // NodeCoreMatrix lists both nodes and links Configure -> /nodes/:id?tab=config
    const matrixHeading = page.getByRole('heading', { name: /Node × Core Assignment Matrix/ });
    await expect(matrixHeading).toBeVisible();
    const xrayRow = page.locator('tr', { hasText: xrayNode.name });
    await expect(xrayRow).toBeVisible();
    await expect(xrayRow.getByRole('link', { name: 'Configure' })).toHaveAttribute(
      'href',
      `/nodes/${xrayNode.id}?tab=config`,
    );
    const haproxyRow = page.locator('tr', { hasText: haproxyNode.name });
    await expect(haproxyRow).toBeVisible();
    await expect(haproxyRow.getByRole('link', { name: 'Configure' })).toHaveAttribute(
      'href',
      `/nodes/${haproxyNode.id}?tab=config`,
    );

    // CoreTemplatesSummary renders all 3 client template slots
    await expect(page.getByText('Clash YAML Template')).toBeVisible();
    await expect(page.getByText('sing-box JSON Template')).toBeVisible();
    await expect(page.getByText('Xray Client JSON Template')).toBeVisible();

    // Zero Primary CTAs inside <main> (read-only informational view; Template Settings is Secondary)
    await expect(page.locator('main#main-content .waygate-cta-primary')).toHaveCount(0);
    await maybeCaptureScreenshot(page, 'cores-1440.png');

    await page.getByRole('button', { name: 'Template Settings' }).click();
    await expect(page).toHaveURL(/\/settings\?tab=core/);
    assertNoErrors();
  });

  test('WP6.3 Node Detail renders C2 Disk & split Users/Load1 charts, specialized Xray/HAProxy NodeCoreForm, and Format JSON', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-edge-01',
      public_domain: 'eu-edge-01.example.com',
      public_ipv4: '198.51.100.13',
    });
    const haproxyNode = await api.post<{ id: number; name: string }>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-relay-01',
        public_domain: 'de-relay-01.example.com',
        public_ipv4: '198.51.100.23',
      }),
    );
    await api.post('/api/v1/chains', {
      name: 'eu-sni-relay',
      label: 'SNI Relay Path',
      entry_port: 8443,
      enabled: true,
      egress_mode: 'direct',
      hops: [
        { kind: 'node', node_id: haproxyNode.id, transit_family: 'ipv4' },
        { kind: 'node', node_id: xrayNode.id, transit_family: 'ipv4' },
      ],
    });
    await waitForNodeMetrics(api, xrayNode.id);

    await injectSessionCookies(page, api);
    await page.goto(`/nodes/${xrayNode.id}`);

    await expect(page.getByRole('heading', { level: 1, name: xrayNode.name })).toBeVisible();

    // C2: Dedicated Disk Utilization chart (% unit), separate Active Users chart, and separate System Load (Load1) chart
    const diskChart = page.locator('section', {
      has: page.getByRole('heading', { level: 3, name: 'Disk Utilization' }),
    });
    await expect(diskChart).toBeVisible();
    await expect(diskChart.getByText('Disk %')).toBeVisible();
    await expect(diskChart.getByText('RX Mbps')).toHaveCount(0);

    const activeUsersChart = page.locator('section', {
      has: page.getByRole('heading', { level: 3, name: 'Active Users' }),
    });
    await expect(activeUsersChart).toBeVisible();

    const load1Chart = page.locator('section', {
      has: page.getByRole('heading', { level: 3, name: 'System Load (Load1)' }),
    });
    await expect(load1Chart).toBeVisible();

    await maybeCaptureScreenshot(page, 'node-detail-1440.png');

    // Specialized Xray NodeCoreForm
    await page.locator('#node-tab-config').click();
    await expect(
      page.getByRole('heading', { level: 3, name: 'Xray (VLESS) · Specialized Core Form' }),
    ).toBeVisible();
    await expect(page.getByText('1. Transport & XHTTP Tuning')).toBeVisible();
    await expect(page.getByText('2. REALITY & Inline X25519 Keygen')).toBeVisible();
    await expect(page.getByText('3. Keepalive (XMux / Sockopt)')).toBeVisible();
    await expect(page.getByText('4. Routing & Sniffing')).toBeVisible();

    // Switch to JSON editor tab and test Format JSON
    await page
      .getByRole('tablist', { name: 'Core configuration views' })
      .getByRole('tab', { name: 'JSON', exact: true })
      .click();
    const jsonEditor = page.locator('#workbench-json-editor');
    await expect(jsonEditor).toBeVisible();
    await jsonEditor.fill('{"client_transport":"xhttp","sniffing_enabled":true}');
    await page.getByRole('button', { name: 'Format JSON' }).click();
    await expect(jsonEditor).toHaveValue('{\n  "client_transport": "xhttp",\n  "sniffing_enabled": true\n}');
    await expect(page.getByTestId('node-core-json-status').getByText('Valid JSON')).toBeVisible();

    // Specialized HAProxy NodeCoreForm + derived Active SNI Routes
    await page.goto(`/nodes/${haproxyNode.id}?tab=config`);
    await expect(
      page.getByRole('heading', { level: 3, name: 'HAProxy · Specialized Core Form' }),
    ).toBeVisible();
    await expect(page.getByText('1. Frontends & Binding')).toBeVisible();
    await expect(page.getByText('2. Routing, Protocol & Active SNI Routes')).toBeVisible();
    await expect(page.getByText('3. Limits & Timeouts')).toBeVisible();
    const activeRoutesTable = page.getByTestId('haproxy-active-routes-table');
    await expect(activeRoutesTable).toBeVisible();
    await expect(activeRoutesTable.getByRole('link', { name: 'SNI Relay Path' })).toBeVisible();
    await expect(activeRoutesTable.getByText(':8443')).toBeVisible();
    await expect(activeRoutesTable.getByText(xrayNode.name)).toBeVisible();

    assertNoErrors();
  });

  test('WP6.4 Gateways C3 enforces empty defaults on initial open and across all 7 protocol switches', async ({
    api,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    await injectSessionCookies(page, api);
    await page.goto('/gateways');
    await page.getByRole('button', { name: 'Add Gateway' }).first().click();

    // Initial VLESS defaults must be strictly empty (RFC 5737 / example.com in placeholder only)
    await expect(page.locator('#ing-host')).toHaveValue('');
    await expect(page.locator('#ing-host')).toHaveAttribute('placeholder', '198.51.100.40');
    await expect(page.locator('#ing-port')).toHaveValue('');
    await expect(page.locator('#ing-port')).toHaveAttribute('placeholder', '443');
    await expect(page.locator('#ing-vless-uuid')).toHaveValue('');
    await expect(page.locator('#ing-vless-sni')).toHaveValue('');

    const protoGroup = page.getByRole('radiogroup', { name: 'Ingress protocol' });

    const protocolFieldChecks: ReadonlyArray<{
      radio: RegExp;
      emptyInputs: string[];
      portPlaceholder: string;
    }> = [
      {
        radio: /shadowsocks/i,
        emptyInputs: ['#ing-host', '#ing-port', '#ing-ss-pass'],
        portPlaceholder: '8388',
      },
      { radio: /vmess/i, emptyInputs: ['#ing-host', '#ing-port', '#ing-vmess-uuid'], portPlaceholder: '443' },
      {
        radio: /trojan/i,
        emptyInputs: ['#ing-host', '#ing-port', '#ing-trojan-pass', '#ing-trojan-sni'],
        portPlaceholder: '443',
      },
      {
        radio: /wireguard/i,
        emptyInputs: ['#ing-host', '#ing-port', '#ing-wg-priv', '#ing-wg-pub', '#ing-wg-addr'],
        portPlaceholder: '51820',
      },
      {
        radio: /^socks5$/i,
        emptyInputs: ['#ing-host', '#ing-port', '#ing-proxy-user', '#ing-proxy-pass'],
        portPlaceholder: '1080',
      },
      {
        radio: /http/i,
        emptyInputs: ['#ing-host', '#ing-port', '#ing-proxy-user', '#ing-proxy-pass'],
        portPlaceholder: '8080',
      },
      {
        radio: /vless/i,
        emptyInputs: ['#ing-host', '#ing-port', '#ing-vless-uuid', '#ing-vless-sni'],
        portPlaceholder: '443',
      },
    ];

    for (const check of protocolFieldChecks) {
      await protoGroup.getByRole('radio', { name: check.radio }).click();
      await expect(page.locator('#ing-port')).toHaveAttribute('placeholder', check.portPlaceholder);
      for (const selector of check.emptyInputs) {
        await expect(page.locator(selector)).toHaveValue('');
      }
    }

    assertNoErrors();
  });

  test('WP6.5 Chains single Probe Chain, probe-free selection, overflow Delete, drag/keyboard builder, zero jargon', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const xrayPrimary = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-edge-01',
      public_domain: 'eu-edge-01.example.com',
      public_ipv4: '198.51.100.14',
    });
    const haproxyRelay = await api.post<{ id: number; name: string }>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-relay-01',
        public_domain: 'de-relay-01.example.com',
        public_ipv4: '198.51.100.24',
      }),
    );
    const gateway = await apiSeed.createGateway(api, 'socks', { name: 'gw-exit-01' });

    const primaryChain = await apiSeed.createChain(
      api,
      [
        { hop_order: 0, kind: 'node', node_id: haproxyRelay.id, transit_family: 'ipv4' },
        { hop_order: 1, kind: 'node', node_id: xrayPrimary.id, transit_family: 'ipv4' },
      ],
      {
        name: 'eu-relay-egress',
        label: 'DE Relay -> EU Edge -> Gateway',
        entry_port: 0,
        enabled: true,
        egress_mode: 'gateway',
        gateway_id: gateway.id,
      },
    );
    const secondaryChain = await apiSeed.createChain(
      api,
      [{ hop_order: 0, kind: 'node', node_id: xrayPrimary.id, transit_family: 'ipv4' }],
      {
        name: 'direct-throwaway',
        label: 'Direct Edge',
        entry_port: 0,
        enabled: false,
        egress_mode: 'direct',
      },
    );

    await injectSessionCookies(page, api);

    let probeRequestsOnSelect = 0;
    page.on('request', (req) => {
      if (req.method() === 'POST' && /\/api\/v1\/chains\/\d+\/probe/.test(req.url())) {
        probeRequestsOnSelect += 1;
      }
    });

    await page.goto(`/chains?chain=${primaryChain.id}`);
    await expect(page.getByRole('heading', { level: 1, name: 'Chains' })).toBeVisible();
    await expect(
      page.getByRole('heading', { name: `Selected Chain Topology · ${primaryChain.name}` }),
    ).toBeVisible();

    // Single Probe Chain button on the entire page
    await expect(page.getByRole('button', { name: 'Probe Chain' })).toHaveCount(1);

    // Zero developer jargon in main content
    const FORBIDDEN_JARGON = [
      'POST /api/v1/chains',
      'TerminatingHopIdx',
      'FAIL-CLOSED GRAPH VERIFIED',
      'Reverse-topological',
    ];
    const mainText = await page.locator('main#main-content').innerText();
    for (const phrase of FORBIDDEN_JARGON) {
      expect(mainText).not.toContain(phrase);
    }

    await maybeCaptureScreenshot(page, 'chains-1440.png');

    // Probe-free row selection: clicking between rows fires ZERO POST /chains/:id/probe calls
    await page.locator('tr', { hasText: secondaryChain.name }).click();
    await expect(
      page.getByRole('heading', { name: `Selected Chain Topology · ${secondaryChain.name}` }),
    ).toBeVisible();
    await page.locator('tr', { hasText: primaryChain.name }).click();
    await expect(
      page.getByRole('heading', { name: `Selected Chain Topology · ${primaryChain.name}` }),
    ).toBeVisible();
    expect(probeRequestsOnSelect).toBe(0);

    // Overflow "…" menu Delete removes secondary chain
    await page
      .locator('tr', { hasText: secondaryChain.name })
      .getByRole('button', { name: `More actions for ${secondaryChain.name}` })
      .click();
    await page.getByRole('menuitem', { name: 'Delete' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete Chain' }).click();
    await expect(page.locator('tr', { hasText: secondaryChain.name })).toHaveCount(0);

    // Drag & keyboard reorder inside ChainPuzzleBuilder + zero dev jargon in dialog
    await page.getByRole('button', { name: 'Create Chain' }).click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();
    const dialogText = await dialog.innerText();
    for (const phrase of FORBIDDEN_JARGON) {
      expect(dialogText).not.toContain(phrase);
    }

    // Insert second hop from Resource Catalog (Hop 0 = eu-edge-01, Hop 1 = de-relay-01)
    await expect(dialog.locator('#hop-target-0')).toHaveValue(String(xrayPrimary.id));
    await dialog.getByRole('button', { name: new RegExp(haproxyRelay.name) }).click();
    await expect(dialog.locator('#hop-target-1')).toHaveValue(String(haproxyRelay.id));

    // Keyboard reorder via drag handle ArrowUp on Hop 1 -> moves de-relay-01 to Hop 0 (Entry Relay)
    const hop1Handle = dialog.getByRole('button', { name: 'Drag to reorder Hop 1' });
    await hop1Handle.focus();
    await page.keyboard.press('ArrowUp');
    await expect(dialog.locator('#hop-target-0')).toHaveValue(String(haproxyRelay.id));
    await expect(dialog.locator('#hop-target-1')).toHaveValue(String(xrayPrimary.id));

    // HTML5 drag-and-drop: drag Hop 1 onto Hop 0 -> swaps eu-edge-01 back to Hop 0
    await dialog.getByTestId('hop-builder-row-1').dragTo(dialog.getByTestId('hop-builder-row-0'));
    await expect(dialog.locator('#hop-target-0')).toHaveValue(String(xrayPrimary.id));
    await expect(dialog.locator('#hop-target-1')).toHaveValue(String(haproxyRelay.id));

    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await page.getByRole('button', { name: 'Discard Changes' }).click();
    await expect(dialog).toBeHidden();
    assertNoErrors();
  });

  test('WP6.6 EN/RU LangSwitcher localizes UI & document title and SSE LiveStatusPill toggles Live/Paused', async ({
    api,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    await injectSessionCookies(page, api);
    await page.goto('/cores');

    // EN baseline
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await expect(page.getByRole('heading', { level: 1, name: 'Cores & Templates' })).toBeVisible();
    await expect(page).toHaveTitle(/Cores & Templates/);

    // Switch EN -> RU via LangSwitcher
    const langGroup = page.getByRole('radiogroup', { name: 'Language' });
    await langGroup.getByRole('radio', { name: 'Русский' }).click();

    await expect(page.locator('html')).toHaveAttribute('lang', 'ru');
    await expect(page.getByRole('heading', { level: 1, name: 'Ядра и шаблоны' })).toBeVisible();
    await expect(page).toHaveTitle(/Ядра и шаблоны/);

    // Switch RU -> EN cleanly
    const ruLangGroup = page.getByRole('radiogroup', { name: 'Язык интерфейса' });
    await ruLangGroup.getByRole('radio', { name: 'English' }).click();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await expect(page.getByRole('heading', { level: 1, name: 'Cores & Templates' })).toBeVisible();

    // SSE LiveStatusPill Live -> Paused -> Live toggle
    const header = page.locator('header');
    const pauseBtn = header.getByRole('button', { name: 'Pause live updates' });
    await expect(pauseBtn).toBeVisible();
    await expect(header.getByText('Live', { exact: true })).toBeVisible();
    await expect(pauseBtn).toHaveAttribute('aria-pressed', 'false');

    await pauseBtn.click();
    const resumeBtn = header.getByRole('button', { name: 'Resume live updates' });
    await expect(resumeBtn).toBeVisible();
    await expect(resumeBtn).toHaveAttribute('aria-pressed', 'true');
    await expect(header.getByText('Paused', { exact: true })).toBeVisible();

    await resumeBtn.click();
    await expect(header.getByRole('button', { name: 'Pause live updates' })).toHaveAttribute(
      'aria-pressed',
      'false',
    );
    await expect(header.getByText('Live', { exact: true })).toBeVisible();
    assertNoErrors();
  });

  test('WP6.7 Mobile 390x844 renders compact summary cards, >=44px tap targets, 5-slot bottom nav, and 0 overflow', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 390, height: 844 });

    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: 'eu-edge-01',
      public_domain: 'eu-edge-01.example.com',
      public_ipv4: '198.51.100.15',
    });
    const haproxyNode = await api.post<{ id: number; name: string }>(
      '/api/v1/nodes',
      buildHaproxyNodePayload(harness.secondaryAgentAddr, {
        name: 'de-relay-01',
        public_domain: 'de-relay-01.example.com',
        public_ipv4: '198.51.100.25',
      }),
    );
    const chain = await api.post<{ id: number; name: string }>('/api/v1/chains', {
      name: 'eu-mobile-chain',
      label: 'DE Relay -> EU Edge',
      entry_port: 0,
      enabled: true,
      egress_mode: 'direct',
      hops: [
        { kind: 'node', node_id: haproxyNode.id, transit_family: 'ipv4' },
        { kind: 'node', node_id: xrayNode.id, transit_family: 'ipv4' },
      ],
    });
    await waitForNodeMetrics(api, xrayNode.id);

    const assertZeroOverflow = async () => {
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(overflow).toBeLessThanOrEqual(0);
    };

    await injectSessionCookies(page, api);
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1, name: 'Cluster Overview' })).toBeVisible();
    await assertZeroOverflow();

    // Brand lockup must not overlap mobile quick-action controls at 390px
    const headerBrandBox = await page.locator('header a[href="/"]').boundingBox();
    const headerSearchBox = await page
      .locator('header')
      .getByRole('button', { name: /Search nodes, chains/i })
      .boundingBox();
    expect(headerBrandBox).not.toBeNull();
    expect(headerSearchBox).not.toBeNull();
    expect(headerBrandBox!.x + headerBrandBox!.width).toBeLessThanOrEqual(headerSearchBox!.x);

    // 5-slot bottom nav (Overview, Nodes, Chains, Alerts, More) with >=44px tap targets
    const bottomNav = page.locator('nav[aria-label="Mobile quick navigation"]');
    await expect(bottomNav).toBeVisible();
    const bottomNavItems = bottomNav.locator('a, button');
    await expect(bottomNavItems).toHaveCount(5);

    const navLabels = await bottomNavItems.allInnerTexts();
    expect(navLabels.map((s) => s.trim())).toEqual(['Overview', 'Nodes', 'Chains', 'Alerts', 'More']);

    for (let i = 0; i < 5; i += 1) {
      const box = await bottomNavItems.nth(i).boundingBox();
      expect(box).not.toBeNull();
      expect(box!.width).toBeGreaterThanOrEqual(44);
      expect(box!.height).toBeGreaterThanOrEqual(44);
    }

    await maybeCaptureScreenshot(page, 'overview-390.png');

    // Navigate via bottom nav to Nodes and verify compact mobile summary cards (Name + Core + Status + >=44px arrow)
    await bottomNav.getByRole('link', { name: 'Nodes' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Nodes' })).toBeVisible();
    await assertZeroOverflow();

    const xrayCard = page.getByTestId(`mobile-node-card-${xrayNode.id}`);
    const haproxyCard = page.getByTestId(`mobile-node-card-${haproxyNode.id}`);
    await expect(xrayCard).toBeVisible();
    await expect(xrayCard).toContainText(xrayNode.name);
    await expect(xrayCard).toContainText('Xray');
    await expect(haproxyCard).toBeVisible();
    await expect(haproxyCard).toContainText(haproxyNode.name);
    await expect(haproxyCard).toContainText('HAProxy');

    const detailLinkBox = await xrayCard.getByRole('link', { name: `Open ${xrayNode.name}` }).boundingBox();
    expect(detailLinkBox).not.toBeNull();
    expect(detailLinkBox!.width).toBeGreaterThanOrEqual(44);
    expect(detailLinkBox!.height).toBeGreaterThanOrEqual(44);

    await maybeCaptureScreenshot(page, 'nodes-390.png');

    // Navigate via bottom nav to Chains and verify compact mobile chain card + >=44px action buttons
    await bottomNav.getByRole('link', { name: 'Chains' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Chains' })).toBeVisible();
    await assertZeroOverflow();

    const chainCard = page.getByTestId(`chain-mobile-card-${chain.id}`);
    await expect(chainCard).toBeVisible();
    await expect(chainCard).toContainText(chain.name);
    const editBtnBox = await chainCard.getByRole('button', { name: 'Edit' }).boundingBox();
    expect(editBtnBox).not.toBeNull();
    expect(editBtnBox!.height).toBeGreaterThanOrEqual(44);
    const moreBtnBox = await chainCard
      .getByRole('button', { name: `More actions for ${chain.name}` })
      .boundingBox();
    expect(moreBtnBox).not.toBeNull();
    expect(moreBtnBox!.width).toBeGreaterThanOrEqual(44);
    expect(moreBtnBox!.height).toBeGreaterThanOrEqual(44);

    // Open More mobile drawer -> verify Cores & Templates, LangSwitcher, LiveStatusPill, and navigate to /cores
    await bottomNav.getByRole('button', { name: 'More' }).click();
    const drawer = page.getByRole('dialog', { name: 'Mobile navigation' });
    await expect(drawer).toBeVisible();
    await expect(drawer.getByRole('radiogroup', { name: 'Language' })).toBeVisible();
    await drawer.getByRole('link', { name: 'Cores & Templates' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Cores & Templates' })).toBeVisible();
    await assertZeroOverflow();

    assertNoErrors();
  });
});
