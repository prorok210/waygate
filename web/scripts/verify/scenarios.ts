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
  /** Locale override (defaults to 'en'). */
  locale?: 'en' | 'ru';
  /** Theme override (defaults to run matrix theme). */
  theme?: 'dark' | 'light';
  /** Mocked /api/v1/auth/me role override for RBAC visual checks. */
  role?: 'owner' | 'operator' | 'viewer';
  /** Real user interactions bringing the page into the state under verification. */
  steps?: (page: Page) => Promise<void>;
}

export type ViewportName = 'mobile' | 'desktop';

export const viewports: Record<ViewportName, { width: number; height: number }> = {
  mobile: { width: 390, height: 844 },
  desktop: { width: 1440, height: 900 },
};

export const themes = ['dark'] as const;
export type ThemeName = 'dark' | 'light';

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
      if ((page.viewportSize()?.width ?? 1440) < 768) return;
      const firstRow = page.locator('tbody tr').first();
      await firstRow.waitFor({ state: 'visible' });
      await firstRow.hover();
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
      await editPrimaryBtn.waitFor({ state: 'visible' });
      await editPrimaryBtn.click();
      const drawer = page.getByTestId('xray-inbound-drawer-form');
      await drawer.waitFor({ state: 'visible' });
      await drawer.getByRole('radio', { name: 'TLS 1.3' }).click();
      await drawer.getByTestId('xray-inbound-split-details').locator('summary').click();
      const splitSwitch = drawer.getByRole('switch', { name: /Enable XHTTP Split/i });
      await splitSwitch.waitFor({ state: 'visible' });
      await splitSwitch.click();
      await drawer.getByTestId('xray-split-download-panel').waitFor({ state: 'visible' });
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
  {
    name: 'node-ip-checks-drawer',
    path: '/nodes/1',
    viewports: ['desktop', 'mobile'],
    steps: async (page) => {
      const historyBtn = page.getByTestId('node-ip-checks-history-btn');
      await historyBtn.waitFor({ state: 'visible' });
      await historyBtn.click();
      await page.getByTestId('node-ip-checks-drawer').waitFor({ state: 'visible' });
    },
  },
  {
    name: 'node-tls-certs-drawer',
    path: '/nodes/5',
    viewports: ['desktop', 'mobile'],
    steps: async (page) => {
      const certChip = page
        .locator('[data-testid^="node-tls-cert-chip-"], [data-testid="node-tls-certs-open-btn"]')
        .first();
      await certChip.waitFor({ state: 'visible' });
      await certChip.click();
      await page.getByTestId('node-tls-certs-card').waitFor({ state: 'visible' });
    },
  },
  {
    name: 'xray-install-dialog',
    path: '/nodes/1?tab=core',
    steps: async (page) => {
      const moreBtn = page.getByTestId('core-more-actions-btn');
      const directBtn = page.getByTestId('core-xray-install-btn');
      await moreBtn.or(directBtn).first().waitFor({ state: 'visible' });
      if (await moreBtn.isVisible()) {
        await moreBtn.click();
        await page.getByRole('menuitem', { name: /Update Xray|Install Xray/i }).click();
      } else {
        await directBtn.click();
      }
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
    name: 'add-node-dns-provider',
    path: '/nodes?action=new',
    viewports: ['desktop', 'mobile'],
    steps: async (page) => {
      const dialog = page.getByRole('dialog');
      await dialog.waitFor({ state: 'visible' });
      const directMode = dialog.getByRole('radio', { name: /Direct connection/i });
      await directMode.waitFor({ state: 'visible' });
      await directMode.click();
      const settingsToggle = dialog.getByTestId('node-settings-toggle');
      await settingsToggle.waitFor({ state: 'visible' });
      if ((await settingsToggle.getAttribute('aria-expanded')) !== 'true') {
        await settingsToggle.click();
      }
      const bindProviderBtn = dialog.getByTestId('add-node-bind-provider-btn');
      await bindProviderBtn.scrollIntoViewIfNeeded();
      await bindProviderBtn.click();
      await page.locator('[data-provider-id="2"]').click();
      const dnsEditor = dialog.getByTestId('add-node-dns-dns-editor');
      await dnsEditor.waitFor({ state: 'visible' });
      await dnsEditor.scrollIntoViewIfNeeded();
    },
  },
  { name: 'chains', path: '/chains', viewports: ['desktop'] },
  {
    name: 'chain-detail-drawer',
    path: '/chains',
    viewports: ['desktop'],
    steps: async (page) => {
      const firstRow = page.locator('tbody tr').first().locator('td').first();
      await firstRow.waitFor({ state: 'visible' });
      await firstRow.click();
      await page.getByTestId('chain-detail-drawer').waitFor({ state: 'visible' });
    },
  },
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
    name: 'gateway-detail-drawer',
    path: '/gateways?gateway=1',
    viewports: ['desktop'],
    steps: async (page) => {
      await page.getByTestId('gateway-detail-drawer').waitFor({ state: 'visible' });
    },
  },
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
  { name: 'settings-dns', path: '/settings?tab=dns', viewports: ['desktop', 'mobile'] },
  {
    name: 'add-provider-dialog',
    path: '/settings?tab=dns',
    viewports: ['desktop'],
    steps: async (page) => {
      const addBtn = page.getByRole('button', { name: /Add (DNS )?Provider/i }).first();
      await addBtn.waitFor({ state: 'visible' });
      await addBtn.click();
      await page.getByRole('dialog').waitFor({ state: 'visible' });
    },
  },
  {
    name: 'provider-detail-drawer',
    path: '/settings?tab=dns',
    viewports: ['desktop'],
    steps: async (page) => {
      const firstRow = page.locator('tbody tr').first().locator('td').first();
      await firstRow.waitFor({ state: 'visible' });
      await firstRow.click();
      await page.getByTestId('provider-detail-drawer').waitFor({ state: 'visible' });
    },
  },
  {
    name: 'edit-provider-dialog',
    path: '/settings?tab=dns',
    viewports: ['desktop'],
    steps: async (page) => {
      const firstRow = page.locator('tbody tr').first();
      await firstRow.waitFor({ state: 'visible' });
      await firstRow.click();
      await page.getByRole('dialog').waitFor({ state: 'visible' });
      const editBtn = page.getByTestId('provider-detail-edit-button');
      if (await editBtn.isVisible().catch(() => false)) {
        await editBtn.click();
        await page.getByRole('dialog').waitFor({ state: 'visible' });
      }
    },
  },
  {
    name: 'node-detail-ip-drift',
    path: '/nodes/3',
    viewports: ['desktop', 'mobile'],
  },
  {
    name: 'node-detail-sync-dns-dialog',
    path: '/nodes/1',
    viewports: ['desktop'],
    steps: async (page) => {
      const dnsChip = page.getByTestId('node-dns-provider-chip');
      const ipTab = page.locator('#node-tab-ip');
      await dnsChip.or(ipTab).first().waitFor({ state: 'visible' });
      if (await dnsChip.isVisible()) {
        await dnsChip.click();
        await page.getByTestId('node-dns-provider-drawer').waitFor({ state: 'visible' });
      } else {
        await ipTab.click();
      }
      const btn = page.getByTestId('node-sync-dns-btn');
      await btn.waitFor({ state: 'visible' });
      await btn.click();
      await page.getByTestId('node-sync-dns-confirm-btn').waitFor({ state: 'visible' });
    },
  },
  { name: 'audit', path: '/audit', viewports: ['desktop'] },
  { name: 'settings', path: '/settings', viewports: ['desktop'] },
  {
    name: 'settings-core',
    path: '/settings?tab=clients&section=templates',
    viewports: ['desktop', 'mobile'],
  },
  { name: 'settings-system', path: '/settings?tab=access&section=system', viewports: ['desktop', 'mobile'] },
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
      const advToggle = page.getByTestId('mirror-advanced-toggle');
      await autoDns.or(advToggle).first().waitFor({ state: 'visible' });
      if ((await advToggle.count()) > 0 && !(await autoDns.isVisible())) {
        await advToggle.click();
      }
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
      const advToggle = page.getByTestId('mirror-advanced-toggle');
      const listenPort = page.locator('#mirror-listen-port');
      await listenPort.or(advToggle).first().waitFor({ state: 'visible' });
      if ((await advToggle.count()) > 0 && (await advToggle.getAttribute('aria-expanded')) !== 'true') {
        await advToggle.click();
      }
      await listenPort.fill('443');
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
  { name: 'settings-admins', path: '/settings?tab=access&section=admins', viewports: ['desktop', 'mobile'] },
  { name: 'nodes-ru', path: '/nodes', locale: 'ru', viewports: ['desktop', 'mobile'] },
  { name: 'chains-ru', path: '/chains', locale: 'ru', viewports: ['desktop'] },
  { name: 'subscriptions-ru', path: '/subscriptions', locale: 'ru', viewports: ['desktop', 'mobile'] },
  { name: 'settings-ru-desktop', path: '/settings', locale: 'ru', viewports: ['desktop'] },
  { name: 'account-sessions', path: '/account?tab=sessions', viewports: ['desktop', 'mobile'] },
  { name: 'node-detail-singbox-core', path: '/nodes/5?tab=core', viewports: ['desktop'] },
  { name: 'overview-ru', path: '/', locale: 'ru', viewports: ['desktop', 'mobile'] },
  { name: 'settings-ru-mobile', path: '/settings', locale: 'ru', viewports: ['mobile'] },
  { name: 'overview-viewer', path: '/', role: 'viewer', viewports: ['desktop', 'mobile'] },
  { name: 'overview-light', path: '/', theme: 'light', viewports: ['desktop', 'mobile'] },
  { name: 'nodes-light', path: '/nodes', theme: 'light', viewports: ['desktop', 'mobile'] },
  { name: 'settings-light', path: '/settings', theme: 'light', viewports: ['desktop'] },
  {
    name: 'chain-detail-fit',
    path: '/chains/1',
    viewports: ['desktop'],
    steps: async (page) => {
      const fitBtn = page.getByTestId('canvas-zoom-fit-btn');
      await fitBtn.waitFor({ state: 'visible' });
      await fitBtn.click();
      await page.locator('main').waitFor({ state: 'visible' });
    },
  },
];
