import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import type { AlertEventDTO, IPRotationDTO } from '../../../api/types';
import { AppShell } from '../AppShell';
import { CommandPalette } from '../CommandPalette';

const MOCK_ALERT: AlertEventDTO = {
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

const MOCK_ROTATION: IPRotationDTO = {
  id: 14,
  node_id: 9,
  node_name: 'exit-us-03',
  provider_id: null,
  old_ipv4: '203.0.113.77',
  new_ipv4: '203.0.113.105',
  old_ipv6: '',
  new_ipv6: '',
  state: 'verifying',
  plan: null,
  rollback: null,
  error: '',
  created_at: new Date().toISOString(),
  updated_at: new Date().toISOString(),
};

describe('AppShell, NotificationsCenter & CommandPalette', () => {
  it('uses FloatingIconRail as sole primary nav with no DomainTrack pills in TopPillNavBar', () => {
    render(
      <MemoryRouter initialEntries={['/']}>
        <AppShell
          admin={{ id: 1, username: 'ops-admin', totp_enabled: true }}
          sseState="live"
          onReconnectSSE={vi.fn()}
          firingAlerts={[MOCK_ALERT]}
          rotations={[MOCK_ROTATION]}
          activeRotation={MOCK_ROTATION}
          onSignOut={vi.fn()}
        >
          <div>Overview Content</div>
        </AppShell>
      </MemoryRouter>,
    );

    expect(screen.getByRole('navigation', { name: 'Primary rail navigation' })).toBeInTheDocument();
    const mobileQuickNav = screen.getByRole('navigation', { name: 'Mobile quick navigation' });
    expect(within(mobileQuickNav).getByText('Users')).toBeInTheDocument();
    expect(within(mobileQuickNav).queryByText('Users & Subscriptions')).not.toBeInTheDocument();
    expect(screen.getByText('Overview · Cluster Overview')).toBeInTheDocument();
    expect(screen.getByText('Rot #14 · Verifying')).toBeInTheDocument();
    expect(screen.getByText('Live · 15s')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Notifications: 1 active' })).toBeInTheDocument();
  });

  it('opens NotificationsCenter popover, switches tabs, renders empty state, and restores Bell focus on Escape', async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <MemoryRouter>
        <AppShell
          admin={{ id: 1, username: 'ops-admin', totp_enabled: true }}
          sseState="live"
          onReconnectSSE={vi.fn()}
          firingAlerts={[MOCK_ALERT]}
          rotations={[MOCK_ROTATION]}
          onSignOut={vi.fn()}
        >
          <div>Body</div>
        </AppShell>
      </MemoryRouter>,
    );

    const bellBtn = screen.getByRole('button', { name: 'Notifications: 1 active' });
    expect(bellBtn).toHaveAttribute('aria-expanded', 'false');

    await user.click(bellBtn);
    expect(bellBtn).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('dialog', { name: 'Notifications' })).toBeInTheDocument();
    expect(screen.getByText('node_unreachable')).toBeInTheDocument();
    expect(screen.getByText('ip_rotations · #14')).toBeInTheDocument();

    // Switch to System tab -> hides firing alert, shows rotation
    await user.click(screen.getByRole('tab', { name: 'System' }));
    expect(screen.queryByText('node_unreachable')).not.toBeInTheDocument();
    expect(screen.getByText('ip_rotations · #14')).toBeInTheDocument();

    // Escape closes and restores focus to Bell button
    await user.keyboard('{Escape}');
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Notifications' })).not.toBeInTheDocument();
    });
    expect(document.activeElement).toBe(bellBtn);

    // Verify empty state when no alerts/rotations
    rerender(
      <MemoryRouter>
        <AppShell
          admin={{ id: 1, username: 'ops-admin', totp_enabled: true }}
          sseState="live"
          onReconnectSSE={vi.fn()}
          firingAlerts={[]}
          rotations={[]}
          onSignOut={vi.fn()}
        >
          <div>Body</div>
        </AppShell>
      </MemoryRouter>,
    );

    await user.click(screen.getByRole('button', { name: 'Notifications: 0 active' }));
    expect(screen.getByText('All clear · No active alerts')).toBeInTheDocument();
  });

  it('opens CommandPalette via Cmd/Ctrl+K, filters entities, and navigates with keyboard', async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter>
        <AppShell
          admin={{ id: 1, username: 'ops-admin', totp_enabled: true }}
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
      </MemoryRouter>,
    );

    expect(screen.getByText('Polling Fallback')).toBeInTheDocument();

    await user.keyboard('{Control>}k{/Control}');
    const combo = screen.getByRole('combobox');
    expect(combo).toBeInTheDocument();

    await user.type(combo, 'edge-eu-01');
    expect(screen.getByRole('option', { name: /edge-eu-01/ })).toBeInTheDocument();

    await user.keyboard('{Enter}');
    await waitFor(() => {
      expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
    });
  });

  it('moves DOM focus between NotificationsCenter tabs with ArrowRight/ArrowLeft and does not hijack focus on internal Link click', async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter>
        <AppShell
          admin={{ id: 1, username: 'ops-admin', totp_enabled: true }}
          sseState="live"
          onReconnectSSE={vi.fn()}
          firingAlerts={[MOCK_ALERT]}
          rotations={[MOCK_ROTATION]}
          onSignOut={vi.fn()}
        >
          <div>Body</div>
        </AppShell>
      </MemoryRouter>,
    );

    const bellBtn = screen.getByRole('button', { name: 'Notifications: 1 active' });
    await user.click(bellBtn);

    const allTab = screen.getByRole('tab', { name: 'All' });
    const firingTab = screen.getByRole('tab', { name: 'Firing' });
    const systemTab = screen.getByRole('tab', { name: 'System' });

    allTab.focus();
    expect(document.activeElement).toBe(allTab);

    await user.keyboard('{ArrowRight}');
    expect(firingTab).toHaveAttribute('aria-selected', 'true');
    expect(document.activeElement).toBe(firingTab);

    await user.keyboard('{ArrowRight}');
    expect(systemTab).toHaveAttribute('aria-selected', 'true');
    expect(document.activeElement).toBe(systemTab);

    await user.keyboard('{ArrowLeft}');
    expect(firingTab).toHaveAttribute('aria-selected', 'true');
    expect(document.activeElement).toBe(firingTab);

    await user.keyboard('{End}');
    expect(systemTab).toHaveAttribute('aria-selected', 'true');
    expect(document.activeElement).toBe(systemTab);

    await user.keyboard('{Home}');
    expect(allTab).toHaveAttribute('aria-selected', 'true');
    expect(document.activeElement).toBe(allTab);

    // CloseButton restores focus to Bell
    await user.click(screen.getByRole('button', { name: 'Close notifications' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Notifications' })).not.toBeInTheDocument();
    });
    expect(document.activeElement).toBe(bellBtn);

    // Outside click on non-interactive header area restores focus to Bell
    await user.click(bellBtn);
    expect(screen.getByRole('dialog', { name: 'Notifications' })).toBeInTheDocument();
    await user.click(screen.getByText('Overview · Cluster Overview'));
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Notifications' })).not.toBeInTheDocument();
    });
    expect(document.activeElement).toBe(bellBtn);

    // Clicking an internal link closes NotificationsCenter without hijacking focus back to Bell
    await user.click(bellBtn);
    const viewAllLink = screen.getByRole('link', { name: 'View all in Alerts' });
    await user.click(viewAllLink);
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Notifications' })).not.toBeInTheDocument();
    });
    expect(document.activeElement).not.toBe(bellBtn);
  });

  it('resets CommandPalette query and activeIndex across controlled open transitions', async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <MemoryRouter>
        <CommandPalette open={true} onOpenChange={vi.fn()} />
      </MemoryRouter>,
    );

    const combo = screen.getByRole('combobox');
    await user.type(combo, 'gateways');
    expect(combo).toHaveValue('gateways');
    await user.keyboard('{ArrowDown}');

    rerender(
      <MemoryRouter>
        <CommandPalette open={false} onOpenChange={vi.fn()} />
      </MemoryRouter>,
    );

    rerender(
      <MemoryRouter>
        <CommandPalette open={true} onOpenChange={vi.fn()} />
      </MemoryRouter>,
    );

    const reopenedCombo = screen.getByRole('combobox');
    expect(reopenedCombo).toHaveValue('');
    const options = screen.getAllByRole('option');
    expect(options[0]).toHaveAttribute('aria-selected', 'true');
  });

  it('moves focus into Mobile navigation dialog, traps Tab, and restores focus to trigger on Escape and Close (M-03b)', async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter initialEntries={['/']}>
        <AppShell
          admin={{ id: 1, username: 'ops-admin', totp_enabled: true }}
          sseState="live"
          onReconnectSSE={vi.fn()}
          onSignOut={vi.fn()}
        >
          <div>Overview Content</div>
        </AppShell>
      </MemoryRouter>,
    );

    const trigger = screen.getByRole('button', { name: 'Open navigation menu' });
    trigger.focus();
    expect(document.activeElement).toBe(trigger);

    await user.click(trigger);

    const dialog = await screen.findByRole('dialog', { name: 'Mobile navigation' });
    await waitFor(() => {
      expect(dialog.contains(document.activeElement)).toBe(true);
    });

    // Tabbing multiple times remains trapped within the Mobile navigation dialog
    for (let i = 0; i < 20; i += 1) {
      await user.tab();
      expect(dialog.contains(document.activeElement)).toBe(true);
    }

    await user.keyboard('{Escape}');
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Mobile navigation' })).not.toBeInTheDocument();
    });
    expect(document.activeElement).toBe(trigger);

    // Reopen and close via Close navigation button -> focus also restores to trigger
    await user.click(trigger);
    const reopened = await screen.findByRole('dialog', { name: 'Mobile navigation' });
    await user.click(within(reopened).getByRole('button', { name: 'Close navigation' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Mobile navigation' })).not.toBeInTheDocument();
    });
    expect(document.activeElement).toBe(trigger);
  });
});
