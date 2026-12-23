import type { Page } from '@playwright/test';
import { selectRadixOption } from '../fixtures/radix-select';
import { RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { type ApiTestClient, apiSeed, expect, test } from '../fixtures/waygated-harness';

async function injectSessionCookies(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

function attachPageErrorGuards(page: Page): () => void {
  const pageErrors: string[] = [];
  const consoleErrors: string[] = [];
  page.on('pageerror', (err) => pageErrors.push(err.message));
  page.on('console', (msg) => {
    if (msg.type() !== 'error') return;
    consoleErrors.push(msg.text());
  });
  return () => {
    expect(pageErrors, `Unexpected pageerror(s): ${pageErrors.join('; ')}`).toEqual([]);
    expect(consoleErrors, `Unexpected console.error(s): ${consoleErrors.join('; ')}`).toEqual([]);
  };
}

async function createChainViaUI(
  page: Page,
  opts: {
    name: string;
    label?: string;
    nodeId: number;
    clientInboundTag?: string;
    entryPort?: string;
  },
): Promise<{ id: number }> {
  await page.goto('/chains/new');
  await page.locator('#chain-name-input').fill(opts.name);
  if (opts.label) {
    await page.locator('#chain-label-input').fill(opts.label);
  }
  await selectRadixOption(page, page.locator('#hop-target-0'), String(opts.nodeId));
  if (opts.clientInboundTag) {
    await selectRadixOption(page, page.locator('#chain-client-inbound-select'), opts.clientInboundTag);
    await expect(page.locator('#chain-entry-port-input')).toBeDisabled();
  } else if (opts.entryPort) {
    await page.locator('#chain-entry-port-input').fill(opts.entryPort);
  }
  await expect(page.getByText(/Routing graph valid/i)).toBeVisible();
  await page.getByRole('button', { name: 'Save & Apply' }).click();
  await expect(page).toHaveURL(/\/chains\/\d+/);
  const match = page.url().match(/\/chains\/(\d+)/);
  expect(match, `Expected created chain id in URL: ${page.url()}`).not.toBeNull();
  if (opts.clientInboundTag) {
    await page.reload();
    await expect(page.locator('#chain-client-inbound-select')).toContainText(opts.clientInboundTag);
  }
  return { id: Number(match![1]) };
}

test.describe('sing-box Core Driver, Config Workbench & Multiprotocol Subscriptions (#263)', () => {
  test.setTimeout(90_000);

  test('switches node to singbox, configures hysteria2 and tuic inbounds, verifies preview, telemetry, online IPs and multiprotocol subscriptions', async ({
    api,
    harness,
    mockAgent,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('sb-node'),
      core_type: 'none',
      public_domain: 'sb.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });

    await injectSessionCookies(page, api);

    // 1. Open Node Core setup view and select sing-box.
    await page.goto(`/nodes/${node.id}?tab=core`);
    await expect(page.getByTestId('core-setup-card-singbox')).toBeVisible();
    await expect(page.getByTestId('core-setup-card-singbox')).toContainText('User Stats');
    await page.getByTestId('activate-core-singbox').click();

    await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}/core/edit\\?driver=singbox`));
    await expect(page.getByRole('heading', { name: 'Configure sing-box' })).toBeVisible();

    // 2. Starter Hysteria2 inbound is pre-populated; edit it with port hopping + local file:// masquerade and add TUIC v5 inbound via compact drawer.
    await expect(page.getByTestId('singbox-inbound-row-hy2-8443')).toBeVisible();
    await page.getByTestId('singbox-inbound-edit-hy2-8443').click();
    await expect(page.getByTestId('singbox-inbound-drawer-form')).toBeVisible();
    await page.getByLabel('Port Hopping Range').fill('20000-20020');
    await selectRadixOption(page, page.getByRole('combobox', { name: /^Masquerade$/i }), 'file');
    await page
      .getByRole('textbox', { name: /Local directory/i })
      .fill('/var/lib/waygate-agent/masquerade/cover-site');
    await page.getByTestId('singbox-inbound-drawer-apply-btn').click();
    await expect(page.getByTestId('singbox-inbound-row-hy2-8443')).toBeVisible();

    await expect(page.getByTestId('singbox-add-inbound-btn')).toHaveText('Add Inbound');
    await page.getByTestId('singbox-add-inbound-btn').click();
    await expect(page.getByTestId('singbox-inbound-drawer-form')).toBeVisible();
    await selectRadixOption(page, page.getByRole('combobox', { name: /^Protocol$/i }), 'tuic');
    await page.getByTestId('singbox-inbound-drawer-apply-btn').click();
    await expect(page.getByTestId('singbox-inbound-row-tuic-9443')).toBeVisible();

    // Verify protocol is locked in edit mode.
    await page.getByTestId('singbox-inbound-edit-tuic-9443').click();
    await expect(page.getByTestId('singbox-inbound-protocol-locked')).toHaveText('tuic');
    await page.getByRole('button', { name: 'Cancel' }).click();

    // 3. Save & Apply -> lands back on Core tab showing sing-box spec cards + loopback telemetry APIs.
    await page.getByRole('button', { name: /Activate & Apply|Save & Apply/i }).click();
    await expect(page.getByTestId('node-singbox-spec-view')).toBeVisible();
    await expect(page.getByTestId('node-singbox-spec-view')).toContainText('127.0.0.1:10085');
    await expect(page.getByTestId('node-singbox-spec-view')).toContainText('127.0.0.1:9090');
    await expect(page.getByTestId('singbox-spec-inbound-hy2-8443')).toContainText('20000-20020');
    await expect(page.getByTestId('singbox-spec-inbound-tuic-9443')).toContainText('bbr');
    await page.getByTestId('singbox-spec-inbound-details-hy2-8443').click();
    await expect(page.getByTestId('node-singbox-inbound-detail-drawer')).toBeVisible();
    await expect(page.getByTestId('node-singbox-inbound-detail-drawer')).toContainText('20000-20020');
    await expect(page.getByTestId('node-singbox-inbound-detail-drawer')).toContainText(
      'file:///var/lib/waygate-agent/masquerade/cover-site',
    );
    await page.keyboard.press('Escape');

    // 4. Create chains via /chains/new UI (including named sing-box client inbound "tuic-9443") + user + subscription.
    const hyChain = await createChainViaUI(page, {
      name: uniqueSuffix('sb-hy2'),
      label: 'Hy2 Edge',
      nodeId: node.id,
    });
    await page.reload();
    await expect(page.locator('#chain-client-inbound-select')).toContainText(/hysteria2.*8443/);
    const tuicChain = await createChainViaUI(page, {
      name: uniqueSuffix('sb-tuic'),
      label: 'TUIC Edge',
      nodeId: node.id,
      clientInboundTag: 'tuic-9443',
    });

    const user = await api.post<{ id: number }>('/api/v1/users', { username: uniqueSuffix('sbuser') });
    const subRes = await api.post<{ id: number; sub_token: string; xray_email: string }>(
      '/api/v1/subscriptions',
      {
        user_id: user.id,
        name: 'default',
        chain_ids: [hyChain.id, tuicChain.id],
      },
    );

    // 5. Preview rendered sing-box config & multiprotocol subscription tabs with active chains bound.
    await page.goto(`/nodes/${node.id}/core/edit`);
    await page.getByRole('button', { name: 'Preview' }).click();
    const previewDialog = page.getByRole('dialog');
    await expect(previewDialog).toBeVisible();
    await expect(previewDialog).toContainText('"hysteria2"');
    await expect(previewDialog).toContainText('"file:///var/lib/waygate-agent/masquerade/cover-site"');
    await expect(previewDialog).toContainText('"tuic"');
    await expect(previewDialog).toContainText('127.0.0.1:10085');
    await expect(previewDialog).toContainText('127.0.0.1:9090');

    await previewDialog.getByRole('tab', { name: 'VLESS' }).click();
    await expect(previewDialog).toContainText('hysteria2://');
    await expect(previewDialog).toContainText('tuic://');
    await page.keyboard.press('Escape');

    // 6. Verify multiprotocol sub delivery & ?format=xray warning header.
    const vlessResp = await page.request.get(`${harness.subUrl}/sub/${subRes.sub_token}?format=vless`);
    expect(vlessResp.status()).toBe(200);
    const decodedUris = Buffer.from((await vlessResp.text()).trim(), 'base64').toString('utf8');
    expect(decodedUris).toContain('hysteria2://');
    expect(decodedUris).toContain('tuic://');

    const xrayResp = await page.request.get(`${harness.subUrl}/sub/${subRes.sub_token}?format=xray`);
    expect(xrayResp.status()).toBe(200);
    expect(xrayResp.headers()['x-waygate-format-warning']).toBe('non-xray-protocols-skipped');

    // 7. Verify sing-box telemetry accounting, online client IP tracking, and Active Users chart.
    await mockAgent.setOptions({
      userTraffic: [
        { email: `${subRes.xray_email}#c${hyChain.id}`, uplink_bytes: 25_000, downlink_bytes: 75_000 },
      ],
      userOnlineIps: [{ email: `${subRes.xray_email}#c${hyChain.id}`, ip: '203.0.113.88' }],
    });
    await expect
      .poll(
        async () => {
          const subs = await api.get<{
            items: Array<{ id: number; connected_ip?: string; traffic_used_bytes: number }>;
          }>('/api/v1/subscriptions');
          const item = subs.items.find((s) => s.id === subRes.id);
          return Boolean(item && item.connected_ip === '203.0.113.88' && item.traffic_used_bytes >= 100_000);
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(true);
    await mockAgent.setOptions({ userTraffic: [], userOnlineIps: [] });

    await page.goto(`/nodes/${node.id}?tab=telemetry`);
    await expect(page.getByText('Active Users')).toBeVisible();

    // 8. Verify /nodes desktop table renders sing-box MODE pills without clipping behind Actions.
    await page.goto('/nodes');
    await expect(page.getByTestId(`node-core-cell-${node.id}`)).toBeVisible();
    const row = page.getByTestId(`node-core-cell-${node.id}`).locator('xpath=ancestor::tr');
    const transportCell = row.getByTestId('node-transport-client');
    const actionsCell = row.getByTestId(`node-actions-${node.id}`);
    const transportBox = await transportCell.boundingBox();
    const actionsBox = await actionsCell.boundingBox();
    expect(transportBox).not.toBeNull();
    expect(actionsBox).not.toBeNull();
    expect(transportBox!.x + transportBox!.width).toBeLessThanOrEqual(actionsBox!.x);

    assertNoErrors();
  });

  test('official SagerNet sing-box build without with_v2ray_api uses clash_api for user stats and online IPs', async ({
    api,
    harness,
    mockAgent,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    await mockAgent.setOptions({
      coreType: 'none',
      installedCores: [
        {
          type: 'xray',
          available: true,
          version: '25.1.1',
          binary_path: '/usr/local/bin/xray',
          managed: true,
        },
        {
          type: 'haproxy',
          available: true,
          version: '2.8.5',
          binary_path: '/usr/sbin/haproxy',
          managed: false,
        },
        {
          type: 'singbox',
          available: true,
          version: '1.12.0',
          binary_path: '/usr/local/bin/sing-box',
          managed: true,
          build_tags: { known: true, has_v2ray_api: false, has_clash_api: true },
        },
      ],
    });

    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('sb-official'),
      core_type: 'none',
      public_domain: 'sb-official.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });

    await expect
      .poll(
        async () => {
          const detail = await api.get<{
            node: {
              installed_cores?: Array<{
                type: string;
                build_tags?: { known: boolean; has_v2ray_api: boolean };
              }>;
            };
          }>(`/api/v1/nodes/${node.id}/detail`);
          const sb = detail.node.installed_cores?.find((c) => c.type === 'singbox');
          return Boolean(sb?.build_tags?.known && !sb.build_tags.has_v2ray_api);
        },
        { timeout: 20_000, intervals: [300, 600, 1_000] },
      )
      .toBe(true);

    await injectSessionCookies(page, api);
    await page.goto(`/nodes/${node.id}?tab=core`);
    await expect(page.getByTestId('core-setup-card-singbox')).toContainText('User Stats (clash_api)');

    await page.getByTestId('activate-core-singbox').click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}/core/edit\\?driver=singbox`));
    await page.getByRole('button', { name: /Activate & Apply|Save & Apply/i }).click();

    await expect(page.getByTestId('node-singbox-spec-view')).toBeVisible();
    await expect(page.getByTestId('singbox-stats-mode-badge')).toContainText('clash_api');
    await expect(page.getByTestId('node-singbox-spec-view')).not.toContainText('127.0.0.1:10085');
    await expect(page.getByTestId('node-singbox-spec-view')).toContainText('127.0.0.1:9090');
    await expect(page.getByTestId('singbox-spec-telemetry-note')).toContainText('with_v2ray_api');

    const chain = await createChainViaUI(page, {
      name: uniqueSuffix('sb-off-hy2'),
      label: 'Official Hy2',
      nodeId: node.id,
    });
    await page.reload();
    await expect(page.getByTestId('chain-client-inbound-default-hint')).toContainText(/hysteria2.*8443/);
    const user = await api.post<{ id: number }>('/api/v1/users', { username: uniqueSuffix('sboffuser') });
    const subRes = await api.post<{ id: number; sub_token: string; xray_email: string }>(
      '/api/v1/subscriptions',
      {
        user_id: user.id,
        name: 'default',
        chain_ids: [chain.id],
      },
    );

    await mockAgent.setOptions({
      userOnlineIps: [{ email: `${subRes.xray_email}#c${chain.id}`, ip: '198.51.100.77' }],
    });
    await expect
      .poll(
        async () => {
          const subs = await api.get<{
            items: Array<{ id: number; connected_ip?: string }>;
          }>('/api/v1/subscriptions');
          const item = subs.items.find((s) => s.id === subRes.id);
          return item?.connected_ip === '198.51.100.77';
        },
        { timeout: 20_000, intervals: [400, 800, 1_000] },
      )
      .toBe(true);

    await page.goto(`/nodes/${node.id}?tab=telemetry`);
    await expect(page.getByTestId('singbox-telemetry-notice')).toContainText('with_v2ray_api');
    await expect(page.getByTestId('singbox-telemetry-notice')).toContainText('clash_api');
    await expect(page.getByText('Active Users')).toBeVisible();

    assertNoErrors();
  });

  test('allows coexisting anytls (:443/tcp) and named hy2-443 (:443/udp) client inbounds created via /chains/new UI without false collision', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('sb-dual-443'),
      core_type: 'none',
      public_domain: 'sb-dual.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });

    await injectSessionCookies(page, api);

    await page.goto(`/nodes/${node.id}?tab=core`);
    await page.getByTestId('activate-core-singbox').click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}/core/edit\\?driver=singbox`));

    // Add anytls on :443/tcp.
    await page.getByTestId('singbox-add-inbound-btn').click();
    const drawer = page.getByTestId('singbox-inbound-drawer-form');
    await expect(drawer).toBeVisible();
    await selectRadixOption(page, drawer.getByRole('combobox', { name: /protocol/i }), 'anytls');
    await drawer.getByLabel(/Inbound Tag/i).fill('anytls');
    await drawer.getByLabel(/Listen Port/i).fill('443');
    await page.getByTestId('singbox-inbound-drawer-apply-btn').click();
    await expect(page.getByTestId('singbox-inbound-row-anytls')).toBeVisible();

    // Add named hy2-443 on :443/udp.
    await page.getByTestId('singbox-add-inbound-btn').click();
    await expect(drawer).toBeVisible();
    await selectRadixOption(page, drawer.getByRole('combobox', { name: /protocol/i }), 'hysteria2');
    await drawer.getByLabel(/Inbound Tag/i).fill('hy2-443');
    await drawer.getByLabel(/Listen Port/i).fill('443');
    await page.getByTestId('singbox-inbound-drawer-apply-btn').click();
    await expect(page.getByTestId('singbox-inbound-row-hy2-443')).toBeVisible();

    // Remove starter hy2-8443 so anytls (:443/tcp) is primary and hy2-443 (:443/udp) is named.
    await page.getByTestId('singbox-inbound-delete-hy2-8443').click();
    await expect(page.getByTestId('singbox-inbound-row-hy2-8443')).toHaveCount(0);

    await page.getByRole('button', { name: /Activate & Apply|Save & Apply/i }).click();
    await expect(page.getByTestId('node-singbox-spec-view')).toBeVisible();
    await expect(page.getByTestId('singbox-spec-inbound-anytls')).toBeVisible();
    await expect(page.getByTestId('singbox-spec-inbound-hy2-443')).toBeVisible();

    // Create TCP :443 chain on primary anytls with explicit entry_port=443 -> must not falsely collide with hy2-443 UDP :443.
    await createChainViaUI(page, {
      name: uniqueSuffix('sb-anytls-443'),
      label: 'AnyTLS 443',
      nodeId: node.id,
      entryPort: '443',
    });

    // Create named UDP :443 chain selecting hy2-443 explicitly via /chains/new UI.
    await createChainViaUI(page, {
      name: uniqueSuffix('sb-hy2-443'),
      label: 'Hy2 443',
      nodeId: node.id,
      clientInboundTag: 'hy2-443',
    });
    await expect(page.locator('#chain-entry-port-input')).toBeDisabled();
    await expect(page.locator('#chain-entry-port-input')).toHaveValue('443');

    const cfgRes = await api.get<{ rendered_config?: string }>(`/api/v1/nodes/${node.id}/config`);
    const parsed = JSON.parse(cfgRes.rendered_config || '{}') as {
      inbounds?: Array<{ type?: string; listen_port?: number }>;
    };
    expect(parsed.inbounds?.some((inb) => inb.type === 'anytls' && inb.listen_port === 443)).toBe(true);
    expect(parsed.inbounds?.some((inb) => inb.type === 'hysteria2' && inb.listen_port === 443)).toBe(true);

    assertNoErrors();
  });

  test('generates REALITY keypair during sing-box setup and previews/applies transit inbound without unknown short_ids error', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('sb-keygen'),
      core_type: 'none',
      public_domain: '',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
      reality_public_key: '',
      reality_private_key: '',
      reality_short_id: '',
      reality_sni: '',
    });

    await injectSessionCookies(page, api);

    await page.goto(`/nodes/${node.id}?tab=core`);
    await page.getByTestId('activate-core-singbox').click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${node.id}/core/edit\\?driver=singbox`));

    // Remove starter Hysteria2 client inbound to configure a transit-only sing-box relay
    await expect(page.getByTestId('singbox-inbound-row-hy2-8443')).toBeVisible();
    await page.getByTestId('singbox-inbound-delete-hy2-8443').click();
    await expect(page.getByTestId('singbox-inbound-row-hy2-8443')).toHaveCount(0);

    // Click Generate REALITY Keypair on sing-box workbench
    await page.getByTestId('singbox-generate-keypair-btn').click();
    await expect(page.getByTestId('singbox-reality-public-key')).toBeVisible();

    // Add a named gRPC REALITY transit inbound
    await page.getByTestId('singbox-add-transit-inbound-btn').click();
    const drawer = page.getByTestId('transit-inbound-drawer-form');
    await expect(drawer).toBeVisible();
    await page.getByTestId('transit-inbound-tag-input').fill('grpc-transit');
    await selectRadixOption(page, drawer.getByRole('combobox', { name: /^Transport$/i }), 'grpc');
    await page.getByTestId('transit-inbound-drawer-apply-btn').click();
    await expect(page.getByTestId('singbox-transit-inbounds-list')).toContainText('grpc-transit');

    // Preview must succeed cleanly (never reject with unknown field "short_ids")
    await page.getByTestId('workbench-preview-btn').click();
    const previewDialog = page.getByRole('dialog');
    await expect(previewDialog).toBeVisible();
    await expect(previewDialog).toContainText('"inbounds"');
    await page.keyboard.press('Escape');

    // Activate & Apply must succeed and persist clean sing-box core_config
    await page.getByRole('button', { name: /Activate & Apply|Save & Apply/i }).click();
    await expect(page.getByTestId('node-singbox-spec-view')).toBeVisible();

    const cfgRes = await api.get<{ core_config?: Record<string, unknown> }>(
      `/api/v1/nodes/${node.id}/config`,
    );
    expect(cfgRes.core_config).not.toHaveProperty('short_ids');
    expect(cfgRes.core_config?.transit_inbounds).toEqual([
      expect.objectContaining({
        tag: 'grpc-transit',
        port: 8445,
        transport: 'grpc',
        security_mode: 'reality',
      }),
    ]);

    assertNoErrors();
  });

  test('edits and persists node-level REALITY SNI, cover_tls_port, and external mode on sing-box workbench', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('sb-reality'),
      core_type: 'singbox',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      wg_ip: RFC_NODES.alpha.wg_ip,
      reality_mode: 'self_steal',
      reality_sni: '',
      cover_tls_port: 0,
      core_config: { log_level: 'warn', transit_port: 8444, client_inbounds: [] },
    });

    await injectSessionCookies(page, api);
    await page.goto(`/nodes/${node.id}/core/edit?driver=singbox`);

    await expect(page.locator('#sb-reality-sni')).toBeVisible();
    await page.locator('#sb-reality-sni').fill('cdn.example.com');
    await page.locator('#sb-cover-tls-port').fill('9443');
    await page.getByTestId('workbench-save-btn').click();
    await expect(page.getByTestId('node-singbox-spec-view')).toBeVisible();

    await page.reload();
    await expect(page.getByTestId('node-singbox-spec-view')).toContainText('Self-steal');
    await expect(page.getByTestId('node-singbox-spec-view')).toContainText('cdn.example.com');
    await expect(page.getByTestId('node-singbox-spec-view')).toContainText(':9443');

    await page.goto(`/nodes/${node.id}/core/edit?driver=singbox`);
    await page.getByTestId('sb-reality-mode').getByRole('radio', { name: 'External' }).click();
    await page.locator('#sb-reality-dest').fill('203.0.113.99:443');
    await page.getByTestId('workbench-save-btn').click();
    await expect(page.getByTestId('node-singbox-spec-view')).toBeVisible();

    await page.reload();
    await expect(page.getByTestId('node-singbox-spec-view')).toContainText('External');
    await expect(page.getByTestId('node-singbox-spec-view')).toContainText('203.0.113.99:443');

    const cfgRes = await api.get<{ core_config?: Record<string, unknown> }>(
      `/api/v1/nodes/${node.id}/config`,
    );
    expect(cfgRes.core_config).toMatchObject({
      reality_mode: 'external',
      reality_sni: 'cdn.example.com',
      reality_dest: '203.0.113.99:443',
    });
    expect(cfgRes.core_config).not.toHaveProperty('cover_tls_port');

    assertNoErrors();
  });
});
