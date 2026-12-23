import { expect, fn, userEvent } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_ME } from '@/app/mocks/fixtures';
import { MOCK_ALERT_EVENTS, MOCK_ALERT_MUTES } from '@/app/mocks/fixturesOps';
import { handlers } from '@/app/mocks/handlers';
import { AppShell } from './AppShell';

const meta = preview.meta({
  title: 'Shell/AppShell',
  component: AppShell,
  parameters: {
    layout: 'fullscreen',
    useMsw: true,
  },
  args: {
    admin: MOCK_ME.admin,
    sseState: 'live' as const,
    ssePaused: false,
    onTogglePauseSSE: fn(),
    onReconnectSSE: fn(),
    firingAlerts: MOCK_ALERT_EVENTS.filter((e) => e.state === 'firing'),
    activeMutes: MOCK_ALERT_MUTES,
    onSignOut: fn(),
    liveSync: false,
    children: (
      <div className="flex flex-col gap-3">
        <h1 className="type-display text-fg">Overview</h1>
        <p className="type-body text-fg-secondary">
          Shell chrome verified independently with docked sidebar, integrated top bar, and deterministic alert
          indicators.
        </p>
      </div>
    ),
  },
  beforeEach({ msw }) {
    window.localStorage.removeItem('waygate.sidebar.expanded');
    msw.use(...handlers);
  },
});

export const DesktopLive = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('heading', { name: 'Overview' })).toBeVisible();
    await expect(canvas.getByTestId('sidebar-rail')).toHaveAttribute('data-expanded', 'true');
    await expect(canvas.getByTestId('sidebar-rail')).toHaveAttribute('data-pinned', 'true');
  },
});

export const DesktopCollapsed = meta.story({
  args: {
    defaultSidebarExpanded: false,
  },
  play: async ({ canvas }) => {
    const rail = canvas.getByTestId('sidebar-rail');
    await expect(rail).toHaveAttribute('data-expanded', 'false');
    await expect(rail).toHaveAttribute('data-pinned', 'false');
  },
});

export const DesktopCollapsedHover = meta.story({
  args: {
    defaultSidebarExpanded: false,
  },
  play: async ({ canvas }) => {
    const rail = canvas.getByTestId('sidebar-rail');
    const header = canvas.getByRole('banner');
    const nodesLink = canvas.getByRole('link', { name: 'Nodes' });
    const alertsLink = canvas.getByRole('link', { name: 'Alerts' });
    await expect(rail).toHaveAttribute('data-expanded', 'false');
    const nodesTopBefore = nodesLink.getBoundingClientRect().top;
    const alertsTopBefore = alertsLink.getBoundingClientRect().top;
    await userEvent.hover(rail);
    await expect(rail).toHaveAttribute('data-expanded', 'true');
    await expect(rail).toHaveAttribute('data-pinned', 'false');
    const headerRect = header.getBoundingClientRect();
    const railRect = rail.getBoundingClientRect();
    await expect(railRect.top).toBeGreaterThanOrEqual(headerRect.bottom - 1);
    await expect(Math.abs(nodesLink.getBoundingClientRect().top - nodesTopBefore)).toBeLessThanOrEqual(1);
    await expect(Math.abs(alertsLink.getBoundingClientRect().top - alertsTopBefore)).toBeLessThanOrEqual(1);
  },
});

export const ClearState = meta.story({
  args: {
    firingAlerts: [],
    activeMutes: [],
    sseState: 'live',
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('button', { name: 'Notifications: 0 active' })).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('button', { name: /Свернуть боковую панель/ })).toBeVisible();
  },
});

export const ViewerReadOnly = meta.story({
  args: {
    admin: {
      id: 3,
      username: 'audit-viewer',
      role: 'viewer',
      totp_enabled: false,
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('viewer-readonly-banner')).toBeVisible();
    await expect(canvas.queryByRole('link', { name: 'Admin Accounts' })).toBeNull();
  },
});

export const LightTheme = meta.story({
  globals: {
    theme: 'light',
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('theme-toggle')).toBeVisible();
    await expect(document.documentElement.getAttribute('data-theme')).toBe('light');
  },
});

export const ElevatedSession = meta.story({
  args: {
    elevatedUntil: new Date(Date.now() + 9 * 60_000).toISOString(),
    onLockStepUp: fn(),
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('elevated-session-pill')).toBeVisible();
    await expect(canvas.getByTestId('elevated-session-pill')).toHaveTextContent(/Elevated/i);
    await expect(canvas.getByTestId('elevated-session-pill')).toHaveTextContent(/Lock now/i);
  },
});

export const ElevatedSessionMobile = meta.story({
  args: {
    elevatedUntil: new Date(Date.now() + 9 * 60_000).toISOString(),
    onLockStepUp: fn(),
  },
  parameters: {
    viewport: {
      options: {
        mobile390: {
          name: 'Mobile 390×844',
          styles: { width: '390px', height: '844px' },
          type: 'mobile',
        },
      },
    },
  },
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
  play: async ({ canvas }) => {
    const pill = canvas.getByTestId('elevated-session-pill');
    const header = canvas.getByRole('banner');
    await expect(pill).toBeVisible();
    await expect(pill.getBoundingClientRect().height).toBeGreaterThanOrEqual(36);
    await expect(header.scrollWidth).toBeLessThanOrEqual(header.clientWidth + 1);
  },
});
