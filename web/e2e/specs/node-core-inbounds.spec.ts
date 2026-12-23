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

test.describe('Node Core Client Inbounds & Chain Inbound Selection (#261)', () => {
  test.setTimeout(90_000);

  test('adds named inbound via workbench drawer, binds two chains on one Xray node, verifies rendered config & 409 delete protection, and routes HAProxy multi-SNI', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('xray-multi'),
      public_domain: 'xray-multi.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
      reality_sni: 'xhttp-main.example.com',
    });

    const haNode = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('ha-edge'),
      core_type: 'haproxy',
      public_domain: 'ha-edge.example.com',
      public_ipv4: RFC_NODES.beta.public_ipv4,
      public_ipv6: RFC_NODES.beta.public_ipv6,
      wg_ip: RFC_NODES.beta.wg_ip,
    });

    const primaryChainName = uniqueSuffix('primary-xhttp');
    await api.post('/api/v1/chains', {
      name: primaryChainName,
      label: 'Primary XHTTP',
      entry_port: 0,
      enabled: true,
      egress_mode: 'direct',
      hops: [{ kind: 'node', node_id: xrayNode.id }],
    });

    // Seed a user + subscription so rendered config contains real VLESS client users with per-inbound flow
    const createdUser = await api.post<{ id: number }>('/api/v1/users', { username: uniqueSuffix('alice') });
    const userId = createdUser.id;

    await injectSessionCookies(page, api);

    // 1. Add named inbound "vision-2443" via Node Core Edit Workbench drawer
    await page.goto(`/nodes/${xrayNode.id}/core/edit`);
    await expect(page.getByRole('heading', { name: 'Configure Xray' })).toBeVisible();
    await expect(page.getByTestId('xray-inbound-row-primary')).toBeVisible();
    await expect(page.getByTestId('xray-inbound-delete-primary')).toBeDisabled();

    await page.getByTestId('xray-add-inbound-btn').click();
    const drawer = page.getByTestId('xray-inbound-drawer-form');
    await expect(drawer).toBeVisible();

    await drawer.getByLabel(/Inbound Tag/i).fill('vision-2443');
    await drawer.getByLabel(/Display Label/i).fill('Vision Backup');
    await drawer.getByLabel(/Listen Port/i).fill('2443');
    await drawer.getByLabel(/Server Name \(SNI\)/i).fill('vision.example.com');
    await page.getByTestId('xray-inbound-drawer-apply-btn').click();

    const row = page.getByTestId('xray-inbound-row-vision-2443');
    await expect(row).toBeVisible();
    await expect(row).toContainText(':2443');
    await expect(row).toContainText('vision');
    await expect(row).toContainText('Draft');

    // Preview unbound synthetic endpoint before saving
    await page.getByTestId('workbench-preview-btn').click();
    const previewView = page.getByTestId('node-config-preview-view');
    await expect(previewView).toBeVisible();
    await expect(previewView).toHaveAttribute('data-loading', 'false');
    const vlessTab = previewView.getByRole('tab', { name: 'VLESS' });
    await expect(vlessTab).toBeVisible();
    await vlessTab.click();
    await expect(previewView).toContainText(/vision-2443/i);
    await expect(previewView.getByTestId('node-config-preview-code')).toContainText('flow=xtls-rprx-vision');
    await previewView.getByRole('button', { name: /Close/i }).click();

    // Save & Apply -> read-only Core tab shows Client Inbounds spec card
    await page.getByRole('button', { name: 'Apply Now' }).click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${xrayNode.id}\\?tab=core`));
    const specCard = page.getByTestId('node-xray-inbounds-spec-card');
    await expect(specCard).toBeVisible();
    await expect(specCard).toContainText('vision-2443');
    await expect(specCard).toContainText(':2443');

    // Verify API NodeDTO.client_inbounds persisted across reload
    const nodesResp = await api.get<{
      items: Array<{ id: number; client_inbounds?: Array<{ tag: string; listen_port: number }> }>;
    }>('/api/v1/nodes');
    const persistedNode = nodesResp.items.find((n) => n.id === xrayNode.id);
    expect(
      persistedNode?.client_inbounds?.some((ib) => ib.tag === 'vision-2443' && ib.listen_port === 2443),
    ).toBe(true);

    // 2. Create a second chain targeting vision-2443 via Chain Builder UI
    const visionChainName = uniqueSuffix('direct-vision');
    await page.goto('/chains/new');
    await page.locator('#chain-name-input').fill(visionChainName);
    await selectRadixOption(page, page.locator('#chain-client-inbound-select'), 'vision-2443');

    // Entry port is auto-locked to 0 for direct named inbound
    await expect(page.locator('#chain-entry-port-input')).toBeDisabled();
    await expect(page.locator('#chain-entry-port-input')).toHaveValue('2443');
    await expect(page.getByTestId('canvas-hop-inbound-0')).toContainText('vision-2443');

    await page.getByRole('button', { name: 'Apply Now' }).click();
    await expect(page).toHaveURL(/\/chains\/\d+/);
    const createdChainId = Number(page.url().split('/').pop());
    expect(createdChainId).toBeGreaterThan(0);

    // Bind subscription to both chains and verify rendered config.json has client-in-vision-2443 + vision flow
    const chainsRes = await api.get<{ items: Array<{ id: number; name: string }> }>('/api/v1/chains');
    const primaryChainId = chainsRes.items.find((c) => c.name === primaryChainName)!.id;

    await api.post('/api/v1/subscriptions', {
      user_id: userId,
      name: 'dual-transport-sub',
      chain_ids: [primaryChainId, createdChainId],
    });

    const cfgRes = await api.get<{ rendered_config: string }>(`/api/v1/nodes/${xrayNode.id}/config`);
    const parsedCfg = JSON.parse(cfgRes.rendered_config) as {
      inbounds: Array<{
        tag: string;
        port: number;
        settings?: { clients?: Array<{ flow?: string }> };
        streamSettings?: { network?: string; realitySettings?: { serverNames?: string[] } };
      }>;
    };
    const primaryInb = parsedCfg.inbounds.find((ib) => ib.tag === 'client');
    const visionInb = parsedCfg.inbounds.find((ib) => ib.tag === 'client-in-vision-2443');
    expect(primaryInb?.port).toBe(443);
    expect(primaryInb?.streamSettings?.network).toBe('xhttp');
    expect(primaryInb?.settings?.clients?.[0]?.flow).toBeUndefined();
    expect(visionInb?.port).toBe(2443);
    expect(visionInb?.streamSettings?.network).toBe('tcp');
    expect(visionInb?.streamSettings?.realitySettings?.serverNames).toEqual(['vision.example.com']);
    expect(visionInb?.settings?.clients?.[0]?.flow).toBe('xtls-rprx-vision');

    // 3. Verify 409 Conflict delete protection (both UI disabled Delete button and API 409)
    await page.goto(`/nodes/${xrayNode.id}/core/edit`);
    const delBtn = page.getByTestId('xray-inbound-delete-vision-2443');
    await expect(delBtn).toBeDisabled();
    await expect(delBtn).toHaveAttribute('title', new RegExp(visionChainName));

    const conflictRes = await api.requestRaw('PUT', `/api/v1/nodes/${xrayNode.id}/config`, {
      config_mode: 'managed',
      core_type: 'xray',
      core_config: { client_transport: 'xhttp', transit_transport: 'xhttp' },
      apply: true,
    });
    expect(conflictRes.status).toBe(409);

    // 4. Verify HAProxy multi-SNI routing to two distinct inbound ports on the same Xray node
    await api.post('/api/v1/chains', {
      name: uniqueSuffix('ha-xhttp'),
      label: 'HA Primary',
      entry_port: 443,
      enabled: true,
      egress_mode: 'direct',
      hops: [
        { kind: 'node', node_id: haNode.id },
        { kind: 'node', node_id: xrayNode.id, transit_family: 'wg0' },
      ],
    });

    await api.post('/api/v1/chains', {
      name: uniqueSuffix('ha-vision'),
      label: 'HA Vision',
      entry_port: 443,
      client_inbound_tag: 'vision-2443',
      enabled: true,
      egress_mode: 'direct',
      hops: [
        { kind: 'node', node_id: haNode.id },
        { kind: 'node', node_id: xrayNode.id, transit_family: 'wg0' },
      ],
    });

    await page.goto(`/nodes/${haNode.id}?tab=core`);
    const routesTable = page.getByTestId('haproxy-active-routes-table');
    await expect(routesTable).toBeVisible();
    await expect(routesTable).toContainText('xhttp-main.example.com');
    await expect(routesTable).toContainText('vision.example.com');
    await expect(routesTable).toContainText(`${xrayNode.name}:2443`);
    await expect(routesTable).toContainText('vision-2443');

    // 5. Deleting an unbound Primary inbound on an Xray node disables primary cleanly, and Restore re-enables it
    const exitOnlyNode = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('xray-exit'),
      core_type: 'xray',
      public_ipv4: RFC_NODES.beta.public_ipv4,
      public_ipv6: RFC_NODES.beta.public_ipv6,
      wg_ip: RFC_NODES.beta.wg_ip,
      reality_sni: 'exit-only.example.com',
    });
    await page.goto(`/nodes/${exitOnlyNode.id}/core/edit`);
    const unboundPrimaryDelete = page.getByTestId('xray-inbound-delete-primary');
    await expect(unboundPrimaryDelete).toBeEnabled();
    await unboundPrimaryDelete.click();

    await expect(page.getByTestId('xray-inbound-row-primary')).not.toBeVisible();
    await expect(page.getByTestId('xray-restore-primary-btn')).toBeVisible();

    await page.getByRole('button', { name: 'Apply Now' }).click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${exitOnlyNode.id}\\?tab=core`));
    await expect(page.getByTestId('node-xray-inbounds-spec-empty')).toBeVisible();

    await page.goto(`/nodes/${exitOnlyNode.id}/core/edit`);
    await page.getByTestId('xray-restore-primary-btn').click();
    await expect(page.getByTestId('xray-inbound-row-primary')).toBeVisible();

    assertNoErrors();
  });
});
