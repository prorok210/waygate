import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { I18nProvider } from '@/i18n';
import { NotFoundPage } from '@/pages/NotFoundPage';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { AppShell, NAV_ITEMS } from '../index';
import { CommandPalette } from '../ui/CommandPalette';

const MOCK_ALERT: Schemas['AlertEventDTO'] = {
  id: 42,
  rule_id: 3,
  rule_name: 'node_unreachable',
  node_id: 9,
  node_name: 'exit-us-03',
  source: 'rule',
  severity: 'critical',
  state: 'firing',
  value: 1,
  message: '203.0.113.77 · agent timeout',
  meta: {},
  fired_at: new Date(Date.now() - 120_000).toISOString(),
  resolved_at: null,
};

const MOCK_MUTED_ALERT: Schemas['AlertEventDTO'] = {
  id: 43,
  rule_id: 4,
  rule_name: 'cpu_high',
  node_id: 10,
  node_name: 'relay-jp-04',
  source: 'rule',
  severity: 'warning',
  state: 'firing',
  value: 92,
  message: 'CPU > 90% for 120s',
  meta: {},
  fired_at: new Date(Date.now() - 180_000).toISOString(),
  resolved_at: null,
};

const MOCK_ACTIVE_MUTE: Schemas['AlertMuteDTO'] = {
  id: 7,
  rule_id: 4,
  rule_name: 'cpu_high',
  node_id: 10,
  node_name: 'relay-jp-04',
  mode: 'duration',
  muted_until: new Date(Date.now() + 3600_000).toISOString(),
  reason: 'Planned maintenance',
  created_by: 'ops-admin',
  created_at: new Date().toISOString(),
};

describe('AppShell, NotificationsDrawer & CommandPalette', () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it('renders docked expanded desktop sidebar by default, supports explicit collapse/pin toggle, and auto-expands on hover/focus when collapsed', async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter initialEntries={['/nodes']}>
          <AppShell
            admin={{ id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true }}
            sseState="live"
            onReconnectSSE={vi.fn()}
            onSignOut={vi.fn()}
          >
            <div>Nodes Body</div>
          </AppShell>
        </TestMemoryRouter>
      </I18nProvider>,
    );

    const sidebar = screen.getByRole('complementary', { name: 'Sidebar rail' });
    expect(within(sidebar).queryByRole('link', { name: 'waygate' })).not.toBeInTheDocument();

    // Single waygate brand link lives in the full-width top header across desktop & mobile
    const header = screen.getByRole('banner');
    const headerBrand = within(header).getByRole('link', { name: 'waygate' });
    expect(headerBrand).toHaveAttribute('href', '/');
    expect(headerBrand.className).not.toContain('lg:hidden');

    // Docked and expanded by default (232px) strictly below the 56px header; main fills full fluid width
    const main = screen.getByRole('main');
    expect(main.className).not.toContain('max-w-[1440px]');
    expect(main.className).not.toContain('mx-auto');
    expect(sidebar).toHaveAttribute('data-expanded', 'true');
    expect(sidebar).toHaveAttribute('data-pinned', 'true');
    expect(sidebar.className).toContain('w-[232px]');
    expect(sidebar.className).toContain('top-14');
    expect(within(sidebar).getByText('Subscriptions')).toBeInTheDocument();

    // Explicit collapse toggle unpins sidebar cleanly to 64px icon rail with tooltips
    const collapseBtn = within(sidebar).getByTestId('sidebar-toggle');
    expect(collapseBtn).toHaveAttribute('aria-expanded', 'true');
    await user.click(collapseBtn);

    expect(sidebar).toHaveAttribute('data-expanded', 'false');
    expect(sidebar).toHaveAttribute('data-pinned', 'false');
    expect(sidebar.className).toContain('w-16');
    expect(sidebar.className).toContain('top-14');
    expect(within(sidebar).getByRole('link', { name: 'Overview' })).toHaveAttribute('title', 'Overview');
    expect(window.localStorage.getItem('waygate.sidebar.expanded')).toBe('false');

    // Hovering collapsed rail auto-expands to 232px floating overlay below header (z-30 < header z-40)
    await user.hover(sidebar);
    expect(sidebar).toHaveAttribute('data-expanded', 'true');
    expect(sidebar).toHaveAttribute('data-pinned', 'false');
    expect(sidebar.className).toContain('w-[232px]');
    expect(sidebar.className).toContain('top-14');
    expect(sidebar.className).toContain('z-30');
    expect(sidebar.className).toContain('shadow-overlay');
    expect(within(sidebar).getByText('Subscriptions')).toBeInTheDocument();

    // Unhovering collapses back to 64px rail
    await user.unhover(sidebar);
    expect(sidebar).toHaveAttribute('data-expanded', 'false');
    expect(sidebar.className).toContain('w-16');

    // Keyboard focus inside collapsed rail auto-expands; Escape collapses back
    within(sidebar).getByRole('link', { name: 'Overview' }).focus();
    await waitFor(() => {
      expect(sidebar).toHaveAttribute('data-expanded', 'true');
    });
    await user.keyboard('{Escape}');
    expect(sidebar).toHaveAttribute('data-expanded', 'false');

    // Explicit expand toggle pins sidebar back to docked 232px
    const expandBtn = within(sidebar).getByTestId('sidebar-toggle');
    expect(expandBtn).toHaveAttribute('aria-expanded', 'false');
    await user.click(expandBtn);

    expect(sidebar).toHaveAttribute('data-expanded', 'true');
    expect(sidebar).toHaveAttribute('data-pinned', 'true');
    expect(sidebar.className).toContain('w-[232px]');
    expect(within(sidebar).getByText('Subscriptions')).toBeInTheDocument();
    expect(window.localStorage.getItem('waygate.sidebar.expanded')).toBe('true');
  });
  it('renders FloatingIconRail (without /cores, with Users & Subscriptions), TopPillNavBar with LiveStatusPill & LangSwitcher, and 5-slot mobile quick nav', async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter initialEntries={['/']}>
          <AppShell
            admin={{ id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true }}
            sseState="live"
            onTogglePauseSSE={vi.fn()}
            onReconnectSSE={vi.fn()}
            firingAlerts={[MOCK_ALERT]}
            onSignOut={vi.fn()}
          >
            <div>Overview Content</div>
          </AppShell>
        </TestMemoryRouter>
      </I18nProvider>,
    );

    const railNav = screen.getByRole('navigation', { name: 'Primary rail navigation' });
    expect(railNav).toBeInTheDocument();
    expect(within(railNav).queryByRole('link', { name: 'Cores & Templates' })).not.toBeInTheDocument();
    expect(within(railNav).queryByRole('link', { name: 'IP Lifecycle' })).not.toBeInTheDocument();
    expect(within(railNav).queryByRole('link', { name: 'Providers' })).not.toBeInTheDocument();
    expect(NAV_ITEMS.some((item) => item.to === '/cores')).toBe(false);
    expect(NAV_ITEMS.some((item) => item.to === '/ip-lifecycle')).toBe(false);
    expect(NAV_ITEMS.some((item) => item.to === '/providers')).toBe(false);
    // Single-item groups omit redundant group headers while multi-item groups retain headers
    const groupHeadersEn = Array.from(railNav.querySelectorAll('.type-header')).map((el) =>
      el.textContent?.trim(),
    );
    expect(groupHeadersEn).toEqual(['Infrastructure', 'Users', 'Operations']);
    expect(within(railNav).getByRole('link', { name: 'Users' })).toHaveAttribute('href', '/users');
    expect(within(railNav).getByRole('link', { name: 'Subscriptions' })).toHaveAttribute(
      'href',
      '/subscriptions',
    );

    // Unified 5-slot mobile bottom bar: Overview / Nodes / Chains / Users / More
    const mobileQuickNav = screen.getByRole('navigation', { name: 'Mobile quick navigation' });
    expect(within(mobileQuickNav).getByRole('link', { name: 'Overview' })).toBeInTheDocument();
    expect(within(mobileQuickNav).getByRole('link', { name: 'Nodes' })).toBeInTheDocument();
    expect(within(mobileQuickNav).getByRole('link', { name: 'Chains' })).toBeInTheDocument();
    expect(within(mobileQuickNav).getByRole('link', { name: 'Users' })).toBeInTheDocument();
    expect(within(mobileQuickNav).queryByRole('link', { name: 'Alerts' })).not.toBeInTheDocument();
    expect(within(mobileQuickNav).getByRole('button', { name: 'More' })).toBeInTheDocument();

    // TopPillNavBar omits the duplicate active-section pill while keeping Logo, Search, SSE, Lang, Bell, Admin
    expect(screen.queryByText('Overview · Cluster Overview')).not.toBeInTheDocument();
    expect(screen.getByText('Live')).toBeInTheDocument();
    const bellBtn = screen.getByRole('button', { name: 'Notifications: 1 active' });
    expect(bellBtn).toBeInTheDocument();
    expect(within(bellBtn).getByTestId('topbar-alerts-count')).toHaveTextContent('1');

    // Expanded sidebar shows numeric counter badge; collapsed shows dot and hover-expand shows numeric badge
    const sidebar = screen.getByRole('complementary', { name: 'Sidebar rail' });
    expect(within(sidebar).getByTestId('rail-alerts-dot')).toHaveTextContent('1');
    await user.click(within(sidebar).getByTestId('sidebar-toggle'));
    expect(within(sidebar).getByTestId('rail-alerts-dot')).toHaveTextContent('');
    await user.hover(sidebar);
    expect(within(sidebar).getByTestId('rail-alerts-dot')).toHaveTextContent('1');
    await user.unhover(sidebar);
    expect(within(sidebar).getByTestId('rail-alerts-dot')).toHaveTextContent('');
    await user.click(within(sidebar).getByTestId('sidebar-toggle'));
    expect(within(sidebar).getByTestId('rail-alerts-dot')).toHaveTextContent('1');

    // LangSwitcher toggles EN -> RU live and keeps single-item headers omitted in RU
    const ruRadio = screen.getByRole('radio', { name: 'Русский' });
    await user.click(ruRadio);
    expect(screen.getByRole('button', { name: 'Уведомления: 1 активный алерт' })).toBeInTheDocument();
    expect(screen.queryByText('Обзор · Состояние кластера')).not.toBeInTheDocument();
    const groupHeadersRu = Array.from(railNav.querySelectorAll('.type-header')).map((el) =>
      el.textContent?.trim(),
    );
    expect(groupHeadersRu).toEqual(['Инфраструктура', 'Пользователи', 'Операции']);
  });

  it('excludes muted firing alerts from Bell count and renders Muted until badge inside NotificationsDrawer', async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter>
          <AppShell
            admin={{ id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true }}
            sseState="live"
            onReconnectSSE={vi.fn()}
            firingAlerts={[MOCK_ALERT, MOCK_MUTED_ALERT]}
            activeMutes={[MOCK_ACTIVE_MUTE]}
            onMuteAlert1h={vi.fn()}
            onSignOut={vi.fn()}
          >
            <div>Body</div>
          </AppShell>
        </TestMemoryRouter>
      </I18nProvider>,
    );

    // 2 firing alerts, 1 muted -> Bell reports 1 active (unmuted)
    const bellBtn = screen.getByRole('button', { name: 'Notifications: 1 active' });
    await user.click(bellBtn);

    const dialog = screen.getByRole('dialog', { name: 'Notifications' });
    expect(dialog).toHaveAttribute('aria-modal', 'true');
    expect(within(dialog).getByText('1 Active')).toBeInTheDocument();
    expect(within(dialog).getByText(/Muted until/)).toBeInTheDocument();
    expect(within(dialog).getAllByRole('button', { name: 'Mute 1h' })).toHaveLength(1);
  });

  it('opens NotificationsDrawer with aria-modal=true, traps focus, switches tabs via keyboard, shows empty state, and restores focus on Escape', async () => {
    const user = userEvent.setup({ delay: null });
    const { rerender } = render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter>
          <AppShell
            admin={{ id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true }}
            sseState="live"
            onReconnectSSE={vi.fn()}
            firingAlerts={[MOCK_ALERT, MOCK_MUTED_ALERT]}
            activeMutes={[MOCK_ACTIVE_MUTE]}
            onSignOut={vi.fn()}
          >
            <div>Body</div>
          </AppShell>
        </TestMemoryRouter>
      </I18nProvider>,
    );

    const bellBtn = screen.getByRole('button', { name: 'Notifications: 1 active' });
    expect(bellBtn).toHaveAttribute('aria-expanded', 'false');

    await user.click(bellBtn);
    expect(bellBtn).toHaveAttribute('aria-expanded', 'true');
    const dialog = screen.getByRole('dialog', { name: 'Notifications' });
    expect(dialog).toBeInTheDocument();
    expect(dialog).toHaveAttribute('aria-modal', 'true');
    expect(within(dialog).getByText('node_unreachable')).toBeInTheDocument();
    expect(within(dialog).getByText('cpu_high')).toBeInTheDocument();

    // Focus remains trapped inside Drawer on Tab
    for (let i = 0; i < 12; i += 1) {
      await user.tab();
      expect(dialog.contains(document.activeElement)).toBe(true);
    }

    // Keyboard navigation across Radix Tabs (ArrowRight / Home / End)
    const allTab = within(dialog).getByRole('tab', { name: 'All firing' });
    const firingTab = within(dialog).getByRole('tab', { name: 'Unmuted' });

    allTab.focus();
    await user.keyboard('{ArrowRight}');
    expect(firingTab).toHaveAttribute('aria-selected', 'true');
    expect(document.activeElement).toBe(firingTab);
    expect(within(dialog).getByText('node_unreachable')).toBeInTheDocument();
    expect(within(dialog).queryByText('cpu_high')).not.toBeInTheDocument();

    await user.keyboard('{Home}');
    expect(allTab).toHaveAttribute('aria-selected', 'true');

    await user.keyboard('{End}');
    expect(firingTab).toHaveAttribute('aria-selected', 'true');

    // Escape closes and restores focus to Bell button
    await user.keyboard('{Escape}');
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Notifications' })).not.toBeInTheDocument();
    });
    expect(document.activeElement).toBe(bellBtn);

    // Close button also restores focus to Bell button
    await user.click(bellBtn);
    await user.click(screen.getByRole('button', { name: 'Close notifications' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Notifications' })).not.toBeInTheDocument();
    });
    expect(document.activeElement).toBe(bellBtn);

    // Verify empty state when no alerts
    rerender(
      <I18nProvider initialLang="en">
        <TestMemoryRouter>
          <AppShell
            admin={{ id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true }}
            sseState="live"
            onReconnectSSE={vi.fn()}
            firingAlerts={[]}
            onSignOut={vi.fn()}
          >
            <div>Body</div>
          </AppShell>
        </TestMemoryRouter>
      </I18nProvider>,
    );

    await user.click(screen.getByRole('button', { name: 'Notifications: 0 active' }));
    expect(screen.getByText('All clear · No active alerts')).toBeInTheDocument();
  });

  it('opens CommandPalette via Cmd/Ctrl+K on common/ui Dialog, filters entities, and navigates with keyboard', async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter>
          <AppShell
            admin={{ id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true }}
            sseState="polling"
            onReconnectSSE={vi.fn()}
            onSignOut={vi.fn()}
            commandEntities={[
              {
                id: 'node-1',
                group: 'Nodes',
                title: 'edge-eu-01',
                subtitle: '192.0.2.10 · xray',
                to: '/nodes/1',
              },
            ]}
          >
            <div>Body</div>
          </AppShell>
        </TestMemoryRouter>
      </I18nProvider>,
    );

    expect(screen.getByText('Polling (15s)')).toBeInTheDocument();

    await user.keyboard('{Control>}k{/Control}');
    const dialog = await screen.findByRole('dialog', { name: 'Command palette and search' });
    expect(dialog).toHaveAttribute('aria-modal', 'true');
    const combo = within(dialog).getByRole('combobox');
    expect(combo).toBeInTheDocument();

    await user.type(combo, 'edge-eu-01');
    expect(screen.getByRole('option', { name: /edge-eu-01/ })).toBeInTheDocument();

    await user.keyboard('{Enter}');
    await waitFor(() => {
      expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
    });
  });

  it('resets CommandPalette query and activeIndex across controlled open transitions', async () => {
    const user = userEvent.setup({ delay: null });
    const { rerender } = render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter>
          <CommandPalette open={true} onOpenChange={vi.fn()} />
        </TestMemoryRouter>
      </I18nProvider>,
    );

    const combo = screen.getByRole('combobox');
    await user.type(combo, 'gateways');
    expect(combo).toHaveValue('gateways');
    await user.keyboard('{ArrowDown}');

    rerender(
      <I18nProvider initialLang="en">
        <TestMemoryRouter>
          <CommandPalette open={false} onOpenChange={vi.fn()} />
        </TestMemoryRouter>
      </I18nProvider>,
    );

    rerender(
      <I18nProvider initialLang="en">
        <TestMemoryRouter>
          <CommandPalette open={true} onOpenChange={vi.fn()} />
        </TestMemoryRouter>
      </I18nProvider>,
    );

    const reopenedCombo = screen.getByRole('combobox');
    expect(reopenedCombo).toHaveValue('');
    const options = screen.getAllByRole('option');
    expect(options[0]).toHaveAttribute('aria-selected', 'true');
  });

  it('moves focus into Mobile navigation Drawer, traps Tab, and restores focus to trigger on Escape and Close', async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter initialEntries={['/']}>
          <AppShell
            admin={{ id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true }}
            sseState="live"
            onReconnectSSE={vi.fn()}
            onSignOut={vi.fn()}
          >
            <div>Overview Content</div>
          </AppShell>
        </TestMemoryRouter>
      </I18nProvider>,
    );

    const trigger = screen.getByRole('button', { name: 'Open navigation menu' });
    trigger.focus();
    expect(document.activeElement).toBe(trigger);

    await user.click(trigger);

    const dialog = await screen.findByRole('dialog', { name: 'Mobile navigation' });
    expect(dialog).toHaveAttribute('aria-modal', 'true');
    await waitFor(() => {
      expect(dialog.contains(document.activeElement)).toBe(true);
    });

    for (let i = 0; i < 20; i += 1) {
      await user.tab();
      expect(dialog.contains(document.activeElement)).toBe(true);
    }

    await user.keyboard('{Escape}');
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Mobile navigation' })).not.toBeInTheDocument();
    });
    expect(document.activeElement).toBe(trigger);

    // Reopen via More button in 5-slot mobile quick nav and close via Close navigation button
    const moreBtn = screen.getByRole('button', { name: 'More' });
    await user.click(moreBtn);
    const reopened = await screen.findByRole('dialog', { name: 'Mobile navigation' });
    expect(within(reopened).getByRole('link', { name: 'Users' })).toBeInTheDocument();
    expect(within(reopened).getByRole('link', { name: 'Subscriptions' })).toBeInTheDocument();
    expect(within(reopened).queryByRole('link', { name: 'Providers' })).not.toBeInTheDocument();
    const mobileHeaders = Array.from(reopened.querySelectorAll('.type-header')).map((el) =>
      el.textContent?.trim(),
    );
    expect(mobileHeaders).toEqual(['Infrastructure', 'Users', 'Operations', 'System']);
    await user.click(within(reopened).getByRole('button', { name: 'Close navigation' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Mobile navigation' })).not.toBeInTheDocument();
    });
    expect(document.activeElement).toBe(moreBtn);
  });

  it('keeps pinned sidebar open on nav clicks, restores collapsed state on remount, and dismisses floating hover overlay on nav click', async () => {
    const user = userEvent.setup({ delay: null });
    const { unmount } = render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter initialEntries={['/']}>
          <AppShell
            admin={{ id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true }}
            sseState="live"
            onReconnectSSE={vi.fn()}
            onSignOut={vi.fn()}
          >
            <div>Overview Content</div>
          </AppShell>
        </TestMemoryRouter>
      </I18nProvider>,
    );

    const sidebar = screen.getByRole('complementary', { name: 'Sidebar rail' });
    expect(sidebar).toHaveAttribute('data-expanded', 'true');
    expect(sidebar).toHaveAttribute('data-pinned', 'true');

    await user.click(within(sidebar).getByRole('link', { name: 'Nodes' }));
    expect(sidebar).toHaveAttribute('data-expanded', 'true');

    await user.click(within(sidebar).getByTestId('sidebar-toggle'));
    expect(sidebar).toHaveAttribute('data-expanded', 'false');
    expect(sidebar).toHaveAttribute('data-pinned', 'false');
    unmount();

    render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter initialEntries={['/nodes']}>
          <AppShell
            admin={{ id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true }}
            sseState="live"
            onReconnectSSE={vi.fn()}
            onSignOut={vi.fn()}
          >
            <div>Nodes Content</div>
          </AppShell>
        </TestMemoryRouter>
      </I18nProvider>,
    );

    const remountedSidebar = screen.getByRole('complementary', { name: 'Sidebar rail' });
    expect(remountedSidebar).toHaveAttribute('data-expanded', 'false');
    expect(remountedSidebar).toHaveAttribute('data-pinned', 'false');
    expect(remountedSidebar.className).toContain('w-16');

    // Hover expands floating overlay; clicking a nav link dismisses overlay back to 64px
    await user.hover(remountedSidebar);
    expect(remountedSidebar).toHaveAttribute('data-expanded', 'true');
    await user.click(within(remountedSidebar).getByRole('link', { name: 'Chains' }));
    expect(remountedSidebar).toHaveAttribute('data-expanded', 'false');
    expect(remountedSidebar.className).toContain('w-16');
  });

  it('renders NotFoundPage cleanly with localized copy and back link', () => {
    render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter initialEntries={['/missing-route']}>
          <NotFoundPage />
        </TestMemoryRouter>
      </I18nProvider>,
    );

    expect(screen.getByRole('heading', { name: 'Page Not Found' })).toBeInTheDocument();
    expect(screen.getByText('/missing-route')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to Overview' })).toHaveAttribute('href', '/');
  });

  it('shows read-only viewer banner and hides Admin Accounts navigation for non-owners', () => {
    render(
      <I18nProvider initialLang="en">
        <TestMemoryRouter initialEntries={['/']}>
          <AppShell
            admin={{ id: 3, username: 'audit-viewer', role: 'viewer', totp_enabled: false }}
            sseState="live"
            onReconnectSSE={vi.fn()}
            onSignOut={vi.fn()}
          >
            <div>Overview Content</div>
          </AppShell>
        </TestMemoryRouter>
      </I18nProvider>,
    );

    expect(screen.getByTestId('viewer-readonly-banner')).toHaveTextContent('Read-only viewer session');
    const sidebar = screen.getByRole('complementary', { name: 'Sidebar rail' });
    expect(within(sidebar).queryByRole('link', { name: 'Admin Accounts' })).not.toBeInTheDocument();
    expect(within(sidebar).queryByRole('link', { name: 'Account Security' })).not.toBeInTheDocument();
  });

  it('localizes CommandPalette group headings in RU, deduplicates entries, and keeps active subtitle readable', () => {
    render(
      <I18nProvider initialLang="ru">
        <TestMemoryRouter initialEntries={['/']}>
          <CommandPalette
            open={true}
            onOpenChange={vi.fn()}
            adminRole="owner"
            entities={[
              {
                id: 'node-1',
                group: 'Nodes',
                title: 'edge-ru-01',
                subtitle: '198.51.100.1 · xray',
                to: '/nodes/1',
              },
              {
                id: 'chain-1',
                group: 'Chains',
                title: 'eu-relay',
                subtitle: ':443 · 2 хопа',
                to: '/chains/1',
              },
            ]}
          />
        </TestMemoryRouter>
      </I18nProvider>,
    );

    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByText('Навигация')).toBeInTheDocument();
    expect(within(dialog).getByText('Быстрые действия')).toBeInTheDocument();
    expect(within(dialog).queryByText('Nodes')).not.toBeInTheDocument();
    expect(within(dialog).queryByText('Chains')).not.toBeInTheDocument();
    // Create Chain appears only once (in Quick Actions, not duplicated in Navigation)
    expect(within(dialog).getAllByRole('option', { name: /Создать цепочку/ })).toHaveLength(1);
    const activeOption = within(dialog).getAllByRole('option')[0]!;
    expect(activeOption).toHaveAttribute('aria-selected', 'true');
    expect(activeOption.querySelector('.text-fg-secondary')).not.toBeNull();
  });
});
