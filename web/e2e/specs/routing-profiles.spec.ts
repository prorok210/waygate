import { selectRadixOption } from '../fixtures/radix-select';
import { RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { apiSeed, expect, expectToast, test } from '../fixtures/waygated-harness';

test.describe('Routing Profiles (Xray L7 & HAProxy L4)', () => {
  test('creates Xray and HAProxy profiles, enforces 409 delete conflict when bound, and deletes after unbinding', async ({
    api,
    harness,
    resetState,
    page,
  }) => {
    await resetState();

    const xrayNode = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('rp-e2e-xray'),
      public_domain: 'rp-e2e-xray.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
      core_type: 'xray',
    });

    await page.context().addCookies(api.toPlaywrightCookies());

    await page.goto('/settings?tab=routing');
    await expect(page.getByRole('heading', { name: 'Routing Profiles', exact: true })).toBeVisible();

    // Create Xray L7 profile via UI.
    await page.getByRole('button', { name: 'New Profile' }).click();
    await page.getByLabel(/Profile Name/i).fill('e2e-xray-block');
    await page.getByLabel(/Domains/i).fill('geosite:category-ads');
    await page.getByRole('button', { name: 'Create Profile' }).click();
    await expectToast(page, /Routing profile created/i);
    await expect(page.getByTestId('routing-profile-row-e2e-xray-block')).toBeVisible();

    // Create HAProxy L4 profile via UI.
    await page.getByRole('button', { name: 'New Profile' }).click();
    await page.getByLabel(/Profile Name/i).fill('e2e-ha-guard');
    await selectRadixOption(page, page.getByLabel(/Core Type/i), 'haproxy');
    await page.getByLabel(/Source CIDRs/i).fill('203.0.113.0/24');
    await page.getByRole('button', { name: 'Create Profile' }).click();
    await expectToast(page, /Routing profile created/i);
    await expect(page.getByTestId('routing-profile-row-e2e-ha-guard')).toBeVisible();

    // Bind Xray profile on the node edit page.
    await page.goto(`/nodes/${xrayNode.id}/core/edit`);
    await expect(page.getByRole('heading', { name: 'Routing Profiles', exact: true })).toBeVisible();
    await page.getByRole('switch', { name: 'e2e-xray-block' }).click();
    await page.getByRole('button', { name: 'Save Bindings' }).click();
    await expectToast(page, /Node routing profiles updated/i);

    // Attempting to delete the bound profile surfaces 409 protection.
    await page.goto('/settings?tab=routing');
    await page
      .getByTestId('routing-profile-row-e2e-xray-block')
      .getByRole('button', { name: 'Delete' })
      .click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click();
    await expectToast(page, /Unbind this profile/i);
    await expect(page.getByTestId('routing-profile-row-e2e-xray-block')).toBeVisible();

    // Unbind Xray profile on the node edit page, then delete both profiles cleanly.
    await page.goto(`/nodes/${xrayNode.id}/core/edit`);
    await expect(page.getByRole('heading', { name: 'Routing Profiles', exact: true })).toBeVisible();
    await page.getByRole('switch', { name: 'e2e-xray-block' }).click();
    await page.getByRole('button', { name: 'Save Bindings' }).click();
    await expectToast(page, /Node routing profiles updated/i);

    await page.goto('/settings?tab=routing');
    await page
      .getByTestId('routing-profile-row-e2e-xray-block')
      .getByRole('button', { name: 'Delete' })
      .click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click();
    await expectToast(page, /Routing profile deleted/i);
    await expect(page.getByTestId('routing-profile-row-e2e-xray-block')).toHaveCount(0);

    await page
      .getByTestId('routing-profile-row-e2e-ha-guard')
      .getByRole('button', { name: 'Delete' })
      .click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click();
    await expectToast(page, /Routing profile deleted/i);
    await expect(page.getByTestId('routing-profile-row-e2e-ha-guard')).toHaveCount(0);
  });
});
