import { RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { apiSeed, expect, expectToast, test } from '../fixtures/waygated-harness';

test.describe('Explicit Node DNS Sync (#316)', () => {
  test.setTimeout(90_000);

  test('validates fail-closed API rules, syncs DNS from Providers tab with dialog and result banner, and wires sync-on-save in EditNodeDrawer', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();

    const dnsProv = await api.post<{ id: number; name: string }>('/api/v1/providers', {
      name: uniqueSuffix('cf-sync'),
      kind: 'cloudflare',
      config: { api_token: 'example-cloudflare-sync-token', zone_id: 'zone-example-001' },
    });

    // 1. Live backend fail-closed validation on POST /api/v1/nodes/{id}/dns/sync.
    const unboundNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('dns-unbound'),
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_domain: 'unbound.example.com',
    });
    await expect(api.post(`/api/v1/nodes/${unboundNode.id}/dns/sync`, {})).rejects.toMatchObject({
      status: 400,
    });

    const v6HiddenNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('dns-v6hidden'),
      public_ipv4: '',
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      publish_ipv6: false,
      public_domain: 'v6hidden.example.com',
      dns_provider_id: dnsProv.id,
      dns_provider_meta: { zone_id: 'zone-example-001', record_name: 'v6hidden.example.com' },
    });
    await expect(api.post(`/api/v1/nodes/${v6HiddenNode.id}/dns/sync`, {})).rejects.toMatchObject({
      status: 400,
    });

    const targetDomain = 'sync-edge.example.com';
    const node = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('dns-sync-node'),
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      publish_ipv6: true,
      public_domain: targetDomain,
      wg_ip: RFC_NODES.alpha.wg_ip,
      dns_provider_id: dnsProv.id,
      dns_provider_meta: {
        zone_id: 'zone-example-001',
        record_name: targetDomain,
        ttl: '120',
        proxied: 'false',
      },
    });

    await page.context().addCookies(api.toPlaywrightCookies());

    // 2. Disabled Sync DNS button with explanatory title when IPv6 is not published and IPv4 is empty.
    await page.goto(`/nodes/${v6HiddenNode.id}?tab=ip`);
    const disabledSyncBtn = page.getByTestId('node-sync-dns-btn');
    await expect(disabledSyncBtn).toBeVisible();
    await expect(disabledSyncBtn).toBeDisabled();
    await expect(disabledSyncBtn).toHaveAttribute('title', /Publish IPv6 is disabled/i);

    // 3. Mock Cloudflare zone list & sync endpoint response for deterministic offline E2E UI verification.
    let syncCalls = 0;
    let failNextSync = false;
    await page.route('**/api/v1/providers/zones', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          items: [{ id: 'zone-example-001', name: 'example.com', status: 'active' }],
        }),
      });
    });
    await page.route(`**/api/v1/nodes/${node.id}/dns/sync`, async (route) => {
      syncCalls += 1;
      if (failNextSync) {
        await route.fulfill({
          status: 502,
          contentType: 'application/json',
          body: JSON.stringify({ code: 'ip_rotation_failed', error: 'upstream provider timeout' }),
        });
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          ok: true,
          node_id: node.id,
          provider_id: dnsProv.id,
          provider_name: dnsProv.name,
          provider_kind: 'cloudflare',
          domain: targetDomain,
          zone_id: 'zone-example-001',
          changes: [
            {
              type: 'A',
              name: targetDomain,
              action: 'updated',
              zone_id: 'zone-example-001',
              record_id: 'rec-a-1',
              previous_content: '192.0.2.99',
              content: RFC_NODES.alpha.public_ipv4,
              ttl: 120,
              proxied: false,
            },
            {
              type: 'AAAA',
              name: targetDomain,
              action: 'unchanged',
              zone_id: 'zone-example-001',
              record_id: 'rec-aaaa-1',
              content: RFC_NODES.alpha.public_ipv6,
              ttl: 120,
              proxied: false,
            },
          ],
        }),
      });
    });

    await page.goto(`/nodes/${node.id}?tab=ip`);
    const syncBtn = page.getByTestId('node-sync-dns-btn');
    await expect(syncBtn).toBeEnabled();
    await syncBtn.click();

    const confirmDialog = page.getByRole('dialog');
    await expect(confirmDialog).toContainText(targetDomain);
    await expect(confirmDialog).toContainText(RFC_NODES.alpha.public_ipv4);
    await expect(confirmDialog).toContainText(RFC_NODES.alpha.public_ipv6);
    await confirmDialog.getByTestId('node-sync-dns-confirm-btn').click();

    await expect.poll(() => syncCalls).toBe(1);
    await expectToast(page, /DNS synchronized/i);

    const resultBanner = page.getByTestId('node-dns-sync-result');
    await expect(resultBanner).toBeVisible();
    await expect(resultBanner).toContainText(`192.0.2.99 → ${RFC_NODES.alpha.public_ipv4}`);
    await expect(resultBanner).toContainText('Updated');
    await expect(resultBanner).toContainText('Unchanged');

    // Error banner + retry flow.
    failNextSync = true;
    await syncBtn.click();
    await page.getByTestId('node-sync-dns-confirm-btn').click();
    await expect.poll(() => syncCalls).toBe(2);
    await expect(resultBanner).toContainText('upstream provider timeout');
    failNextSync = false;
    await resultBanner.getByRole('button', { name: 'Retry' }).click();
    await expect.poll(() => syncCalls).toBe(3);
    await expect(resultBanner).toContainText('Updated');

    // 4. EditNodeDrawer: unchecked by default; saving without checking skips /dns/sync;
    //    checking with failing /dns/sync persists PATCH and shows warning toast.
    await page.getByRole('button', { name: 'Edit' }).first().click();
    const editDrawer = page.getByRole('dialog');
    const syncCheckbox = editDrawer.getByTestId('edit-node-providers-sync-dns-on-save');
    await expect(syncCheckbox).not.toBeChecked();

    await editDrawer.locator('#edit-node-label').fill('Sync Node Label A');
    await editDrawer.getByTestId('edit-node-save-btn').click();
    await expect(editDrawer).toBeHidden();
    expect(syncCalls).toBe(3);

    failNextSync = true;
    await page.getByRole('button', { name: 'Edit' }).first().click();
    const editDrawer2 = page.getByRole('dialog');
    await editDrawer2.locator('#edit-node-label').fill('Sync Node Label B');
    const syncCheckbox2 = editDrawer2.getByTestId('edit-node-providers-sync-dns-on-save');
    await expect(syncCheckbox2).not.toBeChecked();
    await syncCheckbox2.check();
    await editDrawer2.getByTestId('edit-node-save-btn').click();

    await expect.poll(() => syncCalls).toBe(4);
    await expectToast(page, /Saved, but DNS sync failed/i);

    const persisted = await api.get<{ node: { host_label_base: string } }>(`/api/v1/nodes/${node.id}/detail`);
    expect(persisted.node.host_label_base).toBe('Sync Node Label B');
  });
});
