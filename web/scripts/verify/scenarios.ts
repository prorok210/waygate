import type { Page } from '@playwright/test';

/**
 * Screens `npm run verify:ui` renders and audits.
 * Any new route or interactive overlay state gets a scenario here in the same change.
 */
export interface Scenario {
  name: string;
  path: string;
  /** Limit to specific viewports (defaults to all viewports). */
  viewports?: ViewportName[];
  /** Real user interactions bringing the page into the state under verification. */
  steps?: (page: Page) => Promise<void>;
}

export type ViewportName = 'mobile' | 'desktop';

export const viewports: Record<ViewportName, { width: number; height: number }> = {
  mobile: { width: 390, height: 844 },
  desktop: { width: 1440, height: 900 },
};

export const themes = ['dark'] as const;
export type ThemeName = (typeof themes)[number];

export const scenarios: Scenario[] = [
  { name: 'overview', path: '/' },
  {
    name: 'sidebar-collapsed',
    path: '/',
    viewports: ['desktop'],
    steps: async (page) => {
      const rail = page.getByTestId('sidebar-rail');
      await rail.waitFor({ state: 'visible' });
      await rail.getByTestId('sidebar-toggle').click();
      await page.mouse.move(700, 400);
      await page.waitForFunction(() => {
        const el = document.querySelector('[data-testid="sidebar-rail"]');
        return el?.getAttribute('data-expanded') === 'false' && el.getBoundingClientRect().width <= 66;
      });
    },
  },
  {
    name: 'sidebar-hover-expanded',
    path: '/',
    viewports: ['desktop'],
    steps: async (page) => {
      const rail = page.getByTestId('sidebar-rail');
      await rail.waitFor({ state: 'visible' });
      await rail.getByTestId('sidebar-toggle').click();
      await page.mouse.move(700, 400);
      await page.waitForFunction(() => {
        const el = document.querySelector('[data-testid="sidebar-rail"]');
        return el?.getAttribute('data-expanded') === 'false' && el.getBoundingClientRect().width <= 66;
      });
      await rail.hover();
      await page.waitForFunction(() => {
        const el = document.querySelector('[data-testid="sidebar-rail"]');
        return (
          el?.getAttribute('data-expanded') === 'true' &&
          el?.getAttribute('data-pinned') === 'false' &&
          el.getBoundingClientRect().width >= 230
        );
      });
    },
  },
  {
    name: 'nodes',
    path: '/nodes',
    steps: async (page) => {
      const firstRow = page.locator('tbody tr').first();
      if (await firstRow.isVisible().catch(() => false)) {
        await firstRow.hover();
      }
    },
  },
  { name: 'node-detail', path: '/nodes/1', viewports: ['desktop'] },
  { name: 'node-detail-telemetry', path: '/nodes/1?tab=telemetry', viewports: ['desktop', 'mobile'] },
  { name: 'node-detail-core', path: '/nodes/1?tab=core', viewports: ['desktop', 'mobile'] },
  { name: 'node-core-edit', path: '/nodes/1/core/edit', viewports: ['desktop', 'mobile'] },
  {
    name: 'node-core-inbound-drawer',
    path: '/nodes/1/core/edit',
    viewports: ['desktop', 'mobile'],
    steps: async (page) => {
      const addBtn = page.getByTestId('xray-add-inbound-btn');
      await addBtn.waitFor({ state: 'visible' });
      await addBtn.scrollIntoViewIfNeeded();
      await addBtn.click();
      await page.getByTestId('xray-inbound-drawer-form').waitFor({ state: 'visible' });
    },
  },
  {
    name: 'node-core-edit-tls-split',
    path: '/nodes/1/core/edit',
    viewports: ['desktop', 'mobile'],
    steps: async (page) => {
      const editPrimaryBtn = page.getByTestId('xray-inbound-edit-primary');
      const legacyTlsRadio = page.getByRole('radio', { name: 'TLS 1.3' });
      await editPrimaryBtn.or(legacyTlsRadio).first().waitFor({ state: 'visible' });
      if (await editPrimaryBtn.isVisible().catch(() => false)) {
        await editPrimaryBtn.click();
        const drawer = page.getByTestId('xray-inbound-drawer-form');
        await drawer.waitFor({ state: 'visible' });
        await drawer.getByRole('radio', { name: 'TLS 1.3' }).click();
        await drawer.getByTestId('xray-inbound-split-details').locator('summary').click();
        const splitSwitch = drawer.getByRole('switch', { name: /Enable XHTTP Split/i });
        await splitSwitch.waitFor({ state: 'visible' });
        await splitSwitch.click();
        await drawer.getByTestId('xray-split-download-panel').waitFor({ state: 'visible' });
      } else {
        await legacyTlsRadio.click();
        const splitSwitch = page.getByRole('switch', { name: /Enable XHTTP Split/i });
        await splitSwitch.waitFor({ state: 'visible' });
        await splitSwitch.click();
        await page.getByTestId('xray-split-download-panel').waitFor({ state: 'visible' });
      }
    },
  },
  {
    name: 'node-core-edit-managed-acme',
    path: '/nodes/1/core/edit',
    viewports: ['desktop', 'mobile'],
    steps: async (page) => {
      const editPrimaryBtn = page.getByTestId('xray-inbound-edit-primary');
      await editPrimaryBtn.waitFor({ state: 'visible' });
      await editPrimaryBtn.click();
      const drawer = page.getByTestId('xray-inbound-drawer-form');
      await drawer.waitFor({ state: 'visible' });
      await drawer.getByRole('radio', { name: 'TLS 1.3' }).click();
      await drawer.getByRole('radio', { name: 'Managed ACME' }).click();
      const acmePanel = drawer.getByTestId('xray-inbound-tls-acme-challenge');
      await acmePanel.waitFor({ state: 'visible' });
      await acmePanel.scrollIntoViewIfNeeded();
    },
  },
  {
    name: 'node-core-preview-dialog',
    path: '/nodes/1/core/edit',
    viewports: ['desktop', 'mobile'],
    steps: async (page) => {
      const previewBtn = page.getByTestId('workbench-preview-btn');
      await previewBtn.waitFor({ state: 'visible' });
      await previewBtn.click();
      const previewView = page.getByTestId('node-config-preview-view');
      await previewView.waitFor({ state: 'visible' });
      const vlessTab = previewView.getByRole('tab', { name: 'VLESS' });
      await vlessTab.waitFor({ state: 'visible' });
      await vlessTab.click();
      await previewView.getByTestId('node-config-preview-code').waitFor({ state: 'visible' });
    },
  },
  {
    name: 'node-edit-drawer',
    path: '/nodes/1',
    viewports: ['desktop'],
    steps: async (page) => {
      const btn = page.getByTestId('node-edit-button');
      await btn.waitFor({ state: 'visible' });
      await btn.click();
      await page.getByTestId('node-host-network-settings').waitFor({ state: 'visible' });
    },
  },
  { name: 'node-detail-ip', path: '/nodes/1?tab=ip', viewports: ['desktop', 'mobile'] },
  {
    name: 'xray-install-dialog',
    path: '/nodes/1?tab=core',
    steps: async (page) => {
      const btn = page.getByTestId('core-xray-install-btn');
      await btn.waitFor({ state: 'visible' });
      await btn.click();
      await page.getByRole('dialog').waitFor({ state: 'visible' });
    },
  },
  {
    name: 'add-node-dialog',
    path: '/nodes?action=new',
    viewports: ['desktop'],
    steps: async (page) => {
      await page.getByRole('dialog').waitFor({ state: 'visible' });
    },
  },
  {
    name: 'add-node-join-command',
    path: '/nodes?action=new',
    viewports: ['desktop', 'mobile'],
    steps: async (page) => {
      const dialog = page.getByRole('dialog');
      await dialog.waitFor({ state: 'visible' });
      const generateBtn = dialog.getByTestId('generate-join-command-btn');
      await generateBtn.waitFor({ state: 'visible' });
      await generateBtn.click();
      await page.getByTestId('reverse-join-command-box').waitFor({ state: 'visible' });
    },
  },
  {
    name: 'add-node-server-picker',
    path: '/nodes?action=new',
    viewports: ['desktop', 'mobile'],
    steps: async (page) => {
      const dialog = page.getByRole('dialog');
      await dialog.waitFor({ state: 'visible' });
      const directMode = dialog.getByText(/Direct connection/i);
      if (await directMode.isVisible().catch(() => false)) {
        await directMode.click();
      }
      const bindProviderBtn = dialog.getByTestId('add-node-bind-provider-btn');
      const legacyProviderSelect = dialog.locator('#add-node-ip-provider');
      await bindProviderBtn.or(legacyProviderSelect).first().waitFor({ state: 'visible' });
      if (await bindProviderBtn.isVisible().catch(() => false)) {
        await bindProviderBtn.scrollIntoViewIfNeeded();
        await bindProviderBtn.click();
        await page.locator('[data-provider-id="1"]').click();
      } else {
        await legacyProviderSelect.scrollIntoViewIfNeeded();
        await legacyProviderSelect.click();
        await page.locator('[data-option-value="1"]').click();
      }
      const serverPicker = dialog.getByTestId('add-node-server-discovery');
      await serverPicker.waitFor({ state: 'visible' });
      await serverPicker.scrollIntoViewIfNeeded();
      const legacyLoadBtn = serverPicker.getByRole('button', { name: /Select server from provider/i });
      if (await legacyLoadBtn.isVisible().catch(() => false)) {
        await legacyLoadBtn.click();
      }
      await dialog.locator('#add-node-server-picker').waitFor({ state: 'visible' });
      await serverPicker.scrollIntoViewIfNeeded();
    },
  },
  { name: 'chains', path: '/chains', viewports: ['desktop'] },
  { name: 'chain-detail', path: '/chains/1', viewports: ['desktop'] },
  { name: 'chain-detail-named-inbound', path: '/chains/2', viewports: ['desktop', 'mobile'] },
  { name: 'users', path: '/users', viewports: ['desktop', 'mobile'] },
  {
    name: 'users-expanded',
    path: '/users',
    viewports: ['desktop', 'mobile'],
    steps: async (page) => {
      const desktopBtn = page.getByRole('button', { name: 'Expand details' }).first();
      if (await desktopBtn.isVisible().catch(() => false)) {
        await desktopBtn.click();
        await page
          .locator('table [data-testid="user-expanded-subscriptions"]')
          .first()
          .waitFor({ state: 'visible' });
      } else {
        const mobileBtn = page.getByRole('button', { name: 'Show Details' }).first();
        await mobileBtn.waitFor({ state: 'visible' });
        await mobileBtn.click();
        await page
          .getByTestId('datatable-mobile-cards')
          .getByTestId('user-expanded-subscriptions')
          .first()
          .waitFor({ state: 'visible' });
      }
    },
  },
  {
    name: 'users-ip-popover',
    path: '/users',
    viewports: ['desktop'],
    steps: async (page) => {
      const trigger = page.getByTestId('user-ip-activity-trigger').first();
      await trigger.waitFor({ state: 'visible' });
      await trigger.click();
      await page.getByTestId('user-ip-activity-popover').waitFor({ state: 'visible' });
    },
  },
  {
    name: 'users-delete-dialog',
    path: '/users',
    viewports: ['desktop'],
    steps: async (page) => {
      const delBtn = page.locator('tbody tr').first().getByRole('button', { name: 'Delete' });
      await delBtn.waitFor({ state: 'visible' });
      await delBtn.click();
      await page.getByRole('alertdialog').waitFor({ state: 'visible' });
    },
  },
  { name: 'user-detail', path: '/users/1', viewports: ['desktop', 'mobile'] },
  {
    name: 'subscriptions-chains-popover',
    path: '/subscriptions',
    viewports: ['desktop'],
    steps: async (page) => {
      const trigger = page.getByTestId('subscription-chains-trigger').first();
      await trigger.waitFor({ state: 'visible' });
      await trigger.click();
      await page.getByTestId('subscription-chains-popover').waitFor({ state: 'visible' });
    },
  },
  { name: 'alerts', path: '/alerts', viewports: ['desktop'] },
  { name: 'alerts-rules', path: '/alerts?tab=rules', viewports: ['desktop'] },
  { name: 'gateways', path: '/gateways', viewports: ['desktop', 'mobile'] },
  {
    name: 'gateway-form-dialog',
    path: '/gateways',
    steps: async (page) => {
      const addBtn = page.getByRole('button', { name: /Add Gateway/i }).first();
      await addBtn.waitFor({ state: 'visible' });
      await addBtn.click();
      await page.getByRole('dialog').waitFor({ state: 'visible' });
    },
  },
  { name: 'providers', path: '/providers', viewports: ['desktop', 'mobile'] },
  { name: 'providers-new', path: '/providers/new', viewports: ['desktop', 'mobile'] },
  {
    name: 'add-provider-dialog',
    path: '/providers',
    viewports: ['desktop'],
    steps: async (page) => {
      const addBtn = page.getByRole('button', { name: /Add Provider/i }).first();
      await addBtn.waitFor({ state: 'visible' });
      await addBtn.click();
      await page
        .locator('[role="dialog"], [data-testid="provider-catalog-card-sprintbox"]')
        .first()
        .waitFor({ state: 'visible' });
      const card = page.getByTestId('provider-catalog-card-sprintbox');
      if (await card.isVisible().catch(() => false)) {
        await card.getByRole('button', { name: /^Create$/i }).click();
      }
      await page.getByRole('dialog').waitFor({ state: 'visible' });
    },
  },
  {
    name: 'edit-provider-dialog',
    path: '/providers',
    viewports: ['desktop'],
    steps: async (page) => {
      const firstRow = page.locator('tbody tr').first();
      await firstRow.waitFor({ state: 'visible' });
      await firstRow.click();
      await page.getByRole('dialog').waitFor({ state: 'visible' });
    },
  },
  {
    name: 'node-detail-ip-rotation',
    path: '/nodes/3?tab=ip',
    viewports: ['desktop', 'mobile'],
  },
  {
    name: 'change-node-ip-dialog',
    path: '/nodes/1?tab=ip',
    viewports: ['desktop'],
    steps: async (page) => {
      const btn = page.getByRole('button', { name: /Change IP/i });
      await btn.waitFor({ state: 'visible' });
      await btn.click();
      await page.getByRole('dialog').waitFor({ state: 'visible' });
    },
  },
  { name: 'audit', path: '/audit', viewports: ['desktop'] },
  { name: 'settings', path: '/settings', viewports: ['desktop'] },
  { name: 'settings-system', path: '/settings?tab=system', viewports: ['desktop', 'mobile'] },
  { name: 'subscriptions-mirrors', path: '/subscriptions?tab=mirrors', viewports: ['desktop', 'mobile'] },
  {
    name: 'subscriptions-mirrors-defaults',
    path: '/subscriptions?tab=mirrors&section=defaults',
    viewports: ['desktop', 'mobile'],
  },
  {
    name: 'mirrors-acme-drawer',
    path: '/subscriptions?tab=mirrors',
    viewports: ['desktop'],
    steps: async (page) => {
      const addBtn = page.getByTestId('add-mirror-button');
      await addBtn.waitFor({ state: 'visible' });
      await addBtn.click();
      await page.locator('#mirror-subdomain, #mirror-domain').first().waitFor({ state: 'visible' });
      const subdomainInput = page.locator('#mirror-subdomain');
      if (await subdomainInput.isVisible()) {
        await subdomainInput.fill('acme-eu');
      } else {
        await page.locator('#mirror-domain').fill('acme-eu.example.com');
      }
      const autoDns = page.getByTestId('mirror-auto-dns-checkbox');
      if (!(await autoDns.isVisible())) {
        await page.locator('#mirror-tls-mode').click();
        await page.getByRole('option', { name: /ACME DNS-01/i }).click();
      }
      await autoDns.waitFor({ state: 'visible' });
      await page
        .getByTestId('mirror-preflight-result')
        .waitFor({ state: 'visible', timeout: 5_000 })
        .catch(() => undefined);
    },
  },
  {
    name: 'mirrors-stage3-sni-mux-preflight',
    path: '/subscriptions?tab=mirrors',
    viewports: ['desktop'],
    steps: async (page) => {
      const addBtn = page.getByTestId('add-mirror-button');
      await addBtn.waitFor({ state: 'visible' });
      await addBtn.click();
      await page.locator('#mirror-subdomain, #mirror-domain').first().waitFor({ state: 'visible' });
      const subdomainInput = page.locator('#mirror-subdomain');
      if (await subdomainInput.isVisible()) {
        await subdomainInput.fill('sub-fi');
        const preflightPanel = page.getByTestId('mirror-preflight-result');
        await preflightPanel.waitFor({ state: 'visible' });
        await preflightPanel.scrollIntoViewIfNeeded();
        return;
      }
      await page.locator('#mirror-domain').fill('sub-fi.example.com');
      await page.locator('#mirror-listen-port').fill('443');
      const preflightPanel = page.getByTestId('mirror-preflight-result');
      await preflightPanel.waitFor({ state: 'visible' });
      await preflightPanel.scrollIntoViewIfNeeded();
    },
  },
  { name: 'node-detail-reverse', path: '/nodes/4', viewports: ['desktop'] },
  {
    name: 'subscriptions-delivery-mirrors',
    path: '/subscriptions?sub=1',
    viewports: ['desktop'],
    steps: async (page) => {
      await page.getByRole('group', { name: /Subscription URL sources and mirrors/i }).waitFor({
        state: 'visible',
      });
    },
  },
  {
    name: 'mobile-drawer',
    path: '/',
    viewports: ['mobile'],
    steps: async (page) => {
      const menuBtn = page.locator('header button[aria-expanded]').first();
      await menuBtn.waitFor({ state: 'visible' });
      await menuBtn.click();
      await page.getByRole('dialog').waitFor({ state: 'visible' });
    },
  },
];
