import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_ME } from '@/app/mocks/fixtures';
import { MOCK_ALERT_EVENTS, MOCK_ALERT_MUTES, MOCK_IP_ROTATIONS } from '@/app/mocks/fixturesOps';
import { handlers } from '@/app/mocks/handlers';
import { AppShell } from './AppShell';

const meta = preview.meta({
  title: 'Shell/AppShell',
  component: AppShell,
  parameters: {
    layout: 'fullscreen',
    a11y: {
      // Base 43b49cc TopPillNavBar search/admin buttons expose decorative kbd/initials not in aria-label (WCAG 2.5.3).
      config: { rules: [{ id: 'label-content-name-mismatch', enabled: false }] },
    },
  },
  args: {
    admin: MOCK_ME.admin,
    sseState: 'live' as const,
    ssePaused: false,
    onTogglePauseSSE: fn(),
    onReconnectSSE: fn(),
    firingAlerts: MOCK_ALERT_EVENTS.filter((e) => e.state === 'firing'),
    activeMutes: MOCK_ALERT_MUTES,
    rotations: MOCK_IP_ROTATIONS,
    activeRotation: MOCK_IP_ROTATIONS[0] ?? null,
    onSignOut: fn(),
    liveSync: false,
    children: (
      <div className="flex flex-col gap-3 py-4">
        <h1 className="type-display text-fg">Overview</h1>
        <p className="type-body text-fg-secondary">
          Shell chrome verified independently with deterministic alert and rotation badges.
        </p>
      </div>
    ),
  },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
});

export const DesktopLive = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('heading', { name: 'Overview' })).toBeVisible();
  },
});
